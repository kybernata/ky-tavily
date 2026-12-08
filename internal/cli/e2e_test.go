package cli_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var binPath string

func TestMain(m *testing.M) {
	tmp, err := os.MkdirTemp("", "ky-tavily-e2e")
	if err != nil {
		panic(err)
	}
	binPath = filepath.Join(tmp, "ky-tavily")
	cmd := exec.Command("go", "build", "-o", binPath, "../../cmd/ky-tavily")
	if out, err := cmd.CombinedOutput(); err != nil {
		panic(fmt.Sprintf("build: %v\n%s", err, out))
	}
	code := m.Run()
	_ = os.RemoveAll(tmp)
	os.Exit(code)
}

type result struct {
	stdout, stderr string
	exit           int
}

func envFor(root string, extra ...string) []string {
	// HOME and all XDG roots are isolated, including fallback paths. No
	// target-specific production environment override or real credential needed.
	env := append(os.Environ(), "HOME="+root+"/home", "XDG_CONFIG_HOME="+root+"/config", "XDG_DATA_HOME="+root+"/data", "XDG_STATE_HOME="+root+"/state", "XDG_RUNTIME_DIR="+root+"/runtime", "TMPDIR="+root+"/tmp", "TAVILY_API_KEY=")
	return append(env, extra...)
}

func runBinary(t *testing.T, binary, root string, extra []string, args ...string) result {
	t.Helper()
	cmd := exec.Command(binary, args...)
	cmd.Env = envFor(root, extra...)
	var out, diagnostic bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &diagnostic
	err := cmd.Run()
	code := 0
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			code = e.ExitCode()
		} else {
			t.Fatal(err)
		}
	}
	return result{out.String(), diagnostic.String(), code}
}

func run(t *testing.T, root string, args ...string) result {
	t.Helper()
	return runBinary(t, binPath, root, nil, args...)
}

func expect(t *testing.T, r result, code int, text string) {
	t.Helper()
	if r.exit != code || !strings.Contains(r.stdout+r.stderr, text) {
		t.Fatalf("want %d %q; got %+v", code, text, r)
	}
}

func write(t *testing.T, p, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func receipt(root, name string) string {
	return filepath.Join(root, "state/ky-tavily/install", name, ".ky-tavily-manifest-stamp.json")
}

func skill(root, name string) string {
	if name == "ky" {
		return filepath.Join(root, "data/ky-tavily/ky/skills/researching-with-tavily/SKILL.md")
	}
	return filepath.Join(root, "home/.pi/agent/skills/researching-with-tavily/SKILL.md")
}

func state(t *testing.T, root, target, want string) {
	t.Helper()
	r := run(t, root, "doctor", "--json")
	var payload struct {
		Targets []struct{ Harness, State string }
	}
	if err := json.Unmarshal([]byte(r.stdout), &payload); err != nil {
		t.Fatalf("doctor: %+v %v", r, err)
	}
	for _, v := range payload.Targets {
		if v.Harness == target {
			if v.State != want {
				t.Fatalf("want %s=%s: %+v", target, want, r)
			}
			return
		}
	}
	t.Fatalf("missing target %s: %+v", target, r)
}

func TestArgumentsErrorsAndManifest(t *testing.T) {
	root := t.TempDir()
	for _, args := range [][]string{{"--bogus"}, {"unknown"}, {"version", "unexpected"}, {"manifest", "unexpected"}, {"doctor", "unexpected"}, {"mcp", "unexpected"}, {"search", "--query", "public", "unexpected"}, {"install", "ky", "pi"}, {"uninstall", "ky", "pi"}} {
		r := run(t, root, args...)
		if r.exit != 2 || r.stdout != "" {
			t.Fatalf("%v: %+v", args, r)
		}
		jsonResult := run(t, root, append([]string{"--json"}, args...)...)
		if jsonResult.exit != 2 || jsonResult.stdout != "" || !json.Valid([]byte(jsonResult.stderr)) {
			t.Fatalf("usage envelope %v: %+v", args, jsonResult)
		}
	}
	for _, args := range [][]string{{"search", "--query", "public"}, {"search", "--query", "public", "--max-results", "21"}, {"mcp", "--access-mode", "invalid"}, {"install", "ky", "--access-mode", "invalid"}} {
		r := run(t, root, append(args, "--json")...)
		expect(t, r, 1, `"code":"validation.`)
		if r.stdout != "" || !json.Valid([]byte(r.stderr)) {
			t.Fatalf("failure envelope: %+v", r)
		}
	}
	r := run(t, root, "manifest", "--json")
	expect(t, r, 0, `"contract":"toolsmith/v1"`)
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(r.stdout), &m); err != nil {
		t.Fatal(err)
	}
	var digest string
	if err := json.Unmarshal(m["manifest_digest"], &digest); err != nil {
		t.Fatal(err)
	}
	canonical := bytes.TrimSpace(bytes.Replace([]byte(r.stdout), []byte(digest), nil, 1))
	if want := fmt.Sprintf("sha256:%x", sha256.Sum256(canonical)); digest != want {
		t.Fatalf("digest=%s want=%s", digest, want)
	}
	if again := run(t, root, "manifest", "--json"); again.stdout != r.stdout {
		t.Fatal("nondeterministic manifest")
	}
	var verbs []struct {
		Name, Kind, Usage string
		Args              []struct {
			Name     string
			Required bool
		}
	}
	if err := json.Unmarshal(m["verbs"], &verbs); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, v := range verbs {
		seen[v.Name] = true
		if v.Name == "mcp" && v.Kind != "control-plane" {
			t.Fatal(v)
		}
		if v.Name == "search" {
			if v.Kind != "plumbing" || v.Usage != "" || len(v.Args) != 6 {
				t.Fatal(v)
			}
			required := false
			for _, a := range v.Args {
				if a.Name == "query" {
					required = a.Required
				}
			}
			if !required {
				t.Fatal("query not required")
			}
		}
		if v.Name == "install" && v.Usage != "[harness]" {
			t.Fatal(v)
		}
	}
	if len(seen) != 7 || !seen["search"] || !seen["mcp"] {
		t.Fatal(seen)
	}
}

