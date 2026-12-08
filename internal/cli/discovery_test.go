package cli_test

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const fakeMain = `package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	ky "github.com/kybernata/ky"
)

func main() {
	if m := os.Getenv("FAKE_MARKER"); m != "" {
		_ = os.WriteFile(m+"."+os.Args[0][strings.LastIndex(os.Args[0], "/")+1:], []byte(strings.Join(os.Args, " ")), 0o600)
	}
	_ = ky.Name
	if len(os.Args) == 3 && os.Args[1] == "paths" && os.Args[2] == "--json" {
		_, _ = io.ReadAll(os.Stdin)
		fmt.Fprintln(os.Stderr, "diagnostic noise")
		switch os.Getenv("FAKE_MODE") {
		case "sleep":
			time.Sleep(time.Minute)
		case "fail":
			os.Exit(3)
		case "big":
			fmt.Print(strings.Repeat("x", 200000))
		case "bad":
			fmt.Print("nope")
		default:
			fmt.Print(os.Getenv("FAKE_JSON"))
		}
	}
}
`

var (
	fakeOnce  sync.Once
	fakeProxy string
	fakeBase  string
	fakeErr   error
	fakeBuilt = map[string]string{}
	fakeMu    sync.Mutex
)

func zipModule(path, version, dst string) error {
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	w := zip.NewWriter(f)
	prefix := path + "@" + version + "/"
	for name, body := range map[string]string{"go.mod": "module " + path + "\n\ngo 1.21\n", "ky.go": "package ky\n\nconst Name = \"ky\"\n"} {
		fw, err := w.Create(prefix + name)
		if err != nil {
			return err
		}
		if _, err := fw.Write([]byte(body)); err != nil {
			return err
		}
	}
	return w.Close()
}

// fakeSetup makes a local file module proxy serving a stand-in for the Ky
// module at chosen versions, so real Go binaries carry real build information.
func fakeSetup(t *testing.T) {
	t.Helper()
	fakeOnce.Do(func() {
		// Under the suite's temp dir, which TestMain removes.
		fakeBase = filepath.Join(filepath.Dir(binPath), "fake-ky")
		fakeErr = os.MkdirAll(fakeBase, 0o755)
		if fakeErr != nil {
			return
		}
		fakeProxy = filepath.Join(fakeBase, "proxy")
		dir := filepath.Join(fakeProxy, "github.com/kybernata/ky/@v")
		fakeErr = os.MkdirAll(dir, 0o755)
		for _, v := range [][2]string{{"v0.5.0", "2026-12-01T00:00:00Z"}, {"v0.4.0", "2026-11-01T00:00:00Z"}, {"v0.0.1-0.20261208190353-b1daf6fc5fd2", "2026-12-08T19:03:53Z"}, {"v0.0.1-0.20261208190352-b1daf6fc5fd1", "2026-12-08T19:03:52Z"}} {
			if fakeErr != nil {
				return
			}
			info, _ := json.Marshal(map[string]string{"Version": v[0], "Time": v[1]})
			fakeErr = os.WriteFile(filepath.Join(dir, v[0]+".info"), info, 0o644)
			if fakeErr == nil {
				fakeErr = os.WriteFile(filepath.Join(dir, v[0]+".mod"), []byte("module github.com/kybernata/ky\n\ngo 1.21\n"), 0o644)
			}
			if fakeErr == nil {
				fakeErr = zipModule("github.com/kybernata/ky", v[0], filepath.Join(dir, v[0]+".zip"))
			}
		}
	})
	if fakeErr != nil {
		t.Fatal(fakeErr)
	}
}

