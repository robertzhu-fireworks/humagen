package app

import (
	"context"
	"errors"
	"flag"
	"time"

	"github.com/urmzd/humagen/internal/googledirectory"
	"github.com/urmzd/humagen/pkg/state"
)

func syncGoogleDirectory(args []string, getenv func(string) string) error {
	fs := flag.NewFlagSet("authz sync-google-directory", flag.ContinueOnError)
	tenant := fs.String("tenant", "", "Humagen tenant")
	customer := fs.String("customer", "", "immutable Google Directory customer ID")
	reader := fs.String("reader", "", "Google service account with directory user read access")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *tenant == "" || !googledirectory.ValidCustomer(*customer) || *reader == "" || fs.NArg() != 0 {
		return errors.New("usage: humagen authz sync-google-directory -tenant TENANT -customer CUSTOMER_ID -reader READER_SERVICE_ACCOUNT")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	svc, err := googledirectory.NewReader(ctx, *reader)
	if err != nil {
		return err
	}
	pool, err := openPostgresPool(ctx, getenv, nil)
	if err != nil {
		return err
	}
	defer pool.Close()
	st, err := state.OpenExistingPostgres(pool)
	if err != nil {
		return err
	}
	return googledirectory.Reconcile(ctx, svc, st, *tenant, *customer)
}
