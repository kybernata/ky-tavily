package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/kybernata/ky-tavily/internal/projection"
	"github.com/kybernata/ky-tavily/internal/server"
	"github.com/kybernata/ky-tavily/internal/tavily"
)

const usage = `ky-tavily: standalone Tavily search, stdio MCP and consumer-owned agent projections

  search --query TEXT [--max-results 0..20] [--search-depth basic|fast|ultra-fast|advanced]
         [--topic general|news|finance] [--time-range day|week|month|year]
         [--access-mode keyed|keyless]
  mcp [--access-mode keyed|keyless]
  install [ky|pi] [--access-mode keyed|keyless]
  uninstall [ky|pi]
  doctor [ky|pi]
  version

Keyed access (default) reads TAVILY_API_KEY. Keyless must be explicit; no fallback.
Search emits JSON. MCP stdout is protocol-only. Bare projection verbs act on detected
targets (Ky config root, Pi ~/.pi root); named targets can be installed before use.
Projection flags may precede or follow the target. No account or billing setup.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out, stderr io.Writer) error {
	if len(args) == 0 {
		fmt.Fprint(out, usage)
		return nil
	}
	verb := args[0]
	args = args[1:]
	if verb == "help" || verb == "--help" || verb == "-h" {
		fmt.Fprint(out, usage)
		return nil
	}
	if verb == "version" {
		if len(args) != 0 {
			return errors.New("version takes no arguments")
		}
		fmt.Fprintln(out, "ky-tavily dev")
		return nil
	}
	f := flag.NewFlagSet(verb, flag.ContinueOnError)
	f.SetOutput(stderr)
	mode := f.String("access-mode", "keyed", "keyed or explicit free keyless access (no fallback)")
	var q tavily.Query
	var max int
	if verb == "search" {
		f.StringVar(&q.Query, "query", "", "public-information query")
		f.IntVar(&max, "max-results", 5, "vendor response size, 0 through 20")
		f.StringVar(&q.SearchDepth, "search-depth", "basic", "search depth")
		f.StringVar(&q.Topic, "topic", "general", "search topic")
		f.StringVar(&q.TimeRange, "time-range", "", "publication window")
	}
	name := ""
	if verb == "install" || verb == "uninstall" || verb == "doctor" {
		// Accept the established `install pi --flag` spelling as well as flags first.
		if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
			name = args[0]
			args = args[1:]
		}
	}
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if name == "" && f.NArg() == 1 && (verb == "install" || verb == "uninstall" || verb == "doctor") {
		name = f.Arg(0)
	} else if f.NArg() != 0 {
		return errors.New("unexpected positional arguments; see help")
	}
	client := tavily.Client{AccessMode: *mode}
	if *mode == "keyed" {
		client.APIKey = os.Getenv("TAVILY_API_KEY")
	}
	switch verb {
	case "search":
		q.MaxResults = &max
		r, err := client.Search(ctx, q)
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(r)
	case "mcp":
		// Missing credentials are a useful per-call error, not a reason to lose discovery.
		if *mode != "keyed" && *mode != "keyless" {
			return errors.New("access mode must be keyed or keyless")
		}
		return server.Run(ctx, client)
	case "install", "uninstall", "doctor":
		layout, err := projection.DefaultLayout(*mode)
		if err != nil {
			return err
		}
		names := projection.Targets
		if name != "" {
			names = []string{name}
		}
		var errs []error
		for _, n := range names {
			if name == "" && !layout.Detected(n) {
				fmt.Fprintf(out, "%s: not detected (supported)\n", n)
				continue
			}
			state, err := layout.Apply(verb, n)
			fmt.Fprintf(out, "%s: %s\n", n, state)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", n, err))
			}
		}
		return errors.Join(errs...)
	default:
		return fmt.Errorf("unknown command %q; see help", verb)
	}
}
