package discovery

import (
	"bytes"
	"context"
	"debug/buildinfo"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

const kyModule = "github.com/kybernata/ky"

// Runner runs `<path> paths --json` and returns its stdout.
type Runner func(path string) ([]byte, error)

// ProbeOptions makes the opt-in probe injectable. Zero values use the real
// PATH, build-info reader and process runner.
type ProbeOptions struct {
	Path          string // PATH value; "" means the environment's
	ReadBuildInfo func(path string) (kyVersion string, isKy bool, err error)
	Run           Runner
	Logf          func(format string, args ...any) // verbose diagnostics
}

// ProbeGrace is how long past the timeout one probe may take to finish
// reading output before it counts as a failure.
const ProbeGrace = time.Second

// ExecRunner is the real runner: no shell, stdin /dev/null, stdout capped,
// stderr discarded, a timeout, and its own process group killed on timeout
// or overflow. The environment is inherited so it reports the same XDG paths.
func ExecRunner(timeout time.Duration, maxOut int) Runner {
	return func(path string) ([]byte, error) {
		start := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		r, w, err := os.Pipe()
		if err != nil {
			return nil, err
		}
		defer func() { _ = r.Close() }()
		cmd := exec.CommandContext(ctx, path, "paths", "--json")
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
		// An *os.File stdout makes Wait return when the process exits, not when
		// every holder of the pipe does, so leftover children cannot delay it.
		cmd.Stdout = w
		out := &capWriter{max: maxOut, cancel: cancel}
		if err := cmd.Start(); err != nil {
			_ = w.Close()
			return nil, err
		}
		_ = w.Close()
		pgid := cmd.Process.Pid
		copied := make(chan struct{})
		go func() {
			_, _ = io.Copy(out, r)
			close(copied)
		}()
		waitErr := cmd.Wait()
		// Judged when the process ended, not after the output wait below.
		timedOut := errors.Is(ctx.Err(), context.DeadlineExceeded)
		// The group is killed after every run, so a grandchild left behind by
		// a normal exit never outlives doctor.
		_ = syscall.Kill(-pgid, syscall.SIGKILL)
		// Bound the whole run at timeout plus a grace period. A descendant that
		// escaped the group (setsid) can hold stdout open; closing the read end
		// unblocks the copy, and the run is a failure.
		held := false
		select {
		case <-copied:
		case <-time.After(time.Until(start.Add(timeout + ProbeGrace))):
			held = true
			_ = r.Close()
			<-copied
		}
		switch {
		case out.over:
			return nil, fmt.Errorf("output exceeded %d bytes", maxOut)
		case timedOut:
			return nil, fmt.Errorf("timed out after %s", timeout)
		case held:
			return nil, errors.New("output still open after exit (a descendant outside the process group holds it)")
		case waitErr != nil:
			return nil, waitErr
		}
		return out.buf.Bytes(), nil
	}
}

type capWriter struct {
	mu     sync.Mutex
	buf    bytes.Buffer
	max    int
	over   bool
	cancel context.CancelFunc
}

func (w *capWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.buf.Len()+len(p) > w.max {
		w.over = true
		w.cancel()
		return 0, errors.New("output cap exceeded")
	}
	return w.buf.Write(p)
}

// DefaultProbeOptions uses real process execution with the 2 s / 64 KiB limits.
func DefaultProbeOptions() ProbeOptions {
	return ProbeOptions{Run: ExecRunner(2*time.Second, maxFile)}
}

func realBuildInfo(path string) (string, bool, error) {
	bi, err := buildinfo.ReadFile(path)
	if err != nil {
		return "", false, err
	}
	if bi.Main.Path == kyModule {
		return bi.Main.Version, true, nil
	}
	for _, d := range bi.Deps {
		if d.Path == kyModule {
			if d.Replace != nil {
				return d.Replace.Version, true, nil
			}
			return d.Version, true, nil
		}
	}
	return "", false, nil
}

// Candidates lists executable regular files in absolute PATH entries,
// deduplicated by resolved path, keeping the first invoked path.
func Candidates(pathEnv string) []string {
	var out []string
	seen := map[string]bool{}
	for _, dir := range filepath.SplitList(pathEnv) {
		if dir == "" || !filepath.IsAbs(dir) {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			p := filepath.Join(dir, e.Name())
			info, err := os.Stat(p)
			if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
				continue
			}
			resolved, err := filepath.EvalSymlinks(p)
			if err != nil || seen[resolved] {
				continue
			}
			seen[resolved] = true
			out = append(out, p)
		}
	}
	return out
}

// Probe runs the opt-in binary probe: only binaries whose build information
// shows the Ky module at a version of at least MinPathsVersion are executed.
func Probe(o ProbeOptions) Result {
	var r Result
	if o.ReadBuildInfo == nil {
		o.ReadBuildInfo = realBuildInfo
	}
	if o.Run == nil {
		o.Run = DefaultProbeOptions().Run
	}
	logf := o.Logf
	if logf == nil {
		logf = func(string, ...any) {}
	}
	pathEnv := o.Path
	if pathEnv == "" {
		pathEnv = os.Getenv("PATH")
	}
	for _, p := range Candidates(pathEnv) {
		version, isKy, err := o.ReadBuildInfo(p)
		if err != nil || !isKy {
			continue
		}
		if !AtLeastMin(version) {
			logf("probe: not running %s: Ky version %q is not at least %s", p, version, MinPathsVersion)
			continue
		}
		out, err := o.Run(p)
		src := "binary:" + p
		if err != nil {
			r.Invalid = append(r.Invalid, Invalid{Path: p, Reason: "paths --json failed: " + err.Error(), Probe: true})
			continue
		}
		d, reason := parseDescription(out)
		if reason != "" {
			r.Invalid = append(r.Invalid, Invalid{Path: p, Reason: "paths --json: " + reason, Probe: true})
			continue
		}
		r.Observations = append(r.Observations, Observation{Source: src, Name: *d.Application, ConfigD: d.ConfigD, Caps: d.Capabilities, HasCaps: true})
	}
	return r
}

// Merge concatenates results.
func Merge(rs ...Result) Result {
	var m Result
	for _, r := range rs {
		m.Observations = append(m.Observations, r.Observations...)
		m.Invalid = append(m.Invalid, r.Invalid...)
	}
	return m
}

func hasPrefixSource(s string) bool { return strings.HasPrefix(s, "binary:") }
