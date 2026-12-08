package discovery

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestAtLeastMin(t *testing.T) {
	for v, want := range map[string]bool{
		MinPathsVersion:                              true,
		MinPathsVersion + "+dirty":                   true,
		"v0.0.1-0.20261208190354-aaaaaaaaaaaa":       true,
		"v0.0.1-0.20261208190352-b1daf6fc5fd2":       false,
		"v0.0.1-0.20261208190353-a1daf6fc5fd2":       false,
		"v0.0.1":                                     true,
		"v0.0.0-20261209000000-aaaaaaaaaaaa":         false,
		"v0.5.0":                                     true,
		"v1.0.0-rc.1":                                true,
		"v0.0.1-0.20261208190353":                    false,
		"v0.0.1-0.20261208190353-b1daf6fc5fd2.extra": true,
		"(devel)":                                    false,
		"":                                           false,
		"0.5.0":                                      false,
		"v0.5":                                       false,
		"v01.5.0":                                    false,
		"v0.5.0-01":                                  false,
		"v0.5.0+":                                    false,
		"v0.0.1-0.100000000000000000000":             false,
		"v0.0.1-1":                                   true,
	} {
		if got := AtLeastMin(v); got != want {
			t.Errorf("AtLeastMin(%q) = %v, want %v", v, got, want)
		}
	}
}

func roots(t *testing.T) string {
	root := t.TempDir()
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(root, "run"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	return root
}

func put(t *testing.T, p, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func entry(app, configD string, caps string) string {
	return fmt.Sprintf(`{"schema":1,"application":%q,"config_d":%q,"capabilities":%s,"future":1}`, app, configD, caps)
}

func codes(fs []Finding) string {
	var s []string
	for _, f := range fs {
		s = append(s, f.Code)
	}
	return strings.Join(s, ",")
}

const allCaps = `["config.d","mcp.servers","skills.sources"]`

func TestRegistryAndRuntimeFindings(t *testing.T) {
	root := roots(t)
	reg := filepath.Join(root, "state/ky-applications")
	cfg := filepath.Join(root, "config")
	put(t, filepath.Join(reg, "xy.json"), entry("xy", cfg+"/xy/config.d", allCaps))
	put(t, filepath.Join(reg, "old.json"), entry("old", cfg+"/old/config.d", `["config.d"]`))
	put(t, filepath.Join(reg, "moved.json"), entry("moved", "/elsewhere/config.d", allCaps))
	put(t, filepath.Join(reg, "Bad.json"), entry("Bad", "", allCaps))
	put(t, filepath.Join(reg, "ky.json"), entry("ky", "", `[]`))
	put(t, filepath.Join(reg, "known.json"), entry("known", cfg+"/known/config.d", allCaps))
	put(t, filepath.Join(reg, "xy.lock"), "not read")
	put(t, filepath.Join(reg, "v2.json"), `{"schema":2,"application":"v2"}`)
	put(t, filepath.Join(reg, "mismatch.json"), entry("other", "", allCaps))
	put(t, filepath.Join(reg, "broken.json"), `{`)
	put(t, filepath.Join(reg, "big.json"), strings.Repeat(" ", maxFile+1))
	put(t, filepath.Join(root, "outside.json"), entry("linked", "", allCaps))
	if err := os.Symlink(filepath.Join(root, "outside.json"), filepath.Join(reg, "linked.json")); err != nil {
		t.Fatal(err)
	}
	run := filepath.Join(root, "run/ky")
	put(t, filepath.Join(run, "a.json"), `{"protocol":"x","initial_state":{"application":"xy"}}`)
	put(t, filepath.Join(run, "b.json"), `{"initial_state":{}}`)
	put(t, filepath.Join(run, "c.json"), `{"initial_state":{"application":"rt"}}`)
	put(t, filepath.Join(run, "d.json"), `[`)
	put(t, filepath.Join(run, "e.sock"), `ignored`)

	res := Merge(ReadRegistry(), ReadRuntime())
	fs := Findings(res, map[string]bool{"known": true})
	got := map[string]int{}
	for _, f := range fs {
		got[f.Code]++
	}
	want := map[string]int{CodeEntryInvalid: 6, CodeDiscovered: 4, CodeUnsupported: 1, CodeConfigDirMatch: 1, CodeNameRejected: 1}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: got %d want %d\n%v", k, got[k], v, fs)
		}
	}
	var xy []string
	for _, f := range fs {
		if f.Code == CodeDiscovered && strings.Contains(f.Message, `"xy"`) {
			xy = append(xy, f.Message)
		}
		if strings.HasPrefix(f.Code, "advisory.") == false {
			t.Errorf("non-advisory %s", f.Code)
		}
	}
	if len(xy) != 1 || !strings.Contains(xy[0], "registry, runtime") || !strings.Contains(xy[0], "`ky-tavily install ky@xy`") {
		t.Errorf("xy merged finding: %v", xy)
	}
	if strings.Contains(fmt.Sprint(fs), `namespace "ky"`) || strings.Contains(fmt.Sprint(fs), `"linked"`) {
		t.Errorf("ky or symlinked entry leaked: %v", fs)
	}
	// Nothing was created.
	if _, err := os.Stat(filepath.Join(root, "state/ky-tavily")); err == nil {
		t.Fatal("created ky-tavily state")
	}
}

