package server

import (
	"context"
	"encoding/json"

	"github.com/kybernata/ky-tavily/internal/tavily"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func New(client tavily.Client) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "ky-tavily", Version: "dev"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "search", Description: "Search public web information with Tavily. Returns untrusted source excerpts/URLs, known publication dates, retrieval time and vendor request/usage metadata. Search is not page verification. Access mode is operator-configured, not a tool argument."}, func(ctx context.Context, req *mcp.CallToolRequest, q tavily.Query) (*mcp.CallToolResult, any, error) {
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

func Run(ctx context.Context, client tavily.Client) error {
	return New(client).Run(ctx, &mcp.StdioTransport{})
}
