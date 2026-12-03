// Package unpack writes files a binary carries (go:embed) to a directory on
// disk, for the parts of humagen that are served or run from files: the web
// console and the Slack app.
package unpack

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
)

// Write writes src under root, in a directory named by its content hash, and
// returns that directory. marker is a file that is written last: when it is
// there, the directory is complete and a later call reuses it. Two contents
// never share a directory.
func Write(src fs.FS, root, marker string) (string, error) {
	sum, err := digest(src)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, sum[:16])
	if st, err := os.Stat(filepath.Join(dir, marker)); err == nil && !st.IsDir() {
		return dir, nil
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	// Written beside the final directory and renamed into place, so a start
	// that stops halfway never leaves a directory that looks complete.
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
		if st, serr := os.Stat(filepath.Join(dir, marker)); serr == nil && !st.IsDir() {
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
		return "", errors.New("unpack: nothing to write")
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