func TestNothingPresentIsQuiet(t *testing.T) {
	root := roots(t)
	if fs := Findings(Merge(ReadRegistry(), ReadRuntime()), nil); len(fs) != 0 {
		t.Fatal(fs)
	}
	entries, _ := os.ReadDir(root)
	if len(entries) != 0 {
		t.Fatal("discovery created", entries)
	}
}

func TestRuntimeDirFallback(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", "")
	t.Setenv("TMPDIR", "/tmp/x")
	if got, want := RuntimeDir(), fmt.Sprintf("/tmp/x/ky-%d", os.Getuid()); got != want {
		t.Fatalf("%s != %s", got, want)
	}
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("HOME", "/h")
	if d, _ := RegistryDir(); d != "/h/.local/state/ky-applications" {
		t.Fatal(d)
	}
}

func script(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	put(t, p, "#!/bin/sh\n"+body+"\n")
	if err := os.Chmod(p, 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCandidates(t *testing.T) {
	root := t.TempDir()
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	first := script(t, a, "tool", "")
	put(t, filepath.Join(a, "data"), "x")
	if err := os.Symlink(first, filepath.Join(b, "alias")); err != nil && os.MkdirAll(b, 0o755) == nil {
		_ = os.Symlink(first, filepath.Join(b, "alias"))
	}
	t.Chdir(root)
	script(t, "relative", "rel", "")
	got := Candidates(strings.Join([]string{"", "relative", a, b, a}, string(os.PathListSeparator)))
	if len(got) != 1 || got[0] != first {
		t.Fatalf("candidates = %v", got)
	}
}

func TestProbeGates(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	for _, n := range []string{"ok", "devel", "old", "empty", "notky", "failing", "badjson", "schema2", "plain"} {
		script(t, bin, n, "")
	}
	versions := map[string]string{"ok": "v0.5.0", "devel": "(devel)", "old": "v0.0.1-0.20261208190352-b1daf6fc5fd2", "empty": "", "failing": "v0.5.0", "badjson": "v0.5.0", "schema2": "v0.5.0"}
	var ran []string
	var logs []string
	opts := ProbeOptions{
		Path: bin,
		ReadBuildInfo: func(p string) (string, bool, error) {
			name := filepath.Base(p)
			if name == "plain" {
				return "", false, fmt.Errorf("not a Go binary")
			}
			v, ok := versions[name]
			return v, ok, nil
		},
		Run: func(p string) ([]byte, error) {
			name := filepath.Base(p)
			ran = append(ran, name)
			switch name {
			case "failing":
				return nil, fmt.Errorf("exit status 1")
			case "badjson":
				return []byte("nope"), nil
			case "schema2":
				return []byte(`{"schema":2,"application":"s2"}`), nil
			}
			return []byte(entry("xy", "/c/xy/config.d", allCaps)), nil
		},
		Logf: func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) },
	}
	res := Probe(opts)
	if strings.Join(ran, ",") != "badjson,failing,ok,schema2" {
		t.Fatalf("ran %v", ran)
	}
	if len(res.Observations) != 1 || res.Observations[0].Source != "binary:"+filepath.Join(bin, "ok") {
		t.Fatalf("%+v", res.Observations)
	}
	probes := 0
	for _, inv := range res.Invalid {
		if inv.Probe {
			probes++
		}
	}
	if probes != 3 {
		t.Fatalf("%+v", res.Invalid)
	}
	fs := Findings(res, nil)
	if !strings.Contains(codes(fs), CodeProbeFailed) || strings.Count(codes(fs), CodeProbeFailed) != 3 {
		t.Fatalf("%v", fs)
	}
	if len(logs) != 3 {
		t.Fatalf("expected devel, old and empty diagnostics: %v", logs)
	}
}

