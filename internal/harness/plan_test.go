package harness

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/kybernata/ky-tavily/internal/kytavilyerr"
)

// TestSafePath_NonDirectoryAncestor checks that a regular file, FIFO or
// symlink (also dangling) ancestor is a path-scope refusal that names the ancestor, also when the
// path below it would fail to stat with ENOTDIR.
func TestSafePath_NonDirectoryAncestor(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	writeFile(t, dir, "file", []byte("x"))
	link := filepath.Join(dir, "link")
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Fatal(err)
	}
	dangling := filepath.Join(dir, "dangling")
	if err := os.Symlink(filepath.Join(dir, "nowhere"), dangling); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}

	for _, p := range []string{filepath.Join(dir, "missing", "lock"), file} {
		if err := safePath(p); err != nil {
			t.Errorf("safePath(%q) = %v, want nil", p, err)
		}
	}
	for _, c := range []struct{ path, ancestor string }{
		{filepath.Join(file, "lock"), file},
		{filepath.Join(file, "a", "b"), file},
		{filepath.Join(link, "lock"), link},
		{filepath.Join(dangling, "lock"), dangling},
		{filepath.Join(fifo, "lock"), fifo},
	} {
		var e *kytavilyerr.Error
		err := safePath(c.path)
		if !errors.As(err, &e) || e.Code != "refusal.path-scope-conflict" || !strings.Contains(e.Message, `"`+c.ancestor+`"`) {
			t.Errorf("safePath(%q) = %v, want path-scope conflict at %q", c.path, err, c.ancestor)
		}
	}
}