func TestUsageErrorOutputSelection(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		json bool
	}{
		{"unknown/json-before", []string{"search", "--json", "--bogus"}, true},
		{"unknown/json-after", []string{"search", "--bogus", "--json"}, true},
		{"typed/json-before", []string{"search", "--json", "--query", "public", "--max-results", "x"}, true},
		{"typed/json-after", []string{"search", "--query", "public", "--max-results", "x", "--json=true"}, true},
		{"unknown/false-after", []string{"search", "--json", "--bogus", "--json=false"}, false},
		{"typed/false-after", []string{"search", "--json=true", "--max-results", "x", "--json=false"}, false},
		{"unknown/true-after-false", []string{"search", "--json=false", "--bogus", "--json=true"}, true},
		{"typed/false-before", []string{"search", "--json=false", "--max-results", "x"}, false},
		{"unknown/terminated", []string{"search", "--bogus", "--", "--json"}, false},
		{"typed/terminated", []string{"search", "--max-results", "x", "--", "--json=true"}, false},
		{"unknown/terminated-false", []string{"search", "--json", "--bogus", "--", "--json=false"}, true},
		{"unknown/query-value", []string{"search", "--bogus", "--query", "--json"}, false},
		{"typed/query-value", []string{"search", "--max-results", "x", "--query", "--json=true"}, false},
		{"typed/typed-value", []string{"search", "--max-results", "--json"}, false},
		{"unknown/attached-value", []string{"search", "--bogus", "--query=--json"}, false},
		{"unknown/value-is-false", []string{"search", "--json", "--bogus", "--query", "--json=false"}, true},
		{"opaque/query-value", []string{"search", "--query", "--json=false --bogus", "--max-results", "x"}, false},
		{"command/query-value", []string{"search", "--query", "mcp", "--max-results", "x", "--json"}, true},
		{"mcp/selector-is-value", []string{"mcp", "--access-mode", "--json", "--bogus"}, false},
		{"install/selector-is-value", []string{"install", "--access-mode", "--json", "--bogus"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := run(t, t.TempDir(), tc.args...)
			if r.exit != 2 || r.stdout != "" || json.Valid([]byte(r.stderr)) != tc.json {
				t.Fatalf("json=%t: %+v", tc.json, r)
			}
			if tc.json && !strings.Contains(r.stderr, `"code":"validation.usage"`) {
				t.Fatalf("wrong usage error envelope: %+v", r)
			}
			if !tc.json && !strings.HasPrefix(r.stderr, "ky-tavily:") {
				t.Fatalf("missing human usage error: %+v", r)
			}
		})
	}
}

