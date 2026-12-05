// Package directorytest provisions disposable PostgreSQL directory fixtures.
package directorytest

import (
	"context"
	"crypto/rand"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/urmzd/humagen/internal/googledirectory"
	"github.com/urmzd/humagen/pkg/state"
	"github.com/urmzd/humagen/pkg/state/statetest"
)

// Postgres installs the shipping SQL as a non-superuser database owner. It
// returns isolated owner and job connections in a freshly created database.
func Postgres(t *testing.T, installPath, tenant string) (store *state.Postgres, owner, job *pgxpool.Pool) {
	t.Helper()
	adminURL := os.Getenv(statetest.URLEnv)
	if adminURL == "" {
		t.Skip("set " + statetest.URLEnv + " to run against Postgres")
	}
	sql, err := os.ReadFile(installPath)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	admin, err := pgxpool.New(ctx, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)

	suffix := rand.Text()
	dbName, ownerName, jobName := "dir_db_"+suffix, "dir_owner_"+suffix, "dir_job_"+suffix
	dbIdent := pgx.Identifier{dbName}.Sanitize()
	ownerIdent := pgx.Identifier{ownerName}.Sanitize()
	jobIdent := pgx.Identifier{jobName}.Sanitize()
	const password = "directory-fixture-only"
	exec := func(pool *pgxpool.Pool, stmt string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, stmt, args...); err != nil {
			t.Fatal(err)
		}
	}
	cleanup := func(stmt string) {
		t.Cleanup(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if _, err := admin.Exec(ctx, stmt); err != nil {
				t.Error(err)
			}
		})
	}
	exec(admin, "CREATE ROLE "+ownerIdent+" LOGIN PASSWORD '"+password+"'")
	cleanup("DROP ROLE " + ownerIdent)
	exec(admin, "CREATE ROLE "+jobIdent+" LOGIN NOINHERIT PASSWORD '"+password+"'")
	cleanup("DROP ROLE " + jobIdent)
	exec(admin, "CREATE DATABASE "+dbIdent+" OWNER "+ownerIdent)
	cleanup("DROP DATABASE " + dbIdent + " WITH (FORCE)")

	login := func(user string) *pgxpool.Pool {
		t.Helper()
		cfg := admin.Config()
		cfg.ConnConfig.Database, cfg.ConnConfig.User, cfg.ConnConfig.Password = dbName, user, password
		cfg.ConnConfig.RuntimeParams["search_path"] = "public"
		pool, err := pgxpool.NewWithConfig(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		return pool
	}
	owner, job = login(ownerName), login(jobName)
	store, err = state.OpenPostgres(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	exec(owner, string(sql), pgx.QueryExecModeSimpleProtocol)
	exec(owner, "INSERT INTO humagen_directory.tenant_logins (login_role, tenant) VALUES ($1::regrole::oid, $2)", jobIdent, tenant)
	exec(owner, "GRANT USAGE ON SCHEMA humagen_directory TO "+jobIdent)
	exec(owner, "GRANT EXECUTE ON FUNCTION humagen_directory.disable_google_signin(text, text) TO "+jobIdent)
	return store, owner, job
}

// Disabler is the production callback authenticated as the job login.
func Disabler(t *testing.T, job *pgxpool.Pool, tenant string) googledirectory.DisableSignIn {
	t.Helper()
	disable, err := googledirectory.PostgresDisabler(t.Context(), job, tenant)
	if err != nil {
		t.Fatal(err)
	}
	return disable
}
