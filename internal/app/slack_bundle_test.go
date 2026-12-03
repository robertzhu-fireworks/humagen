package app

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/urmzd/humagen/pkg/credref"
	"github.com/urmzd/humagen/pkg/spec"
)

// A Slack app bundled into one file, as release binaries and the image carry
// it, runs with node alone: no node_modules, no tsx.
func TestABundledSlackAppRunsWithNodeAlone(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for node is a shell script")
	}
	appDir, bin := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(appDir, "main.mjs"), []byte("// bundle"), 0o600); err != nil {
		t.Fatal(err)
	}
	node := "#!/bin/sh\necho \"$@\" > args.tmp && mv args.tmp args\nexec sleep 600\n"
	if err := os.WriteFile(filepath.Join(bin, "node"), []byte(node), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	env := map[string]string{"BOT": "xoxb-1", "APP": "xapp-1", "API_TOKEN": "tok-1"}
	lookup := func(k string) (string, bool) { v, ok := env[k]; return v, ok }
	app := &slackApp{
		tenant: "acme", dir: appDir,
		keys: credref.Resolver{LookupEnv: lookup},
		choice: spec.Slack{
			Enabled: true, Team: "T1",
			BotToken: &spec.Ref{Ref: "env:BOT"}, AppToken: &spec.Ref{Ref: "env:APP"},
			HumagenToken: &spec.Ref{Ref: "env:API_TOKEN"},
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- app.run(ctx, "http://127.0.0.1:8080", "", slog.New(slog.NewTextHandler(io.Discard, nil)))
	}()
	defer func() {
		cancel()
		select {
		case err := <-done:
			t.Logf("run returned: %v", err)
		case <-time.After(10 * time.Second):
			t.Error("run did not return once cancelled")
		}
	}()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		b, err := os.ReadFile(filepath.Join(appDir, "args"))
		if err == nil {
			if got := strings.TrimSpace(string(b)); got != "main.mjs" {
				t.Fatalf("node was run with %q, want main.mjs", got)
			}
			return
		}
		select {
		case err := <-done:
			t.Fatalf("the bundled app did not start: %v", err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("the bundled app was not started")
		}
	}
}

func TestIsBundleNeedsMainMJS(t *testing.T) {
	dir := t.TempDir()
	if isBundle(dir) {
		t.Fatal("an empty directory is not a bundle")
	}
	if err := os.WriteFile(filepath.Join(dir, "main.mjs"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if !isBundle(dir) {
		t.Fatal("a directory with main.mjs is a bundle")
	}
}