func TestMalformedUsageErrorOutputSelection(t *testing.T) {
	// Cover both invalid long-name prefixes, with and without attached data,
	// not just the two reported spellings. Values use the same bytes intact.
	for _, malformed := range []string{"---bogus", "----json", "---", "---json=false", "--=bogus", "--=", "--==false"} {
		for _, tc := range []struct {
			name    string
			args    []string
			json    bool
			message string
		}{
			{"json-after", []string{"search", malformed, "--json"}, true, "bad flag syntax: " + malformed},
			{"json-before", []string{"search", "--json", malformed}, true, "bad flag syntax: " + malformed},
			{"false-after", []string{"search", "--json", malformed, "--json=false"}, false, "bad flag syntax: " + malformed},
			{"true-after-false", []string{"search", "--json=false", malformed, "--json=true"}, true, "bad flag syntax: " + malformed},
			{"terminated", []string{"search", malformed, "--", "--json"}, false, "bad flag syntax: " + malformed},
			{"terminated-false", []string{"search", "--json", malformed, "--", "--json=false"}, true, "bad flag syntax: " + malformed},
			{"query-value", []string{"search", "--query", malformed, "--bogus", "--json"}, true, "unknown flag: --bogus"},
			{"query-value-false", []string{"search", "--json", "--query", malformed, "--bogus", "--json=false"}, false, "unknown flag: --bogus"},
			{"attached-query-value", []string{"search", "--query=" + malformed, "--bogus", "--json"}, true, "unknown flag: --bogus"},
			{"typed-value", []string{"search", "--max-results", malformed, "--json"}, true, "invalid argument"},
			{"selector-is-value", []string{"search", malformed, "--query", "--json"}, false, "bad flag syntax: " + malformed},
			{"false-is-value", []string{"search", "--json", malformed, "--query", "--json=false"}, true, "bad flag syntax: " + malformed},
		} {
			t.Run(malformed+"/"+tc.name, func(t *testing.T) {
				r := run(t, t.TempDir(), tc.args...)
				if r.exit != 2 || r.stdout != "" || json.Valid([]byte(r.stderr)) != tc.json {
					t.Fatalf("json=%t: %+v", tc.json, r)
				}
				message := r.stderr
				if tc.json {
					var envelope struct {
						Error struct{ Code, Message string }
					}
					if err := json.Unmarshal([]byte(r.stderr), &envelope); err != nil {
						t.Fatal(err)
					}
					if envelope.Error.Code != "validation.usage" {
						t.Fatalf("wrong usage code: %+v", r)
					}
					message = envelope.Error.Message
				} else if !strings.HasPrefix(message, "ky-tavily:") {
					t.Fatalf("missing human usage error: %+v", r)
				}
				if !strings.Contains(message, tc.message) {
					t.Fatalf("changed Cobra error: want %q, got %+v", tc.message, r)
				}
			})
		}
	}
}

func TestKyPiLifecycleAndOwnership(t *testing.T) {
	for _, name := range []string{"ky", "pi"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			fragment := filepath.Join(root, "config/ky/config.d/ky-tavily.yaml")
			neighbor := filepath.Join(root, "config/ky/config.d/other.yaml")
			main := filepath.Join(root, "config/ky/config.yaml")
			write(t, neighbor, "other app 37\n")
			write(t, main, "mcp:\n  servers:\n    tavily:\n      enabled: false\nskills:\n  sources:\n    ky-tavily:\n      enabled: false\n")
			mainBefore := read(t, main)
			state(t, root, name, "missing")
			expect(t, run(t, root, "install", name), 0, "installed")
			state(t, root, name, "current")
			p := skill(root, name)
			body := read(t, p)
			if !strings.Contains(body, "untrusted evidence") || !strings.Contains(body, "--query") || strings.Contains(body, "| '"+binPath+"' mcp") {
				t.Fatal("bad generated skill", body)
			}
			if name == "ky" {
				config := read(t, fragment)
				if !strings.Contains(config, "from_env: TAVILY_API_KEY") || !strings.Contains(config, "- mcp") {
					t.Fatal(config)
				}
			}
			before, err := os.Stat(receipt(root, name))
			if err != nil {
				t.Fatal(err)
			}
			outputBefore, err := os.Stat(p)
			if err != nil {
				t.Fatal(err)
			}
			expect(t, run(t, root, "install", name, "--force"), 0, "current")
			after, err := os.Stat(receipt(root, name))
			if err != nil {
				t.Fatal(err)
			}
			outputAfter, err := os.Stat(p)
			if err != nil {
				t.Fatal(err)
			}
			if !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) || !os.SameFile(outputBefore, outputAfter) {
				t.Fatal("current reinstall wrote content/receipt")
			}
			write(t, neighbor, "other app changed 91\n")
			state(t, root, name, "current")
			// Version attribution alone is not freshness (do not render it into skills).
			var stamp map[string]any
			if err := json.Unmarshal([]byte(read(t, receipt(root, name))), &stamp); err != nil {
				t.Fatal(err)
			}
			stamp["toolVersion"] = "other-version"
			b, err := json.Marshal(stamp)
			if err != nil {
				t.Fatal(err)
			}
			write(t, receipt(root, name), string(b))
			state(t, root, name, "current")
			versionOnlyBefore, err := os.Stat(receipt(root, name))
			if err != nil {
				t.Fatal(err)
			}
			expect(t, run(t, root, "install", name, "--force"), 0, "current")
			versionOnlyAfter, err := os.Stat(receipt(root, name))
			if err != nil {
				t.Fatal(err)
			}
			if !os.SameFile(versionOnlyBefore, versionOnlyAfter) || read(t, receipt(root, name)) != string(b) {
				t.Fatal("version-only reinstall rewrote receipt")
			}
			// Explicit access-mode upgrade changes desired output, not operator main config.
			expect(t, run(t, root, "install", name, "--access-mode", "keyless"), 0, "installed")
			state(t, root, name, "stale") // doctor defaults to keyed
			if name == "ky" && strings.Contains(read(t, fragment), "TAVILY_API_KEY") {
				t.Fatal("keyless projection forwards credentials")
			}
			if read(t, main) != mainBefore {
				t.Fatal("operator disables changed")
			}
			write(t, p, "operator edit")
			state(t, root, name, "modified")
			expect(t, run(t, root, "install", name), 3, "force")
			expect(t, run(t, root, "uninstall", name), 3, "reconcile")
			expect(t, run(t, root, "install", name, "--force"), 0, "installed")
			if err := os.Remove(p); err != nil {
				t.Fatal(err)
			}
			state(t, root, name, "modified")
			expect(t, run(t, root, "uninstall", name), 3, "reconcile")
			expect(t, run(t, root, "install", name, "--force"), 0, "installed")
			expect(t, run(t, root, "uninstall", name), 0, "uninstalled")
			state(t, root, name, "missing")
			if read(t, neighbor) != "other app changed 91\n" || read(t, main) != mainBefore {
				t.Fatal("changed neighbors/main")
			}
			// Identical but unreceipted output is still foreign.
			write(t, p, body)
			state(t, root, name, "unowned_conflict")
			expect(t, run(t, root, "install", name), 3, "force")
			expect(t, run(t, root, "uninstall", name), 3, "reconcile")
			expect(t, run(t, root, "install", name, "--force"), 0, "installed")
			write(t, receipt(root, name), "invalid receipt")
			state(t, root, name, "incompatible")
			expect(t, run(t, root, "install", name, "--force"), 3, "invalid receipt")
		})
	}
}

