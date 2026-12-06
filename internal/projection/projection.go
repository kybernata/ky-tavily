// Package projection owns only this consumer's generated artifacts, never agent settings or histories.
package projection

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/kybernata/ky-tavily/assets"
	"gopkg.in/yaml.v3"
)

var Targets = []string{"ky", "pi"}

type Layout struct{ Home, Config, Data, Executable, AccessMode string }
type target struct {
	stamp string
	files map[string][]byte
}
type Stamp struct {
	Owner  string            `json:"owner"`
	Schema int               `json:"schema"`
	Files  map[string]string `json:"files"`
}

func DefaultLayout(mode string) (Layout, error) {
	h, err := os.UserHomeDir()
	if err != nil {
		return Layout{}, err
	}
	c := os.Getenv("XDG_CONFIG_HOME")
	if c == "" {
		c = filepath.Join(h, ".config")
	}
	d := os.Getenv("XDG_DATA_HOME")
	if d == "" {
		d = filepath.Join(h, ".local", "share")
	}
	// Preserve the stable invocation symlink (e.g. a profile's bin path), not
	// its resolved version-specific Nix/store or release target.
	e, err := exec.LookPath(os.Args[0])
	if err != nil {
		return Layout{}, err
	}
	e, err = filepath.Abs(e)
	if err != nil {
		return Layout{}, err
	}
	return Layout{Home: h, Config: c, Data: d, Executable: e, AccessMode: mode}, nil
}

func (l Layout) Detected(name string) bool {
	root := filepath.Join(l.Config, "ky")
	if name == "pi" {
		root = filepath.Join(l.Home, ".pi")
	}
	i, err := os.Stat(root)
	return err == nil && i.IsDir()
}

