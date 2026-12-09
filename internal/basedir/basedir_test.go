package basedir

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func realTemp(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func link(t *testing.T, target, at string) {
	t.Helper()
	if err := os.Symlink(target, at); err != nil {
		t.Fatal(err)
	}
}

func TestResolve(t *testing.T) {
	dir := realTemp(t)
	if err := os.MkdirAll(filepath.Join(dir, "real/home"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"file", "real/file"} {
		if err := os.WriteFile(filepath.Join(dir, f), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	link(t, "real", filepath.Join(dir, "link"))
	link(t, filepath.Join(dir, "nowhere"), filepath.Join(dir, "dangling"))
	link(t, "loop2", filepath.Join(dir, "loop1"))
	link(t, "loop1", filepath.Join(dir, "loop2"))
	for _, c := range []struct{ name, in, want string }{
		{"real base is unchanged", dir + "/real/home", dir + "/real/home"},
		{"symlink above the base", dir + "/link/home", dir + "/real/home"},
		{"base is the symlink", dir + "/link", dir + "/real"},
		{"missing tail is appended", dir + "/link/home/.local/state", dir + "/real/home/.local/state"},
		{"missing below the symlink", dir + "/link/new/a", dir + "/real/new/a"},
		{"cleaned first", dir + "/link/home/../home/", dir + "/real/home"},
		{"dangling symlink is unchanged", dir + "/dangling/home", dir + "/dangling/home"},
		{"loop is unchanged", dir + "/loop1/home", dir + "/loop1/home"},
		{"file ancestor keeps the file", dir + "/file/x", dir + "/file/x"},
		{"file ancestor below a symlink resolves to the file", dir + "/link/file/x/y", dir + "/real/file/x/y"},
		{"relative is unchanged", "link/home", "link/home"},
		{"relative dot is unchanged", "./link/../x", "./link/../x"},
		{"root", "/", "/"},
	} {
		if got := Resolve(c.in); got != c.want {
			t.Errorf("%s: Resolve(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
}

func TestResolvePermission(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	dir := realTemp(t)
	locked := filepath.Join(dir, "locked")
	if err := os.MkdirAll(filepath.Join(locked, "real"), 0o755); err != nil {
		t.Fatal(err)
	}
	link(t, filepath.Join(locked, "real"), filepath.Join(dir, "link"))
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	in := filepath.Join(dir, "link", "home")
	if got := Resolve(in); got != in {
		t.Errorf("Resolve(%q) = %q, want it unchanged", in, got)
	}
}

func TestBases(t *testing.T) {
	dir := realTemp(t)
	if err := os.MkdirAll(filepath.Join(dir, "real"), 0o755); err != nil {
		t.Fatal(err)
	}
	link(t, "real", filepath.Join(dir, "link"))
	t.Setenv("HOME", dir+"/link/home")
	for _, v := range []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME"} {
		t.Setenv(v, "")
	}
	check := func(name string, f func() (string, error), want string) {
		t.Helper()
		got, err := f()
		if err != nil || got != want {
			t.Errorf("%s() = %q, %v; want %q", name, got, err, want)
		}
	}
	check("Home", Home, dir+"/real/home")
	check("Data", Data, dir+"/real/home/.local/share")
	check("State", State, dir+"/real/home/.local/state")
	if runtime.GOOS == "linux" {
		check("Config", Config, dir+"/real/home/.config")
	}

	t.Setenv("XDG_CONFIG_HOME", dir+"/link/c")
	t.Setenv("XDG_DATA_HOME", dir+"/link/d")
	t.Setenv("XDG_STATE_HOME", dir+"/link/s")
	check("Config", Config, dir+"/real/c")
	check("Data", Data, dir+"/real/d")
	check("State", State, dir+"/real/s")

	// Relative values are not resolved: Data and State return them for
	// the caller to refuse, and os.UserConfigDir refuses a relative
	// XDG_CONFIG_HOME itself.
	t.Setenv("XDG_CONFIG_HOME", "link/c")
	t.Setenv("XDG_DATA_HOME", "link/d")
	t.Setenv("XDG_STATE_HOME", "link/s")
	if got, err := Config(); err == nil {
		t.Errorf("Config() = %q, want an error for a relative XDG_CONFIG_HOME", got)
	}
	check("Data", Data, "link/d")
	check("State", State, "link/s")
	t.Setenv("HOME", "")
	if got, err := Home(); err == nil {
		t.Errorf("Home() = %q, want an error without HOME", got)
	}
}
