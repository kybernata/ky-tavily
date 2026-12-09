package discovery

import (
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/kybernata/ky-tavily/internal/basedir"
	"github.com/kybernata/ky-tavily/internal/harness/ky"
)

// Finding codes. All are advisory: they never fail doctor.
const (
	CodeDiscovered     = "advisory.ky-namespace-discovered"
	CodeUnsupported    = "advisory.ky-namespace-unsupported"
	CodeConfigDirMatch = "advisory.ky-namespace-config-dir-mismatch"
	CodeNameRejected   = "advisory.ky-namespace-name-unsupported"
	CodeEntryInvalid   = "advisory.ky-application-entry-invalid"
	CodeProbeFailed    = "advisory.ky-binary-probe-failed"
)

// Finding is one advisory diagnostic.
type Finding struct{ Code, Message string }

var requiredCaps = []string{"config.d", "mcp.servers", "skills.sources"}

// Findings merges observations per namespace and renders advisory findings.
// known holds namespaces that are already installed or listed. Output order is
// stable: invalid entries, then namespaces sorted by name.
func Findings(r Result, known map[string]bool) []Finding {
	var out []Finding
	for _, inv := range r.Invalid {
		if inv.Probe {
			out = append(out, Finding{CodeProbeFailed, fmt.Sprintf("probe of %s failed: %s; the binary was only asked for `paths --json`, nothing else was changed", inv.Path, inv.Reason)})
			continue
		}
		out = append(out, Finding{CodeEntryInvalid, fmt.Sprintf("ignored %s: %s", inv.Path, inv.Reason)})
	}
	byName := map[string][]Observation{}
	for _, o := range r.Observations {
		if o.Name != ky.DefaultNamespace {
			byName[o.Name] = append(byName[o.Name], o)
		}
	}
	names := make([]string, 0, len(byName))
	for n := range byName {
		names = append(names, n)
	}
	sort.Strings(names)
	// ky-tavily writes below the resolved config base; an observed config_d
	// matches when it names the same folder before or after resolving.
	cfgHome, cfgErr := basedir.Config()
	for _, ns := range names {
		obs := byName[ns]
		sources := sourceList(obs)
		if ky.ValidNamespace(ns) != nil {
			out = append(out, Finding{CodeNameRejected, fmt.Sprintf("Ky namespace %q (sources: %s) does not satisfy ky-tavily's namespace rule ([a-z0-9][a-z0-9._-]*, 1 to 64 bytes, not ky-tavily), so ky-tavily cannot install into it", ns, strings.Join(sources, ", "))})
			continue
		}
		if !known[ns] {
			out = append(out, Finding{CodeDiscovered, fmt.Sprintf("Ky namespace %q was observed (sources: %s) but is neither installed nor listed in ky.namespaces; run `ky-tavily install ky@%s` to project into it", ns, strings.Join(sources, ", "), ns)})
		}
		var caps []string
		anyCaps := false
		for _, o := range obs {
			if o.HasCaps {
				anyCaps = true
				caps = append(caps, o.Caps...)
			}
		}
		if anyCaps {
			var missing []string
			for _, c := range requiredCaps {
				if !slices.Contains(caps, c) {
					missing = append(missing, c)
				}
			}
			if len(missing) > 0 {
				out = append(out, Finding{CodeUnsupported, fmt.Sprintf("Ky namespace %q (sources: %s) reports no support for %s, which the ky-tavily fragment needs; `ky-tavily install ky@%s` would not take effect until that application is upgraded", ns, strings.Join(sources, ", "), strings.Join(missing, ", "), ns)})
			}
		}
		if cfgErr == nil {
			want := filepath.Join(cfgHome, ns, "config.d")
			var differs []string
			for _, o := range obs {
				if o.ConfigD != "" && filepath.Clean(o.ConfigD) != want && basedir.Resolve(o.ConfigD) != want {
					differs = append(differs, fmt.Sprintf("%s says %s", o.Source, o.ConfigD))
				}
			}
			if len(differs) > 0 {
				out = append(out, Finding{CodeConfigDirMatch, fmt.Sprintf("Ky namespace %q reads config fragments from a different folder than ky-tavily writes (%s): %s; ky@%s would not be read, and a non-default ConfigHome is not supported", ns, want, strings.Join(differs, "; "), ns)})
			}
		}
	}
	return out
}

func sourceList(obs []Observation) []string {
	var s []string
	for _, o := range obs {
		if !slices.Contains(s, o.Source) {
			s = append(s, o.Source)
		}
	}
	sort.Slice(s, func(i, j int) bool {
		if hasPrefixSource(s[i]) != hasPrefixSource(s[j]) {
			return !hasPrefixSource(s[i])
		}
		return s[i] < s[j]
	})
	return s
}
