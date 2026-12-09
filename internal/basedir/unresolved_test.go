package basedir

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestUnresolvedBelow(t *testing.T) {
	dir := realTemp(t)
	link(t, filepath.Join(dir, "nowhere"), filepath.Join(dir, "dangling"))
	link(t, dir, filepath.Join(dir, "good"))
	for _, c := range []struct {
		name       string
		env        map[string]string
		p          string
		wantVarsIn string
	}{
		{"dangling HOME, defaults follow it", map[string]string{"HOME": dir + "/dangling/u"}, dir + "/dangling", "HOME"},
		{"dangling HOME and an explicit XDG under it", map[string]string{"HOME": dir + "/dangling/u", "XDG_DATA_HOME": dir + "/dangling/d"}, dir + "/dangling", "HOME XDG_DATA_HOME"},
		{"dangling default config below a real HOME", map[string]string{"HOME": dir + "/home"}, dir + "/home/.config", "XDG_CONFIG_HOME"},
		{"dangling explicit state", map[string]string{"HOME": dir + "/home", "XDG_STATE_HOME": dir + "/dangling"}, dir + "/dangling", "XDG_STATE_HOME"},
		{"symlink below every base", map[string]string{"HOME": dir + "/home"}, dir + "/home/.pi", ""},
		{"resolvable base is not named", map[string]string{"HOME": dir + "/good/other"}, dir + "/good", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, v := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME"} {
				t.Setenv(v, c.env[v])
			}
			if c.name == "dangling default config below a real HOME" {
				if runtime.GOOS != "linux" {
					t.Skip("the default config dir is ~/.config only on Linux")
				}
				if err := os.MkdirAll(filepath.Join(dir, "home"), 0o755); err != nil {
					t.Fatal(err)
				}
				link(t, filepath.Join(dir, "nowhere"), filepath.Join(dir, "home/.config"))
			}
			if got := strings.Join(UnresolvedBelow(c.p), " "); got != c.wantVarsIn {
				t.Errorf("UnresolvedBelow(%q) = %q, want %q", c.p, got, c.wantVarsIn)
			}
		})
	}
}
