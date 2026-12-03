package app

import (
	"context"
	"flag"
	"fmt"
	"io"

	"github.com/urmzd/humagen/pkg/drive"
	"github.com/urmzd/humagen/pkg/state"
)

func migrateWorkingBlobs(ctx context.Context, args []string, out io.Writer, getenv func(string) string) error {
	fs := flag.NewFlagSet("migrate working-blobs", flag.ContinueOnError)
	fs.SetOutput(out)
	fs.Usage = func() {
		fmt.Fprintln(out, "Remove old unreferenced Drive objects in batches. Uses $"+postgresURLEnv+".")
		fmt.Fprintln(out, "Before applying, stop all servers and workers using these stores. Keep them stopped until all deletions finish.")
		fs.PrintDefaults()
	}
	storage := addStorageFlags(fs)
	tenant := fs.String("tenant", "", "tenant whose Drive blobs to scan")
	after := fs.String("after", "", "resume after the object key printed by a previous batch")
	limit := fs.Int("limit", state.MaxList, "maximum number of old objects to inspect in this batch")
	apply := fs.Bool("apply", false, "delete confirmed candidates while the stores are offline")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 || *tenant == "" || *limit < 1 || *limit > state.MaxList {
		return fmt.Errorf("migrate working-blobs: specify a tenant and a limit from 1 to %d", state.MaxList)
	}
	switch *storage.kind {
	case "disk":
		if *storage.dir == "" {
			return fmt.Errorf("migrate working-blobs: specify the server's -storage-dir")
		}
	case "gcs", "s3":
	default:
		return fmt.Errorf("migrate working-blobs: choose the server's disk, gcs, or s3 storage")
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
	objects, err := openBlobs(ctx, Options{}, loaded{}, storage, getenv)
	if err != nil {
		return err
	}
	if closer, ok := objects.(io.Closer); ok {
		defer closer.Close()
	}
	report, err := drive.RetainBlobsOffline(ctx, st, objects, *tenant, *after, *limit, *apply)
	fmt.Fprintf(out, "Inspected %d old objects, found %d unreferenced (%d bytes), deleted %d.\n", report.Candidates, report.Unreferenced, report.Bytes, report.Deleted)
	if report.Next != "" && err == nil {
		fmt.Fprintf(out, "Continue with -after %s.\n", report.Next)
	}
	return err
}
