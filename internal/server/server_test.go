package server_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kybernata/ky-tavily/internal/buildinfo"
	"github.com/kybernata/ky-tavily/internal/iostreams"
	"github.com/kybernata/ky-tavily/internal/server"
	"github.com/kybernata/ky-tavily/internal/tavily"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPDiscoveryCallAndMissingCredentials(t *testing.T) {
	for _, mode := range []string{"keyed", "keyless"} {
		t.Run(mode, func(t *testing.T) {
			calls := 0
			h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls++
				_, _ = fmt.Fprint(w, `{"results":[{"title":"Evidence","url":"https://example.org/mcp","content":"asymmetric evidence 37"}],"request_id":"mcp-19"}`)
			}))
			defer h.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			a, b := mcp.NewInMemoryTransports()
			ss, err := server.New(tavily.Client{AccessMode: mode, URL: h.URL}, buildinfo.Info{Version: "test"}).Connect(ctx, a, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = ss.Close() }()
			cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, b, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = cs.Close() }()
			tools, err := cs.ListTools(ctx, nil)
			if err != nil || len(tools.Tools) != 1 || tools.Tools[0].Name != "search" {
				t.Fatal(tools, err)
			}
			r, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "search", Arguments: map[string]any{"query": "public"}})
			if err != nil {
				t.Fatal(err)
			}
			if mode == "keyed" {
				if !r.IsError || calls != 0 {
					t.Fatal("missing credential did not stay local")
				}
			} else if r.IsError || calls != 1 || r.StructuredContent == nil {
				t.Fatalf("lost MCP result %+v calls=%d", r, calls)
			}
		})
	}
}

func TestMCPCancellationKeepsServerUsable(t *testing.T) {
	seen, canceled := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		if calls.Add(1) == 1 {
			close(seen)
			<-r.Context().Done()
			close(canceled)
			return
		}
		_, _ = fmt.Fprint(w, `{"results":[]}`)
	}))
	defer h.Close()
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	in, clientOut := io.Pipe()
	clientIn, out := io.Pipe()
	serverDone := make(chan error, 1)
	go func() {
		serverDone <- server.Run(ctx, tavily.Client{AccessMode: "keyless", URL: h.URL}, buildinfo.Info{Version: "test"}, &iostreams.Streams{In: in, Out: out, Err: io.Discard})
	}()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, &mcp.IOTransport{Reader: clientIn, Writer: clientOut}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()
	callCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := cs.CallTool(callCtx, &mcp.CallToolParams{Name: "search", Arguments: map[string]any{"query": "public"}})
		done <- err
	}()
	select {
	case <-seen:
	case <-ctx.Done():
		t.Fatal("no delivery")
	}
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("canceled call succeeded")
		}
	case <-ctx.Done():
		t.Fatal("call stuck")
	}
	select {
	case <-canceled:
	case <-ctx.Done():
		t.Fatal("HTTP cancellation not propagated")
	}
	r, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "search", Arguments: map[string]any{"query": "different public query"}})
	if err != nil || r.IsError || calls.Load() != 2 {
		t.Fatalf("server not reusable or replayed: %+v %v calls=%d", r, err, calls.Load())
	}
	_ = cs.Close()
	select {
	case err := <-serverDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("injected stdio server did not close")
	}
}
