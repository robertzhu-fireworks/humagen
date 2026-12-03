package unpack

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestWrite(t *testing.T) {
	src := fstest.MapFS{
		"index.html":    {Data: []byte("<html></html>")},
		"assets/app.js": {Data: []byte("console.log(1)")},
	}
	root := t.TempDir()
	dir, err := Write(src, root, "index.html")
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "assets", "app.js"))
	if err != nil || string(b) != "console.log(1)" {
		t.Fatalf("app.js = %q, %v", b, err)
	}
	again, err := Write(src, root, "index.html")
	if err != nil || again != dir {
		t.Fatalf("second extract = %q, %v; want %q", again, err, dir)
	}
	src["index.html"] = &fstest.MapFile{Data: []byte("<html>2</html>")}
	other, err := Write(src, root, "index.html")
	if err != nil || other == dir {
		t.Fatalf("changed console reused %q (%v)", other, err)
	}
	entries, _ := os.ReadDir(root)
	if len(entries) != 2 {
		t.Fatalf("root holds %d entries, want 2 (no temp left behind)", len(entries))
	}
}
