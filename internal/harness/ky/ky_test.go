package ky

import "testing"

// TestRelativeConfigHome checks that only a set, relative XDG_CONFIG_HOME is
// the cause of an os.UserConfigDir error, and only where os.UserConfigDir
// reads XDG_CONFIG_HOME: on darwin an error has another cause.
func TestRelativeConfigHome(t *testing.T) {
	for _, c := range []struct {
		goos, dir string
		want      bool
	}{
		{"linux", "rel", true},
		{"linux", "./rel", true},
		{"freebsd", "rel", true},
		{"linux", "", false},
		{"linux", "/abs", false},
		{"darwin", "rel", false},
		{"ios", "rel", false},
		{"windows", "rel", false},
		{"plan9", "rel", false},
	} {
		if got := relativeConfigHome(c.goos, c.dir); got != c.want {
			t.Errorf("relativeConfigHome(%q, %q) = %v, want %v", c.goos, c.dir, got, c.want)
		}
	}
}
