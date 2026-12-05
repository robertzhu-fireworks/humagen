package app

import (
	"errors"
	"io"
	"net/url"
	"os"
	"testing"

	"github.com/urmzd/humagen/pkg/people"
	"github.com/urmzd/humagen/pkg/state/statetest"
)

func TestPostgresOffboardingCommand(t *testing.T) {
	st, pool := statetest.OpenPostgres(t)
	directory, err := people.Open(st)
	if err != nil {
		t.Fatal(err)
	}
	id, err := directory.SignIn(t.Context(), "acme", "issuer", "primary")
	if err != nil {
		t.Fatal(err)
	}
	dsn, err := url.Parse(os.Getenv(statetest.URLEnv))
	if err != nil {
		t.Fatal("invalid test database URL")
	}
	q := dsn.Query()
	q.Set("search_path", pool.Config().ConnConfig.RuntimeParams["search_path"])
	dsn.RawQuery = q.Encode()
	if err := runAuthz([]string{"disable-person", "-tenant", "acme", id}, io.Discard, env(map[string]string{postgresURLEnv: dsn.String()})); err != nil {
		t.Fatal(err)
	}
	if _, err := directory.SignIn(t.Context(), "acme", "issuer", "primary"); !errors.Is(err, people.ErrDisabled) {
		t.Fatalf("offboarded sign-in: %v", err)
	}
}
