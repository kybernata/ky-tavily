package cli

import (
	"errors"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kybernata/ky-tavily/internal/exitcode"
	"github.com/kybernata/ky-tavily/internal/iostreams"
)

import "github.com/kybernata/ky-tavily/internal/kytavilyerr"

// Execute runs root and returns the process exit code, per the contract's
// exit-code table (C2.4). It distinguishes a Cobra argument-parsing error
// (code 2) from a verb-raised structured error (codes 1/3/4, read off the
// error's own code field) and from a silent parity exit (the verb's own
// code, nothing rendered) — distinct return paths, not one blanket
// non-zero exit.
func Execute(root *cobra.Command, streams *iostreams.Streams, args []string) int {
	usageJSON := usageOutputJSON(root, args)
	root.SetArgs(args)
	classifyRunEFailures(root)
	cmd, err := root.ExecuteC()
	if err == nil {
		return exitcode.Success
	}

	var serr *exitcode.SilentError
	if errors.As(err, &serr) {
		return serr.Code
	}

	var terr *kytavilyerr.Error
	if errors.As(err, &terr) {
		jsonOut, _ := cmd.Flags().GetBool("json")
		kytavilyerr.Render(streams.Err, verbPath(root, cmd), terr, jsonOut)
		return exitcode.FromError(terr)
	}

	// Anything that isn't our own structured error type reached here outside
	// a RunE callback (bad flags, unknown command, Args validation, hooks) —
	// a usage error, not a verb failure.
	kytavilyerr.Render(streams.Err, verbPath(root, cmd), kytavilyerr.New("validation.usage", err.Error()), usageJSON)
	return exitcode.Usage
}

// usageOutputJSON reads output selection independently of Cobra's partial
// parse on failure. Walk declared flag arity, not flag validation: even a
// malformed option cannot stop selection, but a malformed-looking value is
// consumed intact. Cobra still validates the untouched argv and owns its error.
func usageOutputJSON(root *cobra.Command, args []string) bool {
	cmd, _, _ := root.Find(args)
	cmd.InitDefaultHelpFlag()
	flags := cmd.Flags()
	flags.AddFlagSet(cmd.InheritedFlags())
	jsonOut := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		if !strings.HasPrefix(arg, "--") {
			// --json has no shorthand. Other short flags may be clustered,
			// have attached values, or consume the next argument as a value.
			if strings.HasPrefix(arg, "-") {
				for j := 1; j < len(arg); j++ {
					flag := flags.ShorthandLookup(arg[j : j+1])
					if flag != nil && flag.NoOptDefVal == "" {
						if j == len(arg)-1 && i+1 < len(args) {
							i++
						}
						break
					}
					if j+1 < len(arg) && arg[j+1] == '=' {
						break
					}
				}
			}
			continue
		}
		name, value, attached := strings.Cut(arg[2:], "=")
		flag := flags.Lookup(name)
		if flag == nil {
			continue // Unknown/malformed option; do not guess that it takes a value.
		}
		if !attached {
			value = flag.NoOptDefVal
			if value == "" && i+1 < len(args) {
				i++
				value = args[i]
			}
		}
		if flag.Name == "json" {
			if selected, err := strconv.ParseBool(value); err == nil {
				jsonOut = selected
			}
		}
	}
	return jsonOut
}

// classifyRunEFailures preserves verb-owned structured and silent errors,
// while giving plain RunE failures the internal code and shared renderer.
// Cobra invokes Args and flag validation before RunE, so those failures
// remain on Execute's usage path.
func classifyRunEFailures(root *cobra.Command) {
	for _, cmd := range root.Commands() {
		classifyRunEFailures(cmd)
	}
	if root.RunE == nil {
		return
	}
	runE := root.RunE
	root.RunE = func(cmd *cobra.Command, args []string) error {
		err := runE(cmd, args)
		if err == nil {
			return nil
		}
		var structured *kytavilyerr.Error
		var silent *exitcode.SilentError
		if errors.As(err, &structured) || errors.As(err, &silent) {
			return err
		}
		return kytavilyerr.New("internal.command-failed", err.Error())
	}
}

// verbPath names the failing verb for the human-mode
// "ky-tavily: <verb>: <message>" line — the full subcommand path minus the
// root command's own name, so nested verbs (e.g. "step create") read
// naturally without redesign later.
func verbPath(root, cmd *cobra.Command) string {
	path := strings.TrimPrefix(cmd.CommandPath(), root.Name())
	return strings.TrimSpace(path)
}
