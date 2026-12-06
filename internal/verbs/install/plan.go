package install

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/kybernata/ky-tavily/internal/harness"
	"github.com/kybernata/ky-tavily/internal/harness/registry"
	"github.com/kybernata/ky-tavily/internal/kytavilyerr"
	"github.com/kybernata/ky-tavily/internal/manifest"
)

func installPlan(h registry.Harness, m manifest.Manifest, force, recoverOperation bool, diagnostics io.Writer) (dir, status string, err error) {
	components, err := h.Plan(&m)
	if err != nil {
		return "", "", err
	}
	t, err := harness.NewTarget(h.Name, components)
	if err != nil {
		return "", "", err
	}
	s, err := t.Begin()
	if err != nil {
		return "", "", err
	}
	defer func() { err = errors.Join(err, s.Close()) }()
	i, err := s.Inspect(false)
	if err != nil {
		return "", "", err
	}
	if i.Pending {
		if !recoverOperation {
			return "", "", kytavilyerr.New("refusal.incomplete-operation", "pending install/uninstall at "+t.Dir+"; inspect with doctor and explicitly repeat the recorded verb with --recover")
		}
	} else {
		if i.State == harness.Incompatible || !force && harness.RefusalCode(i.State) != "" {
			var facts []string
			for _, f := range i.Findings {
				facts = append(facts, f.Message)
			}
			remedy := fmt.Sprintf("install %s --force overwrites regular desired files and removes supported receipted retired files, destroying edits; it never expands scope", h.Name)
			if i.State == harness.Incompatible {
				remedy = "reconcile the invalid receipt manually; --force cannot authorize unknown ownership"
			}
			return "", "", kytavilyerr.New(harness.RefusalCode(i.State), strings.Join(facts, "; ")+"; "+remedy)
		}
		if i.State == harness.Current {
			return t.Dir, "current", nil // Even --force never rewrites current component targets.
		}
		if force {
			for _, f := range i.Findings {
				if _, err := fmt.Fprintln(diagnostics, "force: "+f.Message+"; overwrites desired files/removes receipted retired paths, destroying edits"); err != nil {
					return "", "", err
				}
			}
		}
	}
	if err := s.Apply(m.Tool.Version, false, recoverOperation); err != nil {
		return "", "", err
	}
	return t.Dir, "installed", nil
}