// fakeBinary builds a real Go binary named name into dir. variant selects the
// Ky module version it links: a version string, "local" (replaced by a folder)
// or "devel" (the binary is built from the Ky module itself).
func fakeBinary(t *testing.T, dir, name, variant string) {
	t.Helper()
	fakeSetup(t)
	src := filepath.Join(fakeBase, "src-"+name+"-"+strings.NewReplacer("/", "_", "(", "", ")", "").Replace(variant))
	fakeMu.Lock()
	cached := fakeBuilt[src]
	fakeMu.Unlock()
	if cached == "" {
		if err := os.MkdirAll(src, 0o755); err != nil {
			t.Fatal(err)
		}
		gomod := "module example.com/fakeapp\n\ngo 1.21\n\nrequire github.com/kybernata/ky " + variant + "\n"
		files := map[string]string{"main.go": fakeMain}
		switch variant {
		case "local":
			local := filepath.Join(src, "localky")
			if err := os.MkdirAll(local, 0o755); err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(local, "go.mod"), "module github.com/kybernata/ky\n\ngo 1.21\n")
			write(t, filepath.Join(local, "ky.go"), "package ky\n\nconst Name = \"ky\"\n")
			gomod = "module example.com/fakeapp\n\ngo 1.21\n\nrequire github.com/kybernata/ky v0.0.0\n\nreplace github.com/kybernata/ky => ./localky\n"
		case "localv5":
			// Requires a real version but replaces it with a folder: the
			// replacement's (non-)version decides, not the required one.
			local := filepath.Join(src, "localky")
			if err := os.MkdirAll(local, 0o755); err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(local, "go.mod"), "module github.com/kybernata/ky\n\ngo 1.21\n")
			write(t, filepath.Join(local, "ky.go"), "package ky\n\nconst Name = \"ky\"\n")
			gomod = "module example.com/fakeapp\n\ngo 1.21\n\nrequire github.com/kybernata/ky v0.5.0\n\nreplace github.com/kybernata/ky => ./localky\n"
		case "devel":
			gomod = "module github.com/kybernata/ky\n\ngo 1.21\n"
			files = map[string]string{"main.go": strings.Replace(fakeMain, "\tky \"github.com/kybernata/ky\"\n", "", 1), "ky.go": ""}
			files["main.go"] = strings.Replace(files["main.go"], "\t_ = ky.Name\n", "", 1)
			delete(files, "ky.go")
		}
		write(t, filepath.Join(src, "go.mod"), gomod)
		for n, b := range files {
			write(t, filepath.Join(src, n), b)
		}
		cached = src
		fakeMu.Lock()
		fakeBuilt[src] = src
		fakeMu.Unlock()
	}
	out := filepath.Join(dir, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "build", "-buildvcs=false", "-o", out, ".")
	cmd.Dir = cached
	cmd.Env = append(os.Environ(), "GOPROXY=file://"+fakeProxy, "GOFLAGS=-mod=mod -modcacherw", "GOSUMDB=off", "GONOSUMDB=*", "GOTOOLCHAIN=local",
		"GOMODCACHE="+filepath.Join(fakeBase, "modcache"), "GOPATH="+filepath.Join(fakeBase, "gopath"), "GOWORK=off", "CGO_ENABLED=0")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("building fake %s (%s): %v\n%s", name, variant, err, b)
	}
}

const xyJSON = `{"schema":1,"application":"xy","config_dir":"%[1]s/config/xy","config_d":"%[1]s/config/xy/config.d","executable":{"path":"/x","frontend":"lean"},"ky_version":"v0.5.0","capabilities":["config.d","mcp.servers","skills.sources"]}`

func probeRun(t *testing.T, root, path string, extra []string, args ...string) result {
	t.Helper()
	return runBinary(t, binPath, root, append([]string{"PATH=" + path}, extra...), args...)
}

func TestDoctorDefaultNeverExecutes(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	fakeBinary(t, bin, "xyl", "v0.5.0")
	marker := filepath.Join(root, "marker")
	extra := []string{"FAKE_MARKER=" + marker, "FAKE_JSON=" + fmt.Sprintf(xyJSON, root)}
	r := probeRun(t, root, bin, extra, "doctor")
	if strings.Contains(r.stdout, "ky-namespace-discovered") {
		t.Fatalf("default doctor discovered from a binary: %+v", r)
	}
	if m, _ := filepath.Glob(marker + "*"); len(m) != 0 {
		t.Fatalf("default doctor executed a candidate: %v", m)
	}
	r = probeRun(t, root, bin, extra, "doctor", "--probe-binaries")
	if m, _ := filepath.Glob(marker + "*"); len(m) != 1 {
		t.Fatalf("probe should run the candidate once: %v", m)
	}
	b, _ := os.ReadFile(marker + ".xyl")
	if string(b) != "xyl paths --json" && !strings.HasSuffix(string(b), "xyl paths --json") {
		t.Fatalf("argv = %q", b)
	}
	expect(t, r, 0, "advisory.ky-namespace-discovered")
	expect(t, r, 0, "ky-tavily install ky@xy")
	expect(t, r, 0, "binary:"+filepath.Join(bin, "xyl"))
}

