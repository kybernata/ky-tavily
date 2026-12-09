// Package basedir resolves the user's base directories (HOME and the XDG
// config, data and state homes) once, through symlinks, so every
// destination built below them has no symlink above its base. The install
// layer trusts the resolved base and stays strict below it: safePath refuses
// any symlink or non-directory between the base and a destination.
package basedir

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// Resolve returns p with every symlink in it resolved. A path that does not
// exist yet resolves its longest existing prefix and appends the rest
// unchanged. A relative path, or one whose existing prefix cannot be
// resolved (dangling symlink, loop, permission), is returned unchanged
// (cleaned when absolute), so later checks refuse it as before.
func Resolve(p string) string {
	if !filepath.IsAbs(p) {
		return p
	}
	p = filepath.Clean(p)
	rest := ""
	for prefix := p; ; prefix = filepath.Dir(prefix) {
		_, err := os.Lstat(prefix)
		if err == nil {
			resolved, err := filepath.EvalSymlinks(prefix)
			if err != nil {
				return p
			}
			return filepath.Join(resolved, rest)
		}
		// ENOTDIR: an ancestor is a file; the walk reaches it and the
		// non-directory check refuses the result later.
		if !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR) {
			return p
		}
		if filepath.Dir(prefix) == prefix {
			return p
		}
		rest = filepath.Join(filepath.Base(prefix), rest)
	}
}

// Home is $HOME, resolved.
func Home() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return Resolve(home), nil
}

// Config is os.UserConfigDir (XDG_CONFIG_HOME, else ~/.config on Linux),
// resolved. A relative XDG_CONFIG_HOME stays an error.
func Config() (string, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return Resolve(config), nil
}

// Data is XDG_DATA_HOME, else ~/.local/share, resolved. A relative value
// is returned unchanged for the caller to refuse.
func Data() (string, error) {
	return xdg("XDG_DATA_HOME", ".local", "share")
}

// State is XDG_STATE_HOME, else ~/.local/state, resolved. A relative value
// is returned unchanged for the caller to refuse.
func State() (string, error) {
	return xdg("XDG_STATE_HOME", ".local", "state")
}

func xdg(name string, fallback ...string) (string, error) {
	dir, err := rawXDG(name, fallback...)
	if err != nil {
		return "", err
	}
	return Resolve(dir), nil
}

func rawXDG(name string, fallback ...string) (string, error) {
	if dir := os.Getenv(name); dir != "" {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(append([]string{home}, fallback...)...), nil
}

// UnresolvedBelow names the variables whose base is at or below p and could
// not be resolved (Resolve left it unchanged), in the order HOME,
// XDG_CONFIG_HOME, XDG_DATA_HOME, XDG_STATE_HOME. An unset XDG variable's
// default follows HOME, so it is named only when HOME is not. For a symlink
// p (for example a dangling one), setting a named variable to the real path
// is a remedy.
func UnresolvedBelow(p string) []string {
	type base struct {
		name     string
		path     string
		fromHome bool
	}
	var bases []base
	if home, err := os.UserHomeDir(); err == nil {
		bases = append(bases, base{"HOME", home, false})
	}
	if config, err := os.UserConfigDir(); err == nil {
		bases = append(bases, base{"XDG_CONFIG_HOME", config, os.Getenv("XDG_CONFIG_HOME") == ""})
	}
	for _, x := range []struct{ name, a, b string }{{"XDG_DATA_HOME", ".local", "share"}, {"XDG_STATE_HOME", ".local", "state"}} {
		if dir, err := rawXDG(x.name, x.a, x.b); err == nil {
			bases = append(bases, base{x.name, dir, os.Getenv(x.name) == ""})
		}
	}
	p = filepath.Clean(p)
	covered := func(dir string) bool {
		dir = filepath.Clean(dir)
		return filepath.IsAbs(dir) && (dir == p || strings.HasPrefix(dir, p+string(filepath.Separator))) && Resolve(dir) == dir
	}
	homeCovered := len(bases) > 0 && bases[0].name == "HOME" && covered(bases[0].path)
	var names []string
	for _, b := range bases {
		if covered(b.path) && (!b.fromHome || !homeCovered) {
			names = append(names, b.name)
		}
	}
	return names
}