func TestExecRunnerTimeoutKillsGroup(t *testing.T) {
	root := t.TempDir()
	marker := filepath.Join(root, "child-alive")
	p := script(t, root, "slow", fmt.Sprintf("(sleep 1; touch %s) &\nsleep 30", marker))
	start := time.Now()
	_, err := ExecRunner(300*time.Millisecond, 1024)(p)
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("err = %v", err)
	}
	if time.Since(start) > 5*time.Second {
		t.Fatal("not killed promptly")
	}
	time.Sleep(1500 * time.Millisecond)
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("process group survived the kill")
	}
}

func TestExecRunnerOutputCapAndExit(t *testing.T) {
	root := t.TempDir()
	big := script(t, root, "big", "yes x | head -c 5000; sleep 30")
	start := time.Now()
	if _, err := ExecRunner(10*time.Second, 1024)(big); err == nil || !strings.Contains(err.Error(), "exceeded") {
		t.Fatalf("err = %v", err)
	}
	if time.Since(start) > 5*time.Second {
		t.Fatal("cap did not kill")
	}
	ok := script(t, root, "ok", `echo '{"a":1}'; echo err >&2; cat >/dev/null`)
	out, err := ExecRunner(5*time.Second, 1024)(ok)
	if err != nil || strings.TrimSpace(string(out)) != `{"a":1}` {
		t.Fatalf("%q %v", out, err)
	}
	fail := script(t, root, "fail", "exit 3")
	if _, err := ExecRunner(5*time.Second, 1024)(fail); err == nil {
		t.Fatal("nonzero exit must fail")
	}
}

func TestExecRunnerKillsLeftoverGroupAfterNormalExit(t *testing.T) {
	root := t.TempDir()
	marker := filepath.Join(root, "late")
	p := script(t, root, "leaves", fmt.Sprintf("(sleep 1; touch %s) &\necho '{\"a\":1}'", marker))
	start := time.Now()
	out, err := ExecRunner(5*time.Second, 1024)(p)
	if err != nil || strings.TrimSpace(string(out)) != `{"a":1}` {
		t.Fatalf("%q %v", out, err)
	}
	if time.Since(start) > 800*time.Millisecond {
		t.Fatal("runner waited for the leftover child")
	}
	time.Sleep(1500 * time.Millisecond)
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("leftover child outlived the run")
	}
}

func TestFifoAndSymlinkEntriesDoNotBlock(t *testing.T) {
	root := roots(t)
	reg := filepath.Join(root, "state/ky-applications")
	if err := os.MkdirAll(reg, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(reg, "fifo.json"), 0o600); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(root, "target.json"), entry("lnk", "", allCaps))
	if err := os.Symlink(filepath.Join(root, "target.json"), filepath.Join(reg, "lnk.json")); err != nil {
		t.Fatal(err)
	}
	done := make(chan Result, 1)
	go func() { done <- ReadRegistry() }()
	select {
	case r := <-done:
		if len(r.Invalid) != 2 || len(r.Observations) != 0 {
			t.Fatalf("%+v", r)
		}
		for _, inv := range r.Invalid {
			if !strings.Contains(inv.Reason, "not a regular file") && !strings.Contains(inv.Reason, "symlink") {
				t.Fatalf("%+v", inv)
			}
		}
	case <-time.After(5 * time.Second):
		t.Fatal("reader blocked on a FIFO")
	}
}

