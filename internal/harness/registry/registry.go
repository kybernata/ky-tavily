// Package registry holds the one table of harnesses that install,
// uninstall, and doctor all render from (C4.2) — help text, bare-invocation
// listings, unknown-harness errors, and the stale-artifact checks all read
// it, so those verbs can never disagree about what is installable or how
// to drive it. It is a leaf: it imports each harness subpackage for its
// Name constant and function set, and nothing imports it but the verbs and
// checks. internal/harness itself cannot hold this table because every
// subpackage imports it (a cycle), and neither verb package should own a
// fact both read.
package registry

import (
	"fmt"

	"github.com/kybernata/ky-tavily/internal/harness"
	"github.com/kybernata/ky-tavily/internal/harness/ky"
	"github.com/kybernata/ky-tavily/internal/harness/pi"
	"github.com/kybernata/ky-tavily/internal/manifest"
)

// Harness is one row of the install/uninstall/doctor table: a harness's
// name plus the functions that generate, install, uninstall, locate, and
// probe its projection. A component target supplies Plan and Available instead
// of the legacy InstallDir/Generate/Install/Uninstall functions. Plan(nil)
// resolves the same scopes/roots without rendering, for receipt-based removal.
type Harness struct {
	Name       string
	Plan       func(*manifest.Manifest) ([]harness.Component, error)
	InstallDir func() (string, error)
	Generate   func(manifest.Manifest) (map[string][]byte, error)
	Install    func(manifest.Manifest) (string, error)
	Uninstall  func() (string, error)
	Available  func() bool
}

// All is the default keyed view of the same Ky/Pi registry used by all verbs.
var All = Targets("keyed")

// Targets binds run-local projection settings without process-global mutable
// mode or credentials. Removal calls Plan(nil), which needs scope only.
func Targets(mode string) []Harness {
	return []Harness{
		{Name: "ky", Available: ky.Available, Plan: func(m *manifest.Manifest) ([]harness.Component, error) { return ky.Plan(m, mode) }},
		{Name: "pi", Available: pi.Available, Plan: func(m *manifest.Manifest) ([]harness.Component, error) { return pi.Plan(m, mode) }},
	}
}

// Names lists every harness in All's order — help text, bare-invocation
// listings, and unknown-harness errors all read this rather than walking
// All themselves.
var Names = namesOf(All)

// namesOf panics on a duplicate Name (C4.2: registration panics on
// duplicates, because a row in All is static program construction, not
// user input). It runs once, as Names's own initializer, so the panic
// surfaces at program startup rather than letting two rows silently
// collapse into one name that install, uninstall, and doctor would then
// read inconsistently. Rejected: returning an error instead — nothing at
// this call site could act on it, and the guard is cheap enough to pay
// unconditionally for the next harness row.
func namesOf(all []Harness) []string {
	names := make([]string, len(all))
	seen := make(map[string]struct{}, len(all))
	for i, h := range all {
		if _, dup := seen[h.Name]; dup {
			panic(fmt.Sprintf("registry: duplicate harness name %q in All", h.Name))
		}
		seen[h.Name] = struct{}{}
		names[i] = h.Name
	}
	return names
}

// Lookup finds the Harness registered under name, in All's order. It
// reports false for any name not in All — the same unknown-harness case
// install and uninstall already validate against Names before calling
// Lookup.
func Lookup(name, mode string) (Harness, bool) {
	for _, h := range Targets(mode) {
		if h.Name == name {
			return h, true
		}
	}
	return Harness{}, false
}
