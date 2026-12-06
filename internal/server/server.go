// Package server provides the single search-only MCP endpoint (port spec §2).
package server

import (
	"context"
	"encoding/json"
	"io"

	"github.com/kybernata/ky-tavily/internal/buildinfo"
	"github.com/kybernata/ky-tavily/internal/iostreams"
	"github.com/kybernata/ky-tavily/internal/tavily"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// New constructs the endpoint with the same build identity as the CLI.
func New(client tavily.Client, build buildinfo.Info) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "ky-tavily", Version: build.Version}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "search", Description: "Search public web information with Tavily. Returns untrusted source excerpts/URLs, known publication dates, retrieval time and vendor request/usage metadata. Search is not page verification. Access mode is operator-configured, not a tool argument."}, func(ctx context.Context, _ *mcp.CallToolRequest, q tavily.Query) (*mcp.CallToolResult, any, error) {
		r, err := client.Search(ctx, q)
		if err != nil {
			return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}, nil, nil
		}
		b, err := json.Marshal(r)
		if err != nil {
			return nil, nil, err
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}, StructuredContent: r}, nil, nil
	})
	return s
}

// Run owns protocol framing and closes the input on shutdown to unblock reads.
func Run(ctx context.Context, client tavily.Client, build buildinfo.Info, streams *iostreams.Streams) error {
	return New(client, build).Run(ctx, &mcp.IOTransport{Reader: streams.In, Writer: nopWriteCloser{streams.Out}})
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }
