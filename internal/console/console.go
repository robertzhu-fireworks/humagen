// Package console carries the built web console inside the binary, for an
// install with no checkout and no -web directory: a release binary or
// `go install` built with the embedconsole tag.
//
// A plain build embeds nothing, so a checkout keeps serving apps/console/dist and
// development is unchanged. A release build copies apps/console/dist to
// internal/console/dist and builds with -tags embedconsole (see `make release-build`).
package console

import (
	"io/fs"
	"os"
	"path/filepath"

	"github.com/urmzd/humagen/internal/unpack"
)

// embedded is the console this binary carries, or nil when it carries none.
// embed.go sets it under the embedconsole tag.
var embedded fs.FS

// Embedded reports whether this binary carries a console.
func Embedded() bool { return embedded != nil }

// Dir writes the carried console to the user cache directory and returns that
// directory, or "" with no error when this binary carries none. The directory
// is named by the console's content hash, so two versions never share one and
// a second start reuses the first one's copy.
func Dir() (string, error) {
	if embedded == nil {
		return "", nil
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return unpack.Write(embedded, filepath.Join(base, "humagen", "console"), "index.html")
}
