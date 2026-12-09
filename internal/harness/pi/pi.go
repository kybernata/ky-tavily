// Package pi describes the native Pi Agent Skills projection, not a Pi runtime.
package pi

import (
	"os"
	"path/filepath"

	"github.com/kybernata/ky-tavily/internal/basedir"
	"github.com/kybernata/ky-tavily/internal/harness"
	"github.com/kybernata/ky-tavily/internal/harness/research"
	"github.com/kybernata/ky-tavily/internal/manifest"
)

// Available detects Pi's established configuration directory.
func Available() bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	i, err := os.Stat(filepath.Join(home, ".pi"))
	return err == nil && i.IsDir()
}

// Plan uses generic private receipts/recovery for the exclusive skill tree too.
// HOME is resolved (basedir); ~/.pi and below must be real directories.
func Plan(m *manifest.Manifest, mode string) ([]harness.Component, error) {
	home, err := basedir.Home()
	if err != nil {
		return nil, err
	}
	plan := []harness.Component{{ID: "skills", Kind: harness.Tree, Root: filepath.Join(home, ".pi", "agent", "skills", "researching-with-tavily")}}
	if m != nil {
		b, err := research.Render(*m, "pi", mode)
		if err != nil {
			return nil, err
		}
		plan[0].Output = map[string][]byte{"SKILL.md": b}
	}
	return plan, nil
}