func TestSymlinksAndSharedScope(t *testing.T) {
	for _, ancestor := range []bool{false, true} {
		t.Run(fmt.Sprint(ancestor), func(t *testing.T) {
			root := t.TempDir()
			external := filepath.Join(t.TempDir(), "outside")
			write(t, external, "external bytes")
			p := filepath.Join(root, "config/ky/config.d/ky-tavily.yaml")
			if ancestor {
				p = filepath.Dir(p)
				external = filepath.Dir(external)
			}
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(external, p); err != nil {
				t.Fatal(err)
			}
			expect(t, run(t, root, "install", "ky", "--force"), 3, "symlink")
			if ancestor {
				external = filepath.Join(external, "outside")
			}
			if read(t, external) != "external bytes" {
				t.Fatal("followed symlink")
			}
		})
	}
	root := t.TempDir()
	expect(t, run(t, root, "install", "ky"), 0, "installed")
	p := receipt(root, "ky")
	text := read(t, p)
	write(t, p, strings.ReplaceAll(text, "ky-tavily.yaml", "other.yaml"))
	neighbor := filepath.Join(root, "config/ky/config.d/other.yaml")
	write(t, neighbor, "foreign app")
	expect(t, run(t, root, "uninstall", "ky"), 3, "scope")
	expect(t, run(t, root, "install", "ky", "--force"), 3, "scope")
	if read(t, neighbor) != "foreign app" {
		t.Fatal("forged receipt expanded scope")
	}
}

func TestAssetOverrideAndBareDetection(t *testing.T) {
	root := t.TempDir()
	expect(t, run(t, root, "install", "--json"), 0, "skipped")
	write(t, filepath.Join(root, "config/ky/config.d/ky-tavily.yaml"), "foreign fragment")
	if err := os.MkdirAll(filepath.Join(root, "home/.pi"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := run(t, root, "install", "--json")
	expect(t, r, 1, `"harness":"pi","status":"installed"`)
	if !strings.Contains(r.stderr, `"code":"install.findings-present"`) {
		t.Fatalf("missing findings verdict: %+v", r)
	}
	write(t, filepath.Join(root, "config/ky-tavily/agent-guidance.md"), "override evidence 73")
	expect(t, run(t, root, "install", "pi"), 0, "installed")
	if !strings.Contains(read(t, skill(root, "pi")), "override evidence 73") {
		t.Fatal("override not materialized")
	}
	write(t, filepath.Join(root, "config/ky-tavily/templates/skills/pi/description.txt"), "two\nlines")
	expect(t, run(t, root, "install", "pi", "--json"), 1, "validation.skill-description")
}
