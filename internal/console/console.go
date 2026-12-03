// Package console carries the built web console inside the binary, for an
// install with no checkout and no -web directory: a release binary or
// `go install` built with the embedconsole tag.
//
// A plain build embeds nothing, so a checkout keeps serving apps/console/dist and
// development is unchanged. A release build copies apps/console/dist to
// internal/console/dist and builds with -tags embedconsole (see `make release-build`).
package console

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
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
	return extract(embedded, filepath.Join(base, "humagen", "web"))
}

func extract(src fs.FS, root string) (string, error) {
	sum, err := digest(src)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, sum[:16])
	if st, err := os.Stat(filepath.Join(dir, "index.html")); err == nil && !st.IsDir() {
		return dir, nil
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	// Written beside the final directory and renamed into place, so a start
	// that stops halfway never leaves a console that looks complete.
	tmp, err := os.MkdirTemp(root, ".tmp-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	if err := copyFS(src, tmp); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, dir); err != nil {
		// Another process finished first: use its copy.
		if st, serr := os.Stat(filepath.Join(dir, "index.html")); serr == nil && !st.IsDir() {
			return dir, nil
		}
		return "", err
	}
	return dir, nil
}

func digest(src fs.FS) (string, error) {
	var names []string
	err := fs.WalkDir(src, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			names = append(names, p)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if len(names) == 0 {
		return "", errors.New("console: the embedded console is empty")
	}
	sort.Strings(names)
	h := sha256.New()
	for _, n := range names {
		b, err := fs.ReadFile(src, n)
		if err != nil {
			return "", err
		}
		h.Write([]byte(n))
		h.Write([]byte{0})
		h.Write(b)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func copyFS(src fs.FS, dst string) error {
	return fs.WalkDir(src, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		out := filepath.Join(dst, filepath.FromSlash(p))
		if d.IsDir() {
			return os.MkdirAll(out, 0o755)
		}
		b, err := fs.ReadFile(src, p)
		if err != nil {
			return err
		}
		return os.WriteFile(out, b, 0o644)
	})
}
