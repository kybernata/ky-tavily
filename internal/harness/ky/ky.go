// Package ky describes Ky's direct shared config fragment and private skill tree.
package ky

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"

	"github.com/kybernata/ky-tavily/internal/harness"
	"github.com/kybernata/ky-tavily/internal/harness/research"
	"github.com/kybernata/ky-tavily/internal/manifest"
	"github.com/kybernata/ky-tavily/internal/surface"
)

// Available follows Ky's config-root detection, not a requirement to run it first.
func Available() bool {
	p, err := os.UserConfigDir()
	if err != nil {
		return false
	}
	i, err := os.Stat(filepath.Join(p, "ky"))
	return err == nil && i.IsDir()
}

// Plan resolves compiled scope; nil skips rendering assets and launch settings.
func Plan(m *manifest.Manifest, mode string) ([]harness.Component, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		data = filepath.Join(home, ".local", "share")
	}
	skills := filepath.Join(data, "ky-tavily", "ky", "skills")
	plan := []harness.Component{
		{ID: "config", Kind: harness.Files, Root: filepath.Join(config, "ky", "config.d"), Allowed: []string{"ky-tavily.yaml"}},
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
