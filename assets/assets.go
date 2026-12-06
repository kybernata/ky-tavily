package assets

import (
	_ "embed"
	"errors"
	"os"
	"path/filepath"
)

//go:embed research.md
var research []byte

// Read follows the established user override -> shipped share -> embedded fallback convention.
func Read(config, executable string) ([]byte, error) {
	for _, p := range []string{filepath.Join(config, "ky-tavily", "assets", "research.md"), filepath.Join(filepath.Dir(executable), "..", "share", "ky-tavily", "assets", "research.md")} {
		b, err := os.ReadFile(p)
		if err == nil {
			return b, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	return research, nil
}
