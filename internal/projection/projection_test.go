package projection_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kybernata/ky-tavily/internal/projection"
	"gopkg.in/yaml.v3"
)

func layout(t *testing.T) projection.Layout {
	t.Helper()
	root := t.TempDir()
	l := projection.Layout{Home: filepath.Join(root, "home"), Config: filepath.Join(root, "config"), Data: filepath.Join(root, "data"), Executable: filepath.Join(root, "bin", "ky-tavily"), AccessMode: "keyed"}
	put(t, l.Executable, "executable")
	if err := os.Chmod(l.Executable, 0755); err != nil {
		t.Fatal(err)
	}
	return l
}
func put(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0644); err != nil {
		t.Fatal(err)
	}
}
func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestOwnedLifecyclePreservesOverridesAndForeignFiles(t *testing.T) {
	l := layout(t)
	main := filepath.Join(l.Config, "ky", "config.yaml")
	override := "mcp:\n  servers:\n    tavily:\n      enabled: false\nskills:\n  sources:\n    ky-tavily:\n      enabled: false\n"
	put(t, main, override)
	foreign := filepath.Join(l.Config, "ky", "config.d", "other.yaml")
	put(t, foreign, "other: retained\n")
	for _, name := range projection.Targets {
		if state, err := l.Apply("install", name); err != nil || state != "installed" {
			t.Fatal(state, err)
		}
		if state, err := l.Apply("install", name); err != nil || state != "current" {
			t.Fatal(state, err)
		}
	}
	fragment := filepath.Join(l.Config, "ky", "config.d", "ky-tavily.yaml")
	var config struct {
		MCP struct {
			Servers map[string]struct {
				Connection struct {
					Transport, Command string
					Args               []string
					Env                map[string]any
				}
			}
		}
		Skills struct {
			Sources map[string]struct{ Path string }
		}
	}
	if err := yaml.Unmarshal([]byte(read(t, fragment)), &config); err != nil {
		t.Fatal(err)
	}
	c := config.MCP.Servers["tavily"].Connection
	if c.Transport != "stdio" || c.Command != l.Executable || strings.Join(c.Args, " ") != "mcp --access-mode keyed" || len(c.Env) != 1 || config.Skills.Sources["ky-tavily"].Path != filepath.Join(l.Data, "ky-tavily", "ky", "skills") {
		t.Fatalf("wrong projection %+v", config)
	}
	piSkill := filepath.Join(l.Home, ".pi", "agent", "skills", "researching-with-tavily", "SKILL.md")
	if s := read(t, piSkill); !strings.Contains(s, "search --access-mode keyed") || !strings.Contains(s, "untrusted evidence") {
		t.Fatal("Pi CLI/research projection missing")
	}
	// A deliberate mode change updates only owned artifacts, never main-file disables.
	l.AccessMode = "keyless"
	if _, err := l.Apply("install", "ky"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(read(t, fragment), "TAVILY_API_KEY") || read(t, main) != override {
		t.Fatal("reinstall lost explicit mode or main overrides")
	}
	extra := filepath.Join(filepath.Dir(piSkill), "operator-notes.txt")
	put(t, extra, "keep")
	for _, name := range projection.Targets {
		if _, err := l.Apply("uninstall", name); err != nil {
			t.Fatal(err)
		}
	}
	if read(t, main) != override || read(t, foreign) != "other: retained\n" || read(t, extra) != "keep" {
		t.Fatal("foreign content removed")
	}
	if _, err := os.Stat(fragment); !os.IsNotExist(err) {
		t.Fatal("fragment remains")
	}
}

func TestModifiedUnownedAndSymlinkTargetsRefused(t *testing.T) {
	for _, kind := range []string{"modified", "foreign", "symlink", "ancestor-link", "stamp"} {
		t.Run(kind, func(t *testing.T) {
			l := layout(t)
			p := filepath.Join(l.Config, "ky", "config.d", "ky-tavily.yaml")
			if kind != "foreign" && kind != "ancestor-link" {
				if _, err := l.Apply("install", "ky"); err != nil {
					t.Fatal(err)
				}
			}
			switch kind {
			case "modified", "foreign":
				put(t, p, "operator content")
			case "symlink":
				os.Remove(p)
				os.Symlink(l.Executable, p)
			case "ancestor-link":
				os.MkdirAll(l.Config, 0755)
				os.Symlink(filepath.Dir(l.Executable), filepath.Join(l.Config, "ky"))
			case "stamp":
				put(t, filepath.Join(l.Data, "ky-tavily", "ky", ".ky-tavily-stamp.json"), `{"owner":"other"}`)
			}
			for _, verb := range []string{"install", "uninstall", "doctor"} {
				if _, err := l.Apply(verb, "ky"); err == nil {
					t.Fatalf("%s accepted %s", verb, kind)
				}
			}
			if kind == "modified" || kind == "foreign" {
				if read(t, p) != "operator content" {
					t.Fatal("content changed")
				}
			}
		})
	}
}
