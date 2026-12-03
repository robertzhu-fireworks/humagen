// Package slackapp carries the Slack app inside the binary, bundled into one
// file (apps/slack's build: dist/main.mjs), so an install with no checkout runs
// it with Node.js alone: no pnpm, no node_modules.
//
// A plain build carries nothing, and a checkout keeps running apps/slack from
// its sources. A release build copies apps/slack/dist to internal/slackapp/dist
// and builds with -tags embedslack (see `make release-build`).
package slackapp

import (
	"io/fs"
	"os"
	"path/filepath"

	"github.com/urmzd/humagen/internal/unpack"
)

// Bundle is the file a bundled Slack app is run from, in its directory.
const Bundle = "main.mjs"

// embedded is the bundle this binary carries, or nil. embed.go sets it under
// the embedslack tag.
var embedded fs.FS

// Embedded reports whether this binary carries the Slack app.
func Embedded() bool { return embedded != nil }

// Dir writes the carried Slack app to the user cache directory and returns
// that directory, which holds Bundle, or "" with no error when this binary
// carries none.
func Dir() (string, error) {
	if embedded == nil {
		return "", nil
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return unpack.Write(embedded, filepath.Join(base, "humagen", "slack"), Bundle)
}