func TestRuntimeFallbackDirRule(t *testing.T) {
	root := roots(t)
	t.Setenv("XDG_RUNTIME_DIR", "")
	t.Setenv("TMPDIR", filepath.Join(root, "tmp"))
	dir := RuntimeDir()
	put(t, filepath.Join(dir, "a.json"), `{"initial_state":{"application":"xy"}}`)
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	r := ReadRuntime()
	if len(r.Observations) != 0 || len(r.Invalid) != 1 || r.Invalid[0].Path != dir || !strings.Contains(r.Invalid[0].Reason, "0700") {
		t.Fatalf("0755 fallback dir must be ignored once: %+v", r)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if r := ReadRuntime(); len(r.Observations) != 1 || len(r.Invalid) != 0 {
		t.Fatalf("%+v", r)
	}
	// A symlinked fallback dir is refused.
	if err := os.Rename(dir, dir+".real"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dir+".real", dir); err != nil {
		t.Fatal(err)
	}
	if r := ReadRuntime(); len(r.Observations) != 0 || len(r.Invalid) != 1 {
		t.Fatalf("%+v", r)
	}
	// Owner check: a directory owned by someone else is refused.
	info, err := os.Lstat(dir + ".real")
	if err != nil {
		t.Fatal(err)
	}
	if fallbackDirProblem(info, os.Getuid()+1) == "" || fallbackDirProblem(info, os.Getuid()) != "" {
		t.Fatal("owner rule wrong")
	}
	// The XDG runtime dir is not subject to the fallback rule.
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(root, "xdg"))
	put(t, filepath.Join(root, "xdg/ky/a.json"), `{"initial_state":{"application":"xy"}}`)
	if err := os.Chmod(filepath.Join(root, "xdg/ky"), 0o755); err != nil {
		t.Fatal(err)
	}
	if r := ReadRuntime(); len(r.Observations) != 1 || len(r.Invalid) != 0 {
		t.Fatalf("%+v", r)
	}
}

// escaped runs a script that starts a setsid sleeper (recording its pid so the
// test can kill it) and then does body.
func escapedScript(t *testing.T, root, body string) (path, pidFile string) {
	t.Helper()
	pidFile = filepath.Join(root, "escaped.pid")
	path = script(t, root, "esc", fmt.Sprintf("setsid sh -c 'echo $$ > %s; exec sleep 8' &\nsleep 0.3\n%s", pidFile, body))
	t.Cleanup(func() {
		if b, err := os.ReadFile(pidFile); err == nil {
			var pid int
			if _, err := fmt.Sscan(string(b), &pid); err == nil {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	})
	return path, pidFile
}

func TestExecRunnerBoundedByEscapedDescendant(t *testing.T) {
	for name, tc := range map[string]struct {
		body    string
		timeout time.Duration
		want    string
	}{
		"exits with output held": {"echo '{}'", time.Second, "still open"},
		"timeout then held":      {"sleep 30", time.Second, "timed out"},
	} {
		t.Run(name, func(t *testing.T) {
			p, _ := escapedScript(t, t.TempDir(), tc.body)
			before := runtime.NumGoroutine()
			start := time.Now()
			_, err := ExecRunner(tc.timeout, 1024)(p)
			took := time.Since(start)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			if took > tc.timeout+ProbeGrace+500*time.Millisecond {
				t.Fatalf("took %s, want at most timeout + grace + margin", took)
			}
			time.Sleep(100 * time.Millisecond)
			if after := runtime.NumGoroutine(); after > before {
				t.Fatalf("goroutines leaked: %d -> %d", before, after)
			}
		})
	}
}
