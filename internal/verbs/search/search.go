// Package search exposes the shared Tavily search primitive, without an LLM loop.
package search

import (
	"encoding/json"
	"os"

	"github.com/spf13/cobra"

	"github.com/kybernata/ky-tavily/internal/iostreams"
	"github.com/kybernata/ky-tavily/internal/kytavilyerr"
	"github.com/kybernata/ky-tavily/internal/surface"
	"github.com/kybernata/ky-tavily/internal/tavily"
)

// Command constructs search; both human and automation callers receive JSON.
func Command(streams *iostreams.Streams) *cobra.Command {
	var q tavily.Query
	var maxResults int
	var mode string
	cmd := &cobra.Command{
		Use: "search", Short: "search public web information with Tavily; returns source evidence as JSON",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			q.MaxResults = &maxResults
			if err := q.Validate(); err != nil {
				return kytavilyerr.New("validation.query", err.Error())
			}
			client := tavily.Client{AccessMode: mode}
			if mode == "keyed" {
				client.APIKey = os.Getenv("TAVILY_API_KEY")
			}
			if err := client.Validate(); err != nil {
				return kytavilyerr.New("validation.access", err.Error())
			}
			result, err := client.Search(cmd.Context(), q)
			if err != nil {
				// Service/transport failures are anticipated, not chassis failures.
				// Search has already sanitized them and never retries uncertain delivery.
				return kytavilyerr.New("advisory.search-failed", err.Error())
			}
			return json.NewEncoder(streams.Out).Encode(result)
		},
	}
	cmd.Flags().StringVar(&q.Query, "query", "", "public-information query (never secrets)")
	cmd.Flags().IntVar(&maxResults, "max-results", 5, "maximum sources, 0 through 20 (vendor response size)")
	cmd.Flags().StringVar(&q.SearchDepth, "search-depth", "basic", "basic, fast, ultra-fast, or advanced (two credits)")
	cmd.Flags().StringVar(&q.Topic, "topic", "general", "general, news, or finance")
	cmd.Flags().StringVar(&q.TimeRange, "time-range", "", "day, week, month, or year; optional")
	cmd.Flags().StringVar(&mode, "access-mode", "keyed", "keyed or explicit keyless access; never falls back")
	_ = cmd.MarkFlagRequired("query")
	surface.Annotate(cmd, surface.Plumbing)
	return cmd
}
