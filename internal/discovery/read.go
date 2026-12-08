// Package discovery finds Ky-based application namespaces on this host so
// doctor can suggest `ky-tavily install ky@<namespace>`. It only reads: the
// Ky application registry and live runtime descriptors are plain file reads,
// and the opt-in binary probe runs other programs. It never installs.
package discovery

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// maxFile caps every file or probe output this package reads.
const maxFile = 64 << 10

// Observation is one source's claim about a namespace. Caps is nil when the
// source carries no capabilities (runtime descriptors).
type Observation struct {
	Source  string // registry, runtime or binary:<path>
	Name    string
	ConfigD string
	Caps    []string
	HasCaps bool
}

// Invalid is one bad registry entry, runtime descriptor or probe failure.
type Invalid struct {
	Path   string
	Reason string
	Probe  bool // true for a binary probe failure
}

// Result is everything one discovery pass observed.
type Result struct {
	Observations []Observation
	Invalid      []Invalid
}

// RegistryDir is $XDG_STATE_HOME/ky-applications, else ~/.local/state/ky-applications.
func RegistryDir() (string, bool) {
	if s := os.Getenv("XDG_STATE_HOME"); s != "" {
		return filepath.Join(s, "ky-applications"), true
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", false
	}
	return filepath.Join(home, ".local", "state", "ky-applications"), true
}

// RuntimeDir is $XDG_RUNTIME_DIR/ky, else os.TempDir()/ky-<uid>, as Ky does.
func RuntimeDir() string {
	if r := os.Getenv("XDG_RUNTIME_DIR"); r != "" {
		return filepath.Join(r, "ky")
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("ky-%d", os.Getuid()))
}

// readJSONFiles reads every regular *.json file in dir. Entries that are
// symlinks or not regular files are refused, never followed (the open uses
// O_NOFOLLOW|O_NONBLOCK and the opened file is checked again, so a FIFO cannot
// block). The directory itself is read through a symlink if it is one. A
// missing dir is empty.
func readJSONFiles(dir string, handle func(path, stem string, data []byte)) []Invalid {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return []Invalid{{Path: dir, Reason: "directory unreadable: " + err.Error()}}
	}
	var bad []Invalid
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		p := filepath.Join(dir, name)
		data, reason := readRegular(p)
		if reason != "" {
			bad = append(bad, Invalid{Path: p, Reason: reason})
			continue
		}
		handle(p, strings.TrimSuffix(name, ".json"), data)
	}
	return bad
}

func readRegular(p string) ([]byte, string) {
	f, err := os.OpenFile(p, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		if errors.Is(err, syscall.ELOOP) {
			return nil, "a symlink (symlinked entries are refused)"
		}
		return nil, "unreadable: " + err.Error()
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	switch {
	case err != nil:
		return nil, "unreadable: " + err.Error()
	case !info.Mode().IsRegular():
		return nil, "not a regular file"
	case info.Size() > maxFile:
		return nil, fmt.Sprintf("larger than %d bytes", maxFile)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err != nil || len(data) > maxFile {
		return nil, "unreadable or larger than the size cap"
	}
	return data, ""
}

// fallbackDirProblem applies Ky's rule to the os.TempDir()/ky-<uid> fallback:
// a real directory owned by uid with mode 0700.
func fallbackDirProblem(info fs.FileInfo, uid int) string {
	st, ok := info.Sys().(*syscall.Stat_t)
	switch {
	case info.Mode()&fs.ModeSymlink != 0 || !info.IsDir():
		return "not a real directory"
	case !ok || int(st.Uid) != uid:
		return "not owned by the current user"
	case info.Mode().Perm() != 0o700:
		return fmt.Sprintf("mode %04o, want 0700", info.Mode().Perm())
	}
	return ""
}

type described struct {
	Schema       *int     `json:"schema"`
	Application  *string  `json:"application"`
	ConfigD      string   `json:"config_d"`
	Capabilities []string `json:"capabilities"`
}

// parseDescription decodes a registry entry or `paths --json` document.
func parseDescription(data []byte) (described, string) {
	var d described
	if err := json.Unmarshal(data, &d); err != nil {
		return d, "invalid JSON: " + err.Error()
	}
	if d.Schema == nil || *d.Schema != 1 {
		return d, "unsupported or missing schema (only 1 is accepted)"
	}
	if d.Application == nil || *d.Application == "" {
		return d, "missing application"
	}
	return d, ""
}

// ReadRegistry reads the Ky application registry.
func ReadRegistry() Result {
	var r Result
	dir, ok := RegistryDir()
	if !ok {
		return r
	}
	bad := readJSONFiles(dir, func(path, stem string, data []byte) {
		d, reason := parseDescription(data)
		if reason == "" && *d.Application != stem {
			reason = fmt.Sprintf("application %q does not match file name %q", *d.Application, stem)
		}
		if reason != "" {
			r.Invalid = append(r.Invalid, Invalid{Path: path, Reason: reason})
			return
		}
		r.Observations = append(r.Observations, Observation{Source: "registry", Name: *d.Application, ConfigD: d.ConfigD, Caps: d.Capabilities, HasCaps: true})
	})
	r.Invalid = append(r.Invalid, bad...)
	return r
}

// ReadRuntime reads live native descriptors. initial_state.application is
// absent for plain ky, which this pass skips later like any ky observation.
func ReadRuntime() Result {
	var r Result
	dir := RuntimeDir()
	if os.Getenv("XDG_RUNTIME_DIR") == "" {
		info, err := os.Lstat(dir)
		if err != nil {
			return r
		}
		if reason := fallbackDirProblem(info, os.Getuid()); reason != "" {
			r.Invalid = append(r.Invalid, Invalid{Path: dir, Reason: "runtime fallback directory ignored: " + reason})
			return r
		}
	}
	bad := readJSONFiles(dir, func(path, _ string, data []byte) {
		var d struct {
			State struct {
				Application *string `json:"application"`
			} `json:"initial_state"`
		}
		if err := json.Unmarshal(data, &d); err != nil {
			r.Invalid = append(r.Invalid, Invalid{Path: path, Reason: "invalid JSON: " + err.Error()})
			return
		}
		name := "ky"
		if d.State.Application != nil {
			name = *d.State.Application
		}
		if name == "" {
			r.Invalid = append(r.Invalid, Invalid{Path: path, Reason: "empty application"})
			return
		}
		r.Observations = append(r.Observations, Observation{Source: "runtime", Name: name})
	})
	r.Invalid = append(r.Invalid, bad...)
	return r
}
