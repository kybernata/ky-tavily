// Package doctor implements the `ky-tavily doctor` verb: it reports every
// registered harness target's drift state (C4.5) and every finding, flat
// and with no severity levels (C4.7). Only a code without the "advisory."
// prefix fails the run. A tool grows doctor by registering checks, never
// by a second command or a second output path.
package doctor

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kybernata/ky-tavily/internal/buildinfo"
	"github.com/kybernata/ky-tavily/internal/checks"
	"github.com/kybernata/ky-tavily/internal/cliflags"
	"github.com/kybernata/ky-tavily/internal/discovery"
	"github.com/kybernata/ky-tavily/internal/iostreams"
	"github.com/kybernata/ky-tavily/internal/surface"
)

import "github.com/kybernata/ky-tavily/internal/kytavilyerr"

// Command constructs the `ky-tavily doctor` verb. root is the
// *cobra.Command NewRootCommand is assembling, captured by reference — the
// same pattern manifest/install use — so checks.HarnessTargets reads the
// manifest every verb ultimately registered on it.
func Command(streams *iostreams.Streams, build buildinfo.Info, root *cobra.Command) *cobra.Command {
	var mode string
	var probe bool
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "diagnose this host's ky-tavily installation",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			flags := cliflags.FromContext(cmd.Context())

			// HarnessTargets returns both findings and per-target state
			// from one registry walk (internal/checks), so there is
			// nothing left for the generic checks.Run to compose here;
			// a future check with no per-target state would run through
			// checks.Run and have its findings appended below.
			findings, targets, err := checks.HarnessTargets(root, build, mode)
			if err != nil {
				return err
			}
			opts := discovery.DefaultProbeOptions()
			if flags.Verbose {
				opts.Logf = func(format string, args ...any) { _, _ = fmt.Fprintf(streams.Err, format+"\n", args...) }
			}
			advice, err := checks.DiscoveryFindings(probe, opts)
			if err != nil {
				return err
			}
			findings = append(findings, advice...)

			if flags.JSON {
				out := findings
				if out == nil {
					out = []checks.Finding{}
				}
				b, err := json.Marshal(struct {
					Findings []checks.Finding     `json:"findings"`
					Targets  []checks.TargetState `json:"targets"`
				}{Findings: out, Targets: targets})
				if err != nil {
					return err
				}
				if _, err := fmt.Fprintln(streams.Out, string(b)); err != nil {
					return err
				}
				return findingsError(findings)
			}

			for _, t := range targets {
				if _, err := fmt.Fprintf(streams.Out, "%s: %s at %s\n", t.Harness, t.State, t.Dir); err != nil {
					return err
				}
				for _, c := range t.Components {
					if _, err := fmt.Fprintf(streams.Out, "  %s: %s at %s\n", c.ID, c.State, c.Root); err != nil {
						return err
					}
				}
			}
			if len(findings) == 0 {
				_, err := fmt.Fprintln(streams.Out, "no issues found")
				return err
			}
			for _, f := range findings {
				if _, err := fmt.Fprintf(streams.Out, "%s: %s\n", f.Code, f.Message); err != nil {
					return err
				}
			}
			return findingsError(findings)
		},
	}
	cmd.Flags().BoolVar(&probe, "probe-binaries", false, "also run `paths --json` on Ky-based binaries found in absolute PATH entries (executes other programs; off by default)")
	cmd.Flags().StringVar(&mode, "access-mode", "keyed", "compare with keyed or explicit keyless projection")
	surface.Annotate(cmd, surface.Plumbing)
	return cmd
}

// findingsError signals doctor's exit posture — 0 with no failing
// findings, 1 with one or more failing findings. Advisory-prefixed codes
// remain in the same flat output list but never make doctor fail (C4.7).
func findingsError(findings []checks.Finding) error {
	failing := 0
	for _, finding := range findings {
		if !strings.HasPrefix(finding.Code, "advisory.") {
			failing++
		}
	}
	if failing == 0 {
		return nil
	}
	return kytavilyerr.New("doctor.findings-present", fmt.Sprintf("%d finding(s) reported; see above", failing))
}
