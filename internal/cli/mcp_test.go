package cli_test

import (
	"bytes"
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The built executable must discover without credentials, keep errors in
// protocol frames, and accept another request rather than exit after one failure.
func TestExecutableMCPMissingKeyAndReuse(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binPath, "mcp")
	cmd.Env = envFor(t.TempDir())
	var diagnostics bytes.Buffer
	cmd.Stderr = &diagnostics
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "acceptance", Version: "1"}, nil).Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()
	for _, query := range []string{"first public query", "different second query"} {
		tools, err := cs.ListTools(ctx, nil)
		if err != nil || len(tools.Tools) != 1 || tools.Tools[0].Name != "search" {
			t.Fatalf("discovery: %+v %v", tools, err)
		}
		r, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "search", Arguments: map[string]any{"query": query}})
		if err != nil || r == nil || !r.IsError {
			t.Fatalf("expected tool-level missing-key failure: %+v %v", r, err)
		}
		if len(r.Content) != 1 {
			t.Fatalf("lost error content: %+v", r)
		}
		message, ok := r.Content[0].(*mcp.TextContent)
		if !ok || !strings.Contains(message.Text, "TAVILY_API_KEY") {
			t.Fatalf("wrong error: %+v", r)
		}
	}
	if err := cs.Close(); err != nil {
		t.Fatal(err)
	}
	if diagnostics.Len() != 0 {
		t.Fatalf("unexpected process-level failure: %s", diagnostics.String())
	}
}
