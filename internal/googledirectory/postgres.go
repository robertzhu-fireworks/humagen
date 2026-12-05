package googledirectory

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
)

const disableGoogleSignInSQL = "SELECT humagen_directory.disable_google_signin($1, $2)"

// PostgresDisabler checks the tenant assignment before scanning Google. The
// database checks the login again on every disablement, even for direct callers.
func PostgresDisabler(ctx context.Context, pool *pgxpool.Pool, tenant string) (DisableSignIn, error) {
	if _, err := pool.Exec(ctx, disableGoogleSignInSQL, tenant, nil); err != nil {
		return nil, errors.New("directory sync: PostgreSQL login cannot disable sign-ins for this tenant")
	}
	return func(ctx context.Context, subject string) error {
		_, err := pool.Exec(ctx, disableGoogleSignInSQL, tenant, subject)
		return err
	}, nil
}