func TestProbeVersionGates(t *testing.T) {
	root := t.TempDir()
	marker := filepath.Join(root, "marker")
	for name, variant := range map[string]string{
		"atmin":   "v0.0.1-0.20261208190353-b1daf6fc5fd2",
		"older":   "v0.0.1-0.20261208190352-b1daf6fc5fd1",
		"develky": "devel",
		"local":   "local",
		"localv5": "localv5",
	} {
		fakeBinary(t, filepath.Join(root, "bin"), name, variant)
	}
	extra := []string{"FAKE_MARKER=" + marker, "FAKE_JSON=" + fmt.Sprintf(xyJSON, root)}
	r := probeRun(t, root, filepath.Join(root, "bin"), extra, "doctor", "--probe-binaries", "-v")
	m, _ := filepath.Glob(marker + ".*")
	if len(m) != 1 || !strings.HasSuffix(m[0], ".atmin") {
		t.Fatalf("only the at-minimum binary may run: %v\n%+v", m, r)
	}
	for _, name := range []string{"older", "develky", "local", "localv5"} {
		if !strings.Contains(r.stderr, filepath.Join(root, "bin", name)) {
			t.Errorf("no verbose diagnostic for %s:\n%s", name, r.stderr)
		}
	}
}

func TestProbeFailureModes(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	fakeBinary(t, bin, "xyl", "v0.5.0")
	good := fmt.Sprintf(xyJSON, root)
	for _, tc := range []struct{ mode, json, wantFinding string }{
		{"sleep", "", "timed out"},
		{"fail", "", "exit status 3"},
		{"big", "", "exceeded"},
		{"bad", "", "invalid JSON"},
		{"", `{"schema":2,"application":"xy"}`, "schema"},
	} {
		r := probeRun(t, root, bin, []string{"FAKE_MODE=" + tc.mode, "FAKE_JSON=" + tc.json}, "doctor", "--probe-binaries")
		expect(t, r, 0, "advisory.ky-binary-probe-failed")
		if !strings.Contains(r.stdout, tc.wantFinding) || strings.Contains(r.stdout, "ky-namespace-discovered") {
			t.Fatalf("%s: %+v", tc.mode, r)
		}
	}
	_ = good
}

func TestProbeIgnoresRelativeAndEmptyPathEntries(t *testing.T) {
	root := t.TempDir()
	cwd := filepath.Join(root, "work")
	fakeBinary(t, filepath.Join(cwd, "rel"), "xyl", "v0.5.0")
	marker := filepath.Join(root, "marker")
	cmd := exec.Command(binPath, "doctor", "--probe-binaries")
	cmd.Dir = cwd
	cmd.Env = append(envFor(root, "FAKE_MARKER="+marker, "FAKE_JSON="+fmt.Sprintf(xyJSON, root)), "PATH=:rel:.")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if m, _ := filepath.Glob(marker + "*"); len(m) != 0 {
		t.Fatalf("relative PATH entry was executed: %v", m)
	}
}

func TestDiscoveryFromRegistryAndRuntimeWithoutProbe(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "state/ky-applications/xy.json"), fmt.Sprintf(xyJSON, root))
	write(t, filepath.Join(root, "runtime/ky/1.json"), `{"initial_state":{"application":"zz"}}`)
	before := snapshot(t, root)
	r := run(t, root, "doctor", "--json")
	var p doctorPayload
	if err := json.Unmarshal([]byte(r.stdout), &p); err != nil || r.exit != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	if !strings.Contains(r.stdout, "ky@xy") || !strings.Contains(r.stdout, "ky@zz") || !p.hasCode("advisory.ky-namespace-discovered") {
		t.Fatalf("%+v", r)
	}
	sameSnapshot(t, before, snapshot(t, root))
	// Installed or listed namespaces are no longer suggested.
	expect(t, run(t, root, "install", "ky@xy"), 0, "installed")
	write(t, filepath.Join(root, "config/ky-tavily/config.yaml"), "ky:\n  namespaces: [zz]\n")
	r = run(t, root, "doctor", "--json")
	if strings.Contains(r.stdout, "ky-namespace-discovered") {
		t.Fatalf("%+v", r)
	}
}
