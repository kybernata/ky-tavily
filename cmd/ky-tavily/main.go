// Command ky-tavily is the entrypoint for the ky-tavily CLI. It does nothing
// beyond constructing the root command, calling Execute, and mapping the
// result to an exit code — every other concern belongs to internal/cli and
// the verb packages it registers (CONTRACT.md C1.2).
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/kybernata/ky-tavily/internal/buildinfo"
	"github.com/kybernata/ky-tavily/internal/cli"
	"github.com/kybernata/ky-tavily/internal/iostreams"
)

// version, commit, and date are set via -ldflags at build time. Both the
// Makefile's build/cross-compile targets and the Nix buildGoModule package
// target this exact package path and these exact var names (C1.7) — a
// locally-built binary and a Nix-built one carry identical labels.
var (
	version = "dev"
	commit  = "unknown"
	date    = "unknown"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	streams := iostreams.System()
	build := buildinfo.Info{Version: version, Commit: commit, Date: date}
	root := cli.NewRootCommand(streams, build)
	root.SetContext(ctx)
	code := cli.Execute(root, streams, os.Args[1:])
	stop()
	os.Exit(code)
}
