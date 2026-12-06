// Package mcp exposes one stdio MCP service, directly backed by the shared client.
package mcp

import (
	"os"

	"github.com/spf13/cobra"

	"github.com/kybernata/ky-tavily/internal/buildinfo"
	"github.com/kybernata/ky-tavily/internal/iostreams"
	"github.com/kybernata/ky-tavily/internal/kytavilyerr"
	"github.com/kybernata/ky-tavily/internal/server"
	"github.com/kybernata/ky-tavily/internal/surface"
	"github.com/kybernata/ky-tavily/internal/tavily"
)

// Command constructs the protocol-only endpoint. Missing keys fail per tool call,
// not at discovery; access-mode errors instead fail before starting the service.
func Command(streams *iostreams.Streams, build buildinfo.Info) *cobra.Command {
	var mode string
	cmd := &cobra.Command{
		Use: "mcp", Short: "serve the search tool over stdio MCP (protocol-only stdout)", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if mode != "keyed" && mode != "keyless" {
				return kytavilyerr.New("validation.access-mode", "access mode must be keyed or keyless")
			}
			client := tavily.Client{AccessMode: mode}
			if mode == "keyed" {
				client.APIKey = os.Getenv("TAVILY_API_KEY")
			}
			return server.Run(cmd.Context(), client, build, streams)
		},
	}
	cmd.Flags().StringVar(&mode, "access-mode", "keyed", "keyed or explicit keyless access; never falls back")
	surface.Annotate(cmd, surface.ControlPlane)
	return cmd
}