func (l Layout) generate(name string) (target, error) {
	if l.AccessMode != "keyed" && l.AccessMode != "keyless" {
		return target{}, errors.New("access mode must be keyed or keyless")
	}
	for _, p := range []string{l.Home, l.Config, l.Data, l.Executable} {
		if !filepath.IsAbs(p) {
			return target{}, errors.New("projection paths must be absolute")
		}
	}
	root := filepath.Join(l.Data, "ky-tavily", "ky")
	if name == "pi" {
		root = filepath.Join(l.Home, ".pi", "agent", "skills", "researching-with-tavily")
	} else if name != "ky" {
		return target{}, fmt.Errorf("unsupported target %q (supported: ky, pi)", name)
	}
	body, err := assets.Read(l.Config, l.Executable)
	if err != nil {
		return target{}, err
	}
	// Pi uses its existing shell capability; Ky prefers the separately registered MCP tool.
	invocation := "Use the configured tavily MCP search tool (its Ky name is namespaced). This is the search route for this skill."
	if name == "pi" {
		invocation = "Run the installed CLI through bash: " + shellQuote(l.Executable) + " search --access-mode " + l.AccessMode + " --query 'public information query'. JSON is written to stdout."
	}
	skill := append([]byte("---\nname: researching-with-tavily\ndescription: Searches public information with Tavily and prepares source-based answers. Use for web research needing citations and explicit evidence limits.\n---\n\n# Researching with Tavily\n\n"+invocation+"\n\n"), body...)
	files := map[string][]byte{}
	skillPath := filepath.Join(root, "SKILL.md")
	if name == "ky" {
		skillPath = filepath.Join(root, "skills", "researching-with-tavily", "SKILL.md")
	}
	files[skillPath] = skill
	if name == "ky" {
		connection := map[string]any{"transport": "stdio", "command": l.Executable, "args": []string{"mcp", "--access-mode", l.AccessMode}}
		if l.AccessMode == "keyed" {
			connection["env"] = map[string]any{"TAVILY_API_KEY": map[string]string{"from_env": "TAVILY_API_KEY"}}
		}
		fragment := map[string]any{"mcp": map[string]any{"servers": map[string]any{"tavily": map[string]any{"connection": connection}}}, "skills": map[string]any{"sources": map[string]any{"ky-tavily": map[string]string{"path": filepath.Join(root, "skills")}}}}
		b, err := yaml.Marshal(fragment)
		if err != nil {
			return target{}, err
		}
		files[filepath.Join(l.Config, "ky", "config.d", "ky-tavily.yaml")] = b
	}
	return target{stamp: filepath.Join(root, ".ky-tavily-stamp.json"), files: files}, nil
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }
func digest(b []byte) string     { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

// Refuse symlinked ancestors as well as leaf files, so ownership never follows a link elsewhere.
func regularPath(path string) error {
	for p := path; p != "/" && p != "."; p = filepath.Dir(p) {
		i, err := os.Lstat(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if i.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing symlink path %s", p)
		}
	}
	return nil
}

func (t target) state() (string, error) {
	for p := range t.files {
		if err := regularPath(p); err != nil {
			return "incompatible", err
		}
	}
	if err := regularPath(t.stamp); err != nil {
		return "incompatible", err
	}
	b, err := os.ReadFile(t.stamp)
	if errors.Is(err, os.ErrNotExist) {
		for p := range t.files {
			if _, err := os.Lstat(p); !errors.Is(err, os.ErrNotExist) {
				return "unowned_conflict", fmt.Errorf("unowned projection artifact %s", p)
			}
		}
		return "missing", nil
	}
	if err != nil {
		return "incompatible", err
	}
	var stamp Stamp
	if json.Unmarshal(b, &stamp) != nil || stamp.Owner != "ky-tavily" || stamp.Schema != 1 || len(stamp.Files) != len(t.files) {
		return "incompatible", errors.New("incompatible ky-tavily ownership stamp")
	}
	state := "current"
	for p, want := range t.files {
		hash, ok := stamp.Files[p]
		if !ok {
			return "incompatible", errors.New("stamp paths do not match this target layout")
		}
		got, err := os.ReadFile(p)
		if errors.Is(err, os.ErrNotExist) {
			state = "stale"
			continue
		}
		if err != nil {
			return "incompatible", err
		}
		if digest(got) != hash {
			return "modified", fmt.Errorf("modified projection artifact %s; preserve it and reconcile manually", p)
		}
		if string(got) != string(want) {
			state = "stale"
		}
	}
	return state, nil
}

func write(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".ky-tavily-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(0644); err == nil {
		_, err = f.Write(b)
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func (l Layout) Apply(verb, name string) (string, error) {
	t, err := l.generate(name)
	if err != nil {
		return "", err
	}
	state, err := t.state()
	if err != nil {
		return state, err
	}
	if verb == "doctor" {
		if _, err := exec.LookPath(l.Executable); err != nil {
			return state, fmt.Errorf("configured executable unavailable: %s", l.Executable)
		}
		return state, nil
	}
	if verb == "install" {
		if state == "current" {
			return state, nil
		}
		stamp := Stamp{Owner: "ky-tavily", Schema: 1, Files: map[string]string{}}
		for _, p := range sorted(t.files) {
			if err := write(p, t.files[p]); err != nil {
				return "partial", fmt.Errorf("install incomplete at %s: %w; inspect doctor before retrying", p, err)
			}
			stamp.Files[p] = digest(t.files[p])
		}
		b, err := json.MarshalIndent(stamp, "", "  ")
		if err != nil {
			return "partial", err
		}
		if err := write(t.stamp, b); err != nil {
			return "partial", err
		}
		return "installed", nil
	}
	if verb != "uninstall" {
		return state, fmt.Errorf("unsupported projection verb %s", strconv.Quote(verb))
	}
	if state == "missing" {
		return "missing", nil
	}
	for _, p := range sorted(t.files) {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return "partial", err
		}
	}
	if err := os.Remove(t.stamp); err != nil {
		return "partial", err
	}
	// Only empty consumer directories are removed. Added/foreign files remain.
	for p := filepath.Dir(t.stamp); ; p = filepath.Dir(p) {
		if err := os.Remove(p); err != nil {
			break
		}
		if name == "pi" || p == filepath.Join(l.Data, "ky-tavily") {
			break
		}
	}
	return "removed", nil
}

func sorted(m map[string][]byte) []string {
	keys := make([]string, 0, len(m))
	for p := range m {
		keys = append(keys, p)
	}
	sort.Strings(keys)
	return keys
}
