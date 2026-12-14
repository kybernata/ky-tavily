// Package ky describes a Ky namespace's direct shared config fragment and private skill tree.
package ky

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"gopkg.in/yaml.v3"

	"github.com/kybernata/ky-tavily/internal/basedir"
	"github.com/kybernata/ky-tavily/internal/harness"
	"github.com/kybernata/ky-tavily/internal/harness/research"
	"github.com/kybernata/ky-tavily/internal/kytavilyerr"
	"github.com/kybernata/ky-tavily/internal/manifest"
	"github.com/kybernata/ky-tavily/internal/surface"
)

// DefaultNamespace is the Ky config namespace the bare "ky" target names.
const DefaultNamespace = "ky"

// ValidNamespace is deliberately narrower than Ky's asset.New (one path
// component): lowercase only, so two spellings can never name one directory on
// a case-insensitive filesystem; no ':', whitespace or leading '-' or '.'; at
// most 64 bytes; and never ky-tavily, this tool's own config directory.
func ValidNamespace(ns string) error {
	ok := len(ns) >= 1 && len(ns) <= 64 && ns != "ky-tavily"
	for i := 0; ok && i < len(ns); i++ {
		c := ns[i]
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
		case i > 0 && (c == '.' || c == '_' || c == '-'):
		default:
			ok = false
		}
	}
	if !ok {
		return kytavilyerr.New("validation.ky-namespace", fmt.Sprintf("invalid Ky namespace %q — must match [a-z0-9][a-z0-9._-]*, be 1 to 64 bytes, and not be ky-tavily", ns))
	}
	return nil
}

// TargetName is the one name for a namespace's target: "ky" for the default
// namespace, "ky@<namespace>" otherwise.
func TargetName(ns string) string {
	if ns == DefaultNamespace {
		return "ky"
	}
	return "ky@" + ns
}

// Available follows Ky's config-root detection for a namespace, not a
// requirement to run it first.
func Available(ns string) bool {
	p, err := os.UserConfigDir()
	if err != nil {
		return false
	}
	i, err := os.Stat(filepath.Join(p, ns))
	return err == nil && i.IsDir()
}

// relativeConfigHome reports whether os.UserConfigDir failed because
// XDG_CONFIG_HOME (dir) is set and relative. On darwin, ios, windows and
// plan9 os.UserConfigDir does not read XDG_CONFIG_HOME, so its error there
// has another cause (for example an unset HOME).
func relativeConfigHome(goos, dir string) bool {
	switch goos {
	case "darwin", "ios", "windows", "plan9":
		return false
	}
	return dir != "" && !filepath.IsAbs(dir)
}

// Plan resolves compiled scope; nil skips rendering assets and launch settings.
func Plan(m *manifest.Manifest, mode, ns string) ([]harness.Component, error) {
	// Resolved bases: a symlinked HOME or XDG base is trusted, and the
	// fragment names the real skill path. Below the base stays strict.
	config, err := basedir.Config()
	if err != nil {
		// os.UserConfigDir rejects a relative XDG_CONFIG_HOME; refuse it
		// like a relative XDG_STATE_HOME, not as an I/O failure.
		if dir := os.Getenv("XDG_CONFIG_HOME"); relativeConfigHome(runtime.GOOS, dir) {
			return nil, kytavilyerr.New("refusal.path-scope-conflict", fmt.Sprintf("path-scope conflict at %q: XDG_CONFIG_HOME must be absolute", dir))
		}
		return nil, err
	}
	data, err := basedir.Data()
	if err != nil {
		return nil, err
	}
	skills := filepath.Join(data, "ky-tavily", TargetName(ns), "skills")
	plan := []harness.Component{
		{ID: "config", Kind: harness.Files, Root: filepath.Join(config, ns, "config.d"), Allowed: []string{"ky-tavily.yaml"}},
		{ID: "skills", Kind: harness.Tree, Root: skills},
	}
	if m == nil {
		return plan, nil
	}
	skill, err := research.Render(*m, "ky", mode)
	if err != nil {
		return nil, err
	}
	exe, err := research.Executable()
	if err != nil {
		return nil, err
	}
	// The launch route is a registered control-plane verb, not a separate
	// contradictory catalog or an official Tavily MCP dependency.
	endpoint := ""
	for _, v := range m.Verbs {
		if v.Name == "mcp" && v.Kind == surface.ControlPlane {
			for _, a := range v.Args {
				if a.Name == "access-mode" {
					endpoint = v.Name
				}
			}
		}
	}
	if endpoint == "" {
		return nil, fmt.Errorf("ky projection needs the registered MCP access-mode endpoint")
	}
	connection := map[string]any{"transport": "stdio", "command": exe, "args": []string{endpoint, "--access-mode", mode}}
	if mode == "keyed" {
		connection["env"] = map[string]any{"TAVILY_API_KEY": map[string]string{"from_env": "TAVILY_API_KEY"}}
	}
	fragment := map[string]any{
		"mcp":    map[string]any{"servers": map[string]any{"tavily": map[string]any{"connection": connection}}},
		"skills": map[string]any{"sources": map[string]any{"ky-tavily": map[string]string{"path": skills}}},
	}
	b, err := yaml.Marshal(fragment)
	if err != nil {
		return nil, err
	}
	plan[0].Output = map[string][]byte{"ky-tavily.yaml": b}
	plan[1].Output = map[string][]byte{"researching-with-tavily/SKILL.md": skill}
	return plan, nil
}
