// Package uninstall implements the `ky-tavily uninstall <harness>` verb: it
// removes exactly the stamped tree a prior `ky-tavily install <harness>`
// wrote, and refuses — rather than silently proceeding — if it finds
// unstamped content at the target path (C4.7).
package uninstall

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kybernata/ky-tavily/internal/cliflags"
	"github.com/kybernata/ky-tavily/internal/harness/registry"
	"github.com/kybernata/ky-tavily/internal/iostreams"
	"github.com/kybernata/ky-tavily/internal/surface"
)

import "github.com/kybernata/ky-tavily/internal/kytavilyerr"

// Command constructs the `ky-tavily uninstall <harness>` verb.
func Command(streams *iostreams.Streams) *cobra.Command {
	var recoverOperation bool
	cmd := &cobra.Command{
		Use:   "uninstall <harness>",
		Short: "remove a previously installed harness self-projection",
		Long: "remove a previously installed harness self-projection.\n\n" +
			"Available harnesses: " + strings.Join(registry.Names, ", ") + ".",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				if recoverOperation {
					return kytavilyerr.New("validation.recovery-target-required", "--recover requires an explicit harness target")
				}
				_, err := fmt.Fprintf(streams.Out, "available harnesses: %s\nusage: ky-tavily uninstall <harness>\n", strings.Join(registry.Names, ", "))
				return err
			}
			harnessName := args[0]
			if !slices.Contains(registry.Names, harnessName) {
				quoted := make([]string, len(registry.Names))
				for i, name := range registry.Names {
					quoted[i] = fmt.Sprintf("%q", name)
				}
				return kytavilyerr.New("validation.unknown-harness",
					fmt.Sprintf("unknown harness %q — only %s is supported", harnessName, strings.Join(quoted, ", or ")))
			}

			flags := cliflags.FromContext(cmd.Context())

			// harnessName was already validated against registry.Names
			// above, so Lookup is guaranteed to find it here.
			h, _ := registry.Lookup(harnessName, "keyed")
			var dir string
			var err error
			if h.Plan != nil {
				dir, err = uninstallPlan(h, recoverOperation)
			} else if recoverOperation {
				return kytavilyerr.New("validation.recovery-unsupported", "--recover applies only to component-plan targets")
			} else {
				dir, err = h.Uninstall()
			}
			if err != nil {
				return err
			}

			if flags.JSON {
				payload := struct {
					Harness string `json:"harness"`
					Dir     string `json:"dir"`
				}{Harness: harnessName, Dir: dir}
				b, err := json.Marshal(payload)
				if err != nil {
					return err
				}
				_, err = fmt.Fprintln(streams.Out, string(b))
				return err
			}

			_, err = fmt.Fprintf(streams.Out, "uninstalled %s skill from %s\n", harnessName, dir)
			return err
		},
	}
	cmd.Flags().BoolVar(&recoverOperation, "recover", false, "explicitly resume this target's recorded incomplete uninstall after validating old/new content")
	surface.Annotate(cmd, surface.Plumbing)
	return cmd
}
