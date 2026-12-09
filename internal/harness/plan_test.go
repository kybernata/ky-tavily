package harness

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/kybernata/ky-tavily/internal/kytavilyerr"
)

// TestSafePath_NonDirectoryAncestor checks that a regular file, FIFO or
// symlink (also dangling) ancestor is a path-scope refusal that names the ancestor, also when the
// path below it would fail to stat with ENOTDIR. A symlink names its target
// and the remedy; a non-directory keeps its wording.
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
	// No base is at or below these symlinks.
	t.Setenv("HOME", filepath.Join(dir, "home"))
	for _, v := range []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME"} {
		t.Setenv(v, "")
	}
	linkTarget, _ := os.Readlink(link)
	nonDir := "symlink or non-directory ancestor"
	ancestor := "; symlinks below HOME and the XDG base directories are not followed: replace the symlink with a real directory"
	destination := "; ky-tavily does not write through symlinks: replace the symlink with a regular file or directory, or remove it"
	for _, c := range []struct {
		path, ancestor, reason string
		dir                    bool
	}{
		{filepath.Join(file, "lock"), file, nonDir, false},
		{filepath.Join(file, "a", "b"), file, nonDir, false},
		{filepath.Join(link, "lock"), link, `symlink to "` + linkTarget + `"` + ancestor, false},
		{link, link, `symlink to "` + linkTarget + `"` + destination, false},
		{link, link, `symlink to "` + linkTarget + `"` + ancestor, true},
		{filepath.Join(dangling, "lock"), dangling, `symlink to "` + filepath.Join(dir, "nowhere") + `"` + ancestor, false},
		{filepath.Join(fifo, "lock"), fifo, nonDir, false},
	} {
		var e *kytavilyerr.Error
		check := safePath
		if c.dir {
			check = safeDir
		}
		err := check(c.path)
		want := `path-scope conflict at "` + c.ancestor + `": ` + c.reason
		if !errors.As(err, &e) || e.Code != "refusal.path-scope-conflict" || e.Message != want {
			t.Errorf("check(%q, dir=%v) = %v, want %s", c.path, c.dir, err, want)
		}
	}

	// A dangling symlink at or above a base that could not be resolved also
	// names the variable to set; a default XDG base follows HOME.
	t.Setenv("HOME", filepath.Join(dangling, "home"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(dangling, "state"))
	err := safePath(filepath.Join(dangling, "home", ".pi"))
	want := `path-scope conflict at "` + dangling + `": symlink to "` + filepath.Join(dir, "nowhere") + `"; HOME and XDG_STATE_HOME could not be resolved through it: replace the symlink with a real directory, or set HOME and XDG_STATE_HOME to their real paths`
	if err == nil || err.Error() != want {
		t.Errorf("dangling base: %v, want %s", err, want)
	}
}
