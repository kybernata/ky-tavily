// Package registry holds the one table of harnesses that install,
// uninstall, and doctor all render from (C4.2) — help text, bare-invocation
// listings, unknown-harness errors, and the stale-artifact checks all read
// it, so those verbs can never disagree about what is installable or how
// to drive it. It is a leaf: it imports the ky and pi subpackages for their
// Plan and Available functions (plus ky's namespace and target-name
// helpers), and nothing imports it but the verbs and checks.
// internal/harness itself cannot hold this table because every subpackage
// imports it (a cycle), and neither verb package should own a fact both
// read.
package registry

import (
	"errors"
	"fmt"
	"strings"

	"github.com/kybernata/ky-tavily/internal/config"
	"github.com/kybernata/ky-tavily/internal/harness"
	"github.com/kybernata/ky-tavily/internal/harness/ky"
	"github.com/kybernata/ky-tavily/internal/harness/pi"
	"github.com/kybernata/ky-tavily/internal/kytavilyerr"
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
		kyHarness(ky.DefaultNamespace, mode),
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

func kyHarness(ns, mode string) Harness {
	return Harness{
		Name:      ky.TargetName(ns),
		Available: func() bool { return ky.Available(ns) },
		Plan:      func(m *manifest.Manifest) ([]harness.Component, error) { return ky.Plan(m, mode, ns) },
	}
}

// Resolve finds a harness by its one target name: a static row, or the
// dynamic "ky@<namespace>" form. "ky@ky" is the same target as "ky".
// A malformed namespace is a validation error; any other name is an unknown
// harness, reported with the static list and the ky@<namespace> form.
func Resolve(name, mode string) (Harness, error) {
	if h, ok := Lookup(name, mode); ok {
		return h, nil
	}
	if base, ns, found := strings.Cut(name, "@"); found && base == "ky" {
		if err := ky.ValidNamespace(ns); err != nil {
			return Harness{}, err
		}
		return kyHarness(ns, mode), nil
	}
	quoted := make([]string, len(Names))
	for i, n := range Names {
		quoted[i] = fmt.Sprintf("%q", n)
	}
	return Harness{}, kytavilyerr.New("validation.unknown-harness",
		fmt.Sprintf("unknown harness %q — only %s, or ky@<namespace> is supported", name, strings.Join(quoted, ", or ")))
}

// Problem is one bad input found while enumerating targets. Install refuses
// on it; doctor reports it as a failing finding and keeps going.
type Problem struct {
	Code    string
	Message string
}

// Problem codes.
const (
	CodeConfigInvalid     = "validation.config-invalid"
	CodeConfigKyNS        = "validation.config-ky-namespaces"
	CodeReceiptName       = "validation.ky-receipt-name"
	CodeReceiptNotADir    = "validation.ky-receipt-not-directory"
	CodePiReceiptNotADir  = "validation.pi-receipt-not-directory"
	CodeStateRootUnusable = "validation.install-state-root-unusable"
)

// notADir reports a receipt entry that is a symlink or not a directory. Pi
// has its own code; ky and every ky@<namespace> share the Ky one.
func notADir(name string) Problem {
	code := CodeReceiptNotADir
	if name == "pi" {
		code = CodePiReceiptNotADir
	}
	return Problem{code, fmt.Sprintf("receipt entry %q under the install state root is a symlink or not a directory; inspect and remove it manually", name)}
}

// ConfiguredNamespaces reads tool-config key ky.namespaces: validated,
// deduplicated, in listed order, with the default "ky" dropped. Bad input
// yields problems; valid entries are still returned.
func ConfiguredNamespaces() ([]string, []Problem) {
	cfg, err := config.Load()
	if err != nil {
		return nil, []Problem{{CodeConfigInvalid, "tool config is unusable: " + err.Error()}}
	}
	bad := Problem{CodeConfigKyNS, "config key ky.namespaces must be a list of Ky namespace names"}
	raw, ok := cfg["ky"]
	if !ok || raw == nil {
		return nil, nil
	}
	var section map[string]any
	switch v := raw.(type) {
	case config.Config:
		section = v
	case map[string]any:
		section = v
	default:
		return nil, []Problem{bad}
	}
	list, ok := section["namespaces"]
	if !ok || list == nil {
		return nil, nil
	}
	items, ok := list.([]any)
	if !ok {
		return nil, []Problem{bad}
	}
	var out []string
	var problems []Problem
	seen := map[string]bool{ky.DefaultNamespace: true}
	for _, item := range items {
		ns, ok := item.(string)
		if !ok {
			problems = append(problems, Problem{CodeConfigKyNS, fmt.Sprintf("config key ky.namespaces: entry %v is not a string", item)})
			continue
		}
		if err := ky.ValidNamespace(ns); err != nil {
			problems = append(problems, Problem{CodeConfigKyNS, "config key ky.namespaces: " + err.Error()})
			continue
		}
		if !seen[ns] {
			seen[ns] = true
			out = append(out, ns)
		}
	}
	return out, problems
}

func problemError(p Problem) error { return kytavilyerr.New(p.Code, p.Message) }

func withNamespaces(mode string, nss []string) []Harness {
	hs := Targets(mode)
	for _, ns := range nss {
		hs = append(hs, kyHarness(ns, mode))
	}
	return hs
}

// Hosts is Targets plus one ky@<namespace> row per configured namespace.
// Bad tool config is a validation error.
func Hosts(mode string) ([]Harness, error) {
	nss, problems := ConfiguredNamespaces()
	if len(problems) > 0 {
		return nil, problemError(problems[0])
	}
	return withNamespaces(mode, nss), nil
}

// DoctorTargets is Hosts plus every canonical ky@<namespace> with a receipt
// directory, so an installed but unlisted namespace is never invisible. It
// never fails on bad input: those are returned as problems. It only reads.
// An unusable install state root is one problem and no targets: every
// target keeps its receipt below that root, so none can be inspected safely.
func DoctorTargets(mode string) ([]Harness, []Problem, error) {
	nss, problems := ConfiguredNamespaces()
	entries, err := harness.ReceiptTargetNames()
	var unusable *harness.UnusableRootError
	if errors.As(err, &unusable) {
		return nil, append(problems, Problem{CodeStateRootUnusable, fmt.Sprintf("install state root %q cannot be read safely (%v); no ky, pi or ky@<namespace> target is inspected; inspect the path manually", unusable.Root, unusable.Err)}), nil
	}
	if err != nil {
		return nil, nil, err
	}
	// A target whose receipt entry is not a directory cannot be inspected
	// safely; it is reported as a finding, not as a target.
	notDir := map[string]bool{}
	for _, e := range entries {
		if !e.Dir {
			notDir[e.Name] = true
		}
	}
	var hs []Harness
	have := map[string]bool{}
	for _, h := range Targets(mode) {
		have[h.Name] = true
		if notDir[h.Name] {
			problems = append(problems, notADir(h.Name))
			continue
		}
		hs = append(hs, h)
	}
	for _, ns := range nss {
		if name := ky.TargetName(ns); !notDir[name] {
			have[name] = true
			hs = append(hs, kyHarness(ns, mode))
		}
	}
	for _, e := range entries {
		if !strings.HasPrefix(e.Name, "ky@") {
			continue
		}
		ns := strings.TrimPrefix(e.Name, "ky@")
		if ky.ValidNamespace(ns) != nil || ky.TargetName(ns) != e.Name {
			problems = append(problems, Problem{CodeReceiptName, fmt.Sprintf("receipt entry %q under the install state root is not a valid canonical ky@<namespace> target; remove it manually", e.Name)})
			continue
		}
		if !e.Dir {
			problems = append(problems, notADir(e.Name))
			continue
		}
		if !have[e.Name] {
			have[e.Name] = true
			hs = append(hs, kyHarness(ns, mode))
		}
	}
	return hs, problems, nil
}

// KnownKyNamespaces is every namespace ky-tavily already knows: listed in
// ky.namespaces or holding a ky@<namespace> receipt entry. Read-only. An
// unusable install state root counts as no receipts; DoctorTargets reports it.
func KnownKyNamespaces() (map[string]bool, error) {
	known := map[string]bool{}
	nss, _ := ConfiguredNamespaces()
	for _, ns := range nss {
		known[ns] = true
	}
	entries, err := harness.ReceiptTargetNames()
	var unusable *harness.UnusableRootError
	if errors.As(err, &unusable) {
		return known, nil
	}
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if ns, ok := strings.CutPrefix(e.Name, "ky@"); ok {
			known[ns] = true
		}
	}
	return known, nil
}
