package googledirectory_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/urmzd/humagen/internal/googledirectory"
	"github.com/urmzd/humagen/internal/googledirectory/directorytest"
	"github.com/urmzd/humagen/pkg/people"
	"github.com/urmzd/humagen/pkg/state"
)

func TestPostgresDirectoryLoginCanOnlyDisableExistingGoogleSignIns(t *testing.T) {
	ctx := t.Context()
	const google = "https://accounts.google.com"
	const namespace = "person_signins"
	const legacyPerson = "person:ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	st, owner, job := directorytest.Postgres(t, "install.sql", "one")
	dir, err := people.Open(st)
	if err != nil {
		t.Fatal(err)
	}
	ownerID, err := dir.SignIn(ctx, "one", google, "existing")
	if err != nil {
		t.Fatal(err)
	}
	otherID, err := dir.SignIn(ctx, "two", google, "existing")
	if err != nil {
		t.Fatal(err)
	}
	otherIssuerID, err := dir.SignIn(ctx, "one", "https://other.example", "other-issuer")
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256([]byte(google + "\x00legacy"))
	legacyKey := hex.EncodeToString(digest[:])
	if err := st.Write(ctx, namespace, state.Create("one", legacyKey, []byte(`"`+legacyPerson+`"`))); err != nil {
		t.Fatal(err)
	}
	if err := st.Write(ctx, "credentials", state.Create("one", ownerID, []byte("test credential"))); err != nil {
		t.Fatal(err)
	}

	assertDenied := func(conn *pgxpool.Pool, stmt string, args ...any) {
		t.Helper()
		_, err := conn.Exec(ctx, stmt, args...)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Fatalf("%s: want SQLSTATE 42501, got %v", stmt, err)
		}
	}
	jobRole := pgx.Identifier{job.Config().ConnConfig.User}.Sanitize()
	ownerRole := pgx.Identifier{owner.Config().ConnConfig.User}.Sanitize()
	const disableSQL = "SELECT humagen_directory.disable_google_signin($1, $2)"

	t.Run("denied", func(t *testing.T) {
		assertDenied(job, "SELECT value FROM public.humagen_state WHERE namespace = 'credentials'")
		assertDenied(job, "SELECT key FROM public.humagen_state WHERE namespace = 'person_signins'")
		assertDenied(job, "SELECT tenant FROM humagen_directory.tenant_logins")
		assertDenied(job, "INSERT INTO public.humagen_state (namespace, tenant, key, value) VALUES ('person_signins', 'one', 'made-up', 'active')")
		assertDenied(job, "UPDATE public.humagen_state SET value = '\"active\"' WHERE namespace = 'person_signins'")
		assertDenied(job, "DELETE FROM public.humagen_state WHERE namespace = 'person_signins'")
		assertDenied(job, "UPDATE humagen_directory.tenant_logins SET tenant = 'two'")
		assertDenied(job, "CREATE ROLE directory_test_grantee")
		assertDenied(job, "GRANT "+ownerRole+" TO "+jobRole)
		assertDenied(job, "SET ROLE "+ownerRole)
		assertDenied(job, "CREATE FUNCTION humagen_directory.untrusted() RETURNS int LANGUAGE sql AS 'SELECT 1'")
		assertDenied(job, disableSQL, "two", "existing")
		assertDenied(job, disableSQL, "", "existing")
		assertDenied(owner, disableSQL, "one", "existing")

		// A misconfigured column grant must also stop the job's preflight.
		if _, err := owner.Exec(ctx, "GRANT SELECT (value) ON public.humagen_state TO "+jobRole); err != nil {
			t.Fatal(err)
		}
		if _, err := googledirectory.PostgresDisabler(ctx, job, "one"); err == nil {
			t.Fatal("preflight accepted a login with direct read access")
		}
		if _, err := owner.Exec(ctx, "REVOKE SELECT (value) ON public.humagen_state FROM "+jobRole); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("disable_and_retry", func(t *testing.T) {
		disable := directorytest.Disabler(t, job, "one")
		for range 2 {
			for _, sub := range []string{"existing", "legacy", "missing", "other-issuer"} {
				if err := disable(ctx, sub); err != nil {
					t.Fatal(err)
				}
			}
		}
		for _, sub := range []string{"existing", "legacy"} {
			if _, err := dir.SignIn(ctx, "one", google, sub); !errors.Is(err, people.ErrDisabled) {
				t.Fatalf("%s could still sign in: %v", sub, err)
			}
		}
		for _, subject := range []struct{ tenant, id string }{{"two", otherID}, {"one", otherIssuerID}} {
			if err := dir.RequireActive(ctx, subject.tenant, subject.id); err != nil {
				t.Fatal(err)
			}
		}
		digest := sha256.Sum256([]byte(google + "\x00missing"))
		if _, err := st.Get(ctx, namespace, "one", hex.EncodeToString(digest[:])); !errors.Is(err, state.ErrNotFound) {
			t.Fatalf("unknown subject acquired a binding: %v", err)
		}
		legacy, err := st.Lookup(ctx, namespace, "one", legacyKey)
		if err != nil || legacy.Version != 2 {
			t.Fatalf("legacy binding was not upgraded exactly once: %v, version %d", err, legacy.Version)
		}
		var queue []string
		err = dir.EachDisabled(ctx, func(tenant, person string) { queue = append(queue, tenant+"/"+person) })
		slices.Sort(queue)
		want := []string{"one/" + ownerID, "one/" + legacyPerson}
		slices.Sort(want)
		if err != nil || !slices.Equal(queue, want) {
			t.Fatalf("provider revocation queue = %v, error %v", queue, err)
		}
	})
}
