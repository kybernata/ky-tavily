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

// TestSafePath_LoopAndPermission checks that a symlink loop or a directory
// without search permission on the way to a path is a path-scope refusal at
// the nearest ancestor lstat can read, naming the system error and the
// repair; the variables to set are named only when a base could not be
// resolved through that ancestor.
func TestSafePath_LoopAndPermission(t *testing.T) {
	dir := t.TempDir()
	loop := filepath.Join(dir, "loop")
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", filepath.Join(dir, "home"))
	for _, v := range []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME"} {
		t.Setenv(v, "")
	}
	type check struct{ path, at, reason string }
	cases := []check{
		{filepath.Join(loop, "a", "lock"), loop, `symlink to "` + loop + `" is a loop (too many levels of symbolic links); break the symlink loop`},
	}
	if os.Geteuid() != 0 {
		locked, link := filepath.Join(dir, "locked"), filepath.Join(dir, "link")
		if err := os.MkdirAll(filepath.Join(locked, "a"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(locked, link); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(locked, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
		cases = append(cases,
			check{filepath.Join(locked, "a", "lock"), locked, "directory without search permission (permission denied); give the directory search permission"},
			check{filepath.Join(link, "a", "lock"), link, `symlink to "` + locked + `" leads to a directory without search permission (permission denied); give that directory search permission`},
		)
		// A real base at or below a directory without search permission
		// was resolved, or needs only the permission: no variable to set.
		t.Setenv("XDG_STATE_HOME", locked)
		cases = append(cases, check{filepath.Join(locked, "ky-tavily", "lock"), locked, "directory without search permission (permission denied); give the directory search permission"})
		t.Setenv("XDG_DATA_HOME", filepath.Join(locked, "a"))
		cases = append(cases, check{filepath.Join(locked, "a", "ky-tavily"), locked, "directory without search permission (permission denied); give the directory search permission"})
	} else {
		t.Log("root ignores directory permissions: permission cases skipped")
	}
	for _, c := range cases {
		var e *kytavilyerr.Error
		err := safePath(c.path)
		want := `path-scope conflict at "` + c.at + `": ` + c.reason
		if !errors.As(err, &e) || e.Code != "refusal.path-scope-conflict" || e.Message != want {
			t.Errorf("safePath(%q) = %v, want %s", c.path, err, want)
		}
	}

	// Bases at or below the loop that could not be resolved are named.
	t.Setenv("HOME", filepath.Join(loop, "home"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(loop, "state"))
	err := safePath(filepath.Join(loop, "home", ".pi"))
	want := `path-scope conflict at "` + loop + `": symlink to "` + loop + `" is a loop (too many levels of symbolic links); HOME and XDG_STATE_HOME could not be resolved through it: break the symlink loop, or set HOME and XDG_STATE_HOME to real paths`
	if err == nil || err.Error() != want {
		t.Errorf("loop base: %v, want %s", err, want)
	}
}

// TestSafePath_NoReadableAncestor checks that a relative path in a working
// directory without search permission is refused, not passed unchecked,
// when no ancestor can be read.
func TestSafePath_NoReadableAncestor(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	var e *kytavilyerr.Error
	err := safePath(filepath.Join("a", "lock"))
	want := `path-scope conflict at ".": cannot be read (permission denied)`
	if !errors.As(err, &e) || e.Code != "refusal.path-scope-conflict" || e.Message != want {
		t.Errorf("safePath = %v, want %s", err, want)
	}
}

// TestRefusedInspection checks doctor's view of a refused Inspect: a
// path-scope refusal becomes the target's findings with every component
// incompatible; any other error stays an error.
func TestRefusedInspection(t *testing.T) {
	target := &Target{Name: "pi", Components: []Component{{ID: "a", Root: "/a"}, {ID: "b", Root: "/b"}}}
	refusal := errors.Join(scopeError("/x", "one"), scopeError("/y", "two"))
	i, ok := target.RefusedInspection(refusal)
	if !ok || i.State != Incompatible || len(i.Findings) != 2 || i.Findings[1].Message != `path-scope conflict at "/y": two` ||
		len(i.Components) != 2 || i.Components[0] != (ComponentState{"a", "/a", Incompatible}) || i.Components[1].State != Incompatible {
		t.Errorf("RefusedInspection(refusal) = %+v, %v", i, ok)
	}
	for _, err := range []error{errors.New("lstat /x: input/output error"), errors.Join(scopeError("/x", "one"), syscall.EIO)} {
		if _, ok := target.RefusedInspection(err); ok {
			t.Errorf("RefusedInspection(%v) converted an I/O failure", err)
		}
	}
}
