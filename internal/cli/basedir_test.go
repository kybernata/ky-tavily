package cli_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// baseLayout is one way the base directories can sit behind a symlink. env
// overrides envFor; rawConfig and rawState are the environment's spellings
// of two bases; home, config, data and state are the resolved real paths
// that every receipt, fragment and message must name. link is the symlink
// whose path must never appear in output.
type baseLayout struct {
	env                       []string
	link                      string
	rawConfig, rawState       string
	home, config, data, state string
}

func symlink(t *testing.T, target, at string) {
	t.Helper()
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, at); err != nil {
		t.Fatal(err)
	}
}

var baseLayoutNames = []string{"above-home", "above-xdg", "home", "config", "data", "state"}

// newBaseLayout builds one layout under root: a symlink above HOME
// (ostree's /home -> /var/home, with and without XDG variables), HOME
// itself, or one XDG base.
func newBaseLayout(t *testing.T, root, name string) baseLayout {
	t.Helper()
	realDir, link := root+"/real", root+"/link"
	unset := []string{"XDG_CONFIG_HOME=", "XDG_DATA_HOME=", "XDG_STATE_HOME="}
	plain := baseLayout{rawConfig: root + "/config", rawState: root + "/state", home: root + "/home", config: root + "/config", data: root + "/data", state: root + "/state"}
	var l baseLayout
	switch name {
	case "above-home":
		l = baseLayout{
			env: append([]string{"HOME=" + link + "/home"}, unset...), link: link,
			rawConfig: link + "/home/.config", rawState: link + "/home/.local/state",
			home: realDir + "/home", config: realDir + "/home/.config", data: realDir + "/home/.local/share", state: realDir + "/home/.local/state",
		}
		symlink(t, realDir, link)
	case "above-xdg":
		l = baseLayout{
			env: []string{"HOME=" + link + "/home", "XDG_CONFIG_HOME=" + link + "/config", "XDG_DATA_HOME=" + link + "/data", "XDG_STATE_HOME=" + link + "/state"}, link: link,
			rawConfig: link + "/config", rawState: link + "/state",
			home: realDir + "/home", config: realDir + "/config", data: realDir + "/data", state: realDir + "/state",
		}
		symlink(t, realDir, link)
	case "home":
		l = baseLayout{
			env: append([]string{"HOME=" + root + "/homelink"}, unset...), link: root + "/homelink",
			rawConfig: root + "/homelink/.config", rawState: root + "/homelink/.local/state",
			home: root + "/home", config: root + "/home/.config", data: root + "/home/.local/share", state: root + "/home/.local/state",
		}
		symlink(t, l.home, l.link)
	case "config":
		l = plain
		l.env, l.link, l.rawConfig = []string{"XDG_CONFIG_HOME=" + root + "/cfglink"}, root+"/cfglink", root+"/cfglink"
		symlink(t, l.config, l.link)
	case "data":
		l = plain
		l.env, l.link = []string{"XDG_DATA_HOME=" + root + "/datalink"}, root+"/datalink"
		symlink(t, l.data, l.link)
	case "state":
		l = plain
		l.env, l.link, l.rawState = []string{"XDG_STATE_HOME=" + root + "/statelink"}, root+"/statelink", root+"/statelink"
		symlink(t, l.state, l.link)
	default:
		t.Fatalf("unknown layout %s", name)
	}
	return l
}

func doctorJSONWith(t *testing.T, run func([]string, ...string) result) (doctorPayload, result) {
	t.Helper()
	r := run(nil, "doctor", "--json")
	var p doctorPayload
	if err := json.Unmarshal([]byte(r.stdout), &p); err != nil {
		t.Fatalf("doctor: %+v %v", r, err)
	}
	return p, r
}

// A symlink at or above a base directory is resolved once and trusted:
// bare and named install, force, recovery, uninstall and doctor all work,
// every receipt, fragment and message names the resolved path, and
// uninstall leaves nothing of ours but the empty bookkeeping that a
// real-path layout also keeps.
func TestSymlinkedBaseDirectories(t *testing.T) {
	bin := recoveryBinary(t)
	for _, name := range baseLayoutNames {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			l := newBaseLayout(t, root, name)
			run := func(extra []string, args ...string) result {
				t.Helper()
				r := runBinary(t, bin, root, append(append([]string{}, l.env...), extra...), args...)
				if strings.Contains(r.stdout+r.stderr, l.link) {
					t.Fatalf("%v names the unresolved symlink %s: %+v", args, l.link, r)
				}
				return r
			}
			for _, dir := range []string{l.config + "/ky", l.config + "/xy", l.home + "/.pi"} {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			write(t, l.rawConfig+"/ky-tavily/config.yaml", "ky:\n  namespaces: [xy]\n")
			// Ky may report config_d through the symlink or resolved; both
			// name the folder ky-tavily writes, so neither is a mismatch.
			entry := `{"schema":1,"application":%q,"config_d":%q,"capabilities":["config.d","mcp.servers","skills.sources"]}`
			write(t, l.rawState+"/ky-applications/xy.json", fmt.Sprintf(entry, "xy", l.rawConfig+"/xy/config.d"))
			write(t, l.rawState+"/ky-applications/qq.json", fmt.Sprintf(entry, "qq", l.config+"/qq/config.d"))
			before := snapshot(t, root)

			r := run(nil, "install")
			targets := map[string]string{"ky": "ky", "ky@xy": "xy", "pi": ""}
			for target, ns := range targets {
				expect(t, r, 0, "installed "+target+" skill at "+l.state+"/ky-tavily/install/"+target+"\n")
				var rec struct{ Components []struct{ Root string } }
				if err := json.Unmarshal([]byte(read(t, filepath.Join(l.state, "ky-tavily/install", target, ".ky-tavily-manifest-stamp.json"))), &rec); err != nil {
					t.Fatal(err)
				}
				var roots []string
				for _, c := range rec.Components {
					roots = append(roots, c.Root)
				}
				want := []string{l.home + "/.pi/agent/skills/researching-with-tavily"}
				if ns != "" {
					want = []string{l.config + "/" + ns + "/config.d", l.data + "/ky-tavily/" + target + "/skills"}
				}
				if strings.Join(roots, " ") != strings.Join(want, " ") {
					t.Fatalf("%s receipt roots %v, want %v", target, roots, want)
				}
				if ns == "" {
					read(t, want[0]+"/SKILL.md")
					continue
				}
				// The fragment points Ky at the resolved skill tree, which exists.
				fragment := read(t, want[0]+"/ky-tavily.yaml")
				if !strings.Contains(fragment, "path: "+want[1]+"\n") {
					t.Fatalf("%s fragment does not name %s:\n%s", target, want[1], fragment)
				}
				read(t, want[1]+"/researching-with-tavily/SKILL.md")
			}
			p, r := doctorJSONWith(t, run)
			if r.exit != 0 || p.target("ky") != "current" || p.target("pi") != "current" || p.target("ky@xy") != "current" || p.hasCode("advisory.ky-namespace-config-dir-mismatch") {
				t.Fatalf("doctor: %+v", r)
			}
			for target := range targets {
				expect(t, run(nil, "install", target), 0, "already current")
			}
			expect(t, run(nil, "install", "ky", "--force"), 0, "already current")
			// Interrupted operations recover through the resolved roots.
			expect(t, run([]string{"BDS296_TEST_FAILURE=members"}, "uninstall", "pi"), 3, "incomplete")
			expect(t, run(nil, "uninstall", "pi", "--recover"), 0, "uninstalled")
			expect(t, run([]string{"BDS296_TEST_FAILURE=write"}, "install", "ky@xy", "--access-mode", "keyless"), 3, "incomplete")
			expect(t, run(nil, "install", "ky@xy", "--recover", "--access-mode", "keyless"), 0, "installed")
			expect(t, run(nil, "install", "pi"), 0, "installed")
			for target := range targets {
				expect(t, run(nil, "uninstall", target), 0, "uninstalled "+target+" skill from "+l.state+"/ky-tavily/install/"+target+"\n")
			}
			p, r = doctorJSONWith(t, run)
			if r.exit != 0 || p.target("ky") != "missing" || p.target("pi") != "missing" || p.target("ky@xy") != "missing" {
				t.Fatalf("doctor after uninstall: %+v", r)
			}
			// Nothing of ours is left but directories and the empty locks
			// under the resolved install state root; nothing else changed.
			after := snapshot(t, root)
			for k, v := range before {
				if w, ok := after[k]; !ok || w != v {
					t.Fatalf("changed or removed: %s", k)
				}
			}
			locks, _ := filepath.Rel(root, l.state+"/ky-tavily/install")
			for k, v := range after {
				if _, ok := before[k]; ok || strings.HasSuffix(k, "/") {
					continue
				}
				if filepath.Dir(filepath.Dir(k)) != locks || filepath.Base(k) != "lock" || v != "" {
					t.Fatalf("left behind: %s", k)
				}
			}
		})
	}
}

const (
	ancestorRemedy    = "symlinks below HOME and the XDG base directories are not followed: replace the symlink with a real directory"
	destinationRemedy = "ky-tavily does not write through symlinks: replace the symlink with a regular file or directory, or remove it"
)

func baseRemedy(variable string) string {
	return variable + " could not be resolved through it: replace the symlink with a real directory, or set " + variable + " to the real path"
}

// expectRefusal runs args (and their --json form) and requires exit 3 with
// the exact human message and the path-scope code.
func expectRefusal(t *testing.T, run func([]string, ...string) result, want string, args ...string) {
	t.Helper()
	expect(t, run(nil, args...), 3, "ky-tavily: "+args[0]+": "+want+"\n")
	expect(t, run(nil, append(args, "--json")...), 3, `"code":"refusal.path-scope-conflict"`)
}

func doctorFinds(t *testing.T, run func([]string, ...string) result, want string) {
	t.Helper()
	p, r := doctorJSONWith(t, run)
	for _, f := range p.Findings {
		if strings.Contains(f.Message, want) {
			if r.exit != 1 {
				t.Fatalf("doctor exit: %+v", r)
			}
			return
		}
	}
	t.Fatalf("doctor has no finding %q: %+v", want, r)
}

// Below a resolved base the rule stays strict: a symlinked host folder or
// ky-tavily folder is refused with the same code and exit as before, at its
// resolved path, and the message names the link target and says to replace
// it with a real directory. A dangling base is refused the same way, and
// only there the message also names the variable to set.
func TestSymlinkBelowBaseDirectory(t *testing.T) {
	for _, c := range []struct{ name, target, rel, variable string }{
		{"pi", "pi", "home/.pi", ""},
		{"pi-agent", "pi", "home/.pi/agent", ""},
		{"ky-config", "ky", "config/ky", ""},
		{"xy-config.d", "ky@xy", "config/xy/config.d", ""},
		{"ky-data", "ky", "data/ky-tavily", ""},
		{"ky-state", "ky", "state/ky-tavily", ""},
		{"dangling-home", "pi", "", "HOME"},
		{"dangling-state", "ky", "", "XDG_STATE_HOME"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			// Every base sits behind a trusted symlink above it.
			l := newBaseLayout(t, root, "above-xdg")
			env := l.env
			write(t, l.config+"/ky-tavily/config.yaml", "ky:\n  namespaces: [xy]\n")
			at, target, remedy := filepath.Join(root, "real", c.rel), filepath.Join(root, "elsewhere"), ancestorRemedy
			if c.variable != "" {
				at, target, remedy = filepath.Join(root, "baselink"), filepath.Join(root, "nowhere"), baseRemedy(c.variable)
				env = append(append([]string{}, env...), c.variable+"="+at)
				if err := os.Symlink(target, at); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
					t.Fatal(err)
				}
				symlink(t, target, at)
			}
			run := func(extra []string, args ...string) result {
				return runBinary(t, binPath, root, append(append([]string{}, env...), extra...), args...)
			}
			want := fmt.Sprintf("path-scope conflict at %q: symlink to %q; %s", at, target, remedy)
			before := snapshot(t, root)
			for _, args := range [][]string{{"install", c.target}, {"install", c.target, "--force"}, {"install", c.target, "--recover"}, {"uninstall", c.target}} {
				expectRefusal(t, run, want, args...)
			}
			doctorFinds(t, run, want)
			sameSnapshot(t, before, snapshot(t, root))
		})
	}
}

// A symlink at a destination file (the Ky fragment, a Pi skill file) is
// refused as a destination: ky-tavily does not write through it, and the
// remedy is a regular file or directory, or removing the symlink. Nothing
// is written and the link target is untouched.
func TestSymlinkedDestinationFile(t *testing.T) {
	for _, c := range []struct{ target, rel string }{
		{"ky", "config/ky/config.d/ky-tavily.yaml"},
		{"pi", "home/.pi/agent/skills/researching-with-tavily/SKILL.md"},
	} {
		t.Run(c.target, func(t *testing.T) {
			root := t.TempDir()
			at, target := filepath.Join(root, c.rel), filepath.Join(root, "elsewhere.txt")
			run := func(extra []string, args ...string) result { return runBinary(t, binPath, root, extra, args...) }
			args := [][]string{{"install", c.target}, {"install", c.target, "--force"}}
			if c.target == "pi" {
				// An installed tree: uninstall reads the symlinked member too.
				expect(t, run(nil, "install", c.target), 0, "installed")
				if err := os.Remove(at); err != nil {
					t.Fatal(err)
				}
				args = append(args, []string{"uninstall", c.target})
			}
			write(t, target, "not ours")
			if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, at); err != nil {
				t.Fatal(err)
			}
			want := fmt.Sprintf("path-scope conflict at %q: symlink to %q; %s", at, target, destinationRemedy)
			before := snapshot(t, root)
			for _, a := range args {
				expectRefusal(t, run, want, a...)
			}
			doctorFinds(t, run, want)
			sameSnapshot(t, before, snapshot(t, root))
		})
	}
}

// A base below a symlink whose resolved ancestor is a regular file resolves
// up to that file, so the non-directory refusal names the resolved path.
func TestBaseBelowFileRefusedAtResolvedPath(t *testing.T) {
	root := t.TempDir()
	symlink(t, filepath.Join(root, "real"), filepath.Join(root, "link"))
	write(t, filepath.Join(root, "real/file"), "x")
	env := []string{"HOME=" + filepath.Join(root, "link/file/home")}
	run := func(extra []string, args ...string) result {
		return runBinary(t, binPath, root, append(append([]string{}, env...), extra...), args...)
	}
	want := fmt.Sprintf("path-scope conflict at %q: symlink or non-directory ancestor", filepath.Join(root, "real/file"))
	before := snapshot(t, root)
	expectRefusal(t, run, want, "install", "pi")
	expectRefusal(t, run, want, "uninstall", "pi")
	sameSnapshot(t, before, snapshot(t, root))
}

// A base symlink that later points elsewhere leaves receipts that record the
// old resolved roots. When the config or data base moves, every verb refuses
// the receipt as incompatible. When only the state base moves, the old
// receipts are not found and the existing destination files are unowned
// conflicts, which install (without --force) and uninstall refuse. No
// destination is written, at the new place or the old; the state case only
// leaves the empty lock that every locked refusal leaves.
func TestRetargetedBaseSymlinkRefuses(t *testing.T) {
	for _, c := range []struct{ name, variable string }{{"config", "XDG_CONFIG_HOME"}, {"data", "XDG_DATA_HOME"}, {"state", "XDG_STATE_HOME"}} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			link := filepath.Join(root, c.name+"link")
			symlink(t, filepath.Join(root, c.name), link)
			env := []string{c.variable + "=" + link}
			run := func(args ...string) result { return runBinary(t, binPath, root, env, args...) }
			expect(t, run("install", "ky"), 0, "installed")
			if err := os.Remove(link); err != nil {
				t.Fatal(err)
			}
			symlink(t, filepath.Join(root, c.name+"2"), link)
			if c.name == "config" {
				if err := os.MkdirAll(filepath.Join(root, "config2/ky"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			before := snapshot(t, root)
			if c.name == "state" {
				expect(t, run("install", "ky"), 3, "disk versus receipt: added")
				expect(t, run("uninstall", "ky"), 3, "disk versus receipt: added")
				expect(t, run("doctor"), 0, "ky: unowned_conflict")
				// Like any unowned-conflict refusal, the locked inspection
				// leaves only its empty lock under the new state root.
				after := snapshot(t, root)
				for _, k := range []string{"state2/ky-tavily/", "state2/ky-tavily/install/", "state2/ky-tavily/install/ky/", "state2/ky-tavily/install/ky/lock"} {
					if v, ok := after[k]; !ok || v != "" {
						t.Fatalf("no empty lock bookkeeping at %s", k)
					}
					before[k] = ""
				}
			} else {
				for _, args := range [][]string{{"install", "ky"}, {"install", "ky", "--force"}, {"install", "ky", "--recover"}, {"uninstall", "ky"}, {"uninstall", "ky", "--recover"}} {
					expect(t, run(args...), 3, "receipt component binding differs from compiled plan")
				}
				r := run("doctor")
				expect(t, r, 1, "ky: incompatible")
				expect(t, r, 1, "refusal.incompatible-harness-target")
			}
			sameSnapshot(t, before, snapshot(t, root))
		})
	}
}

// A base directory that is a symlink loop, or that sits below a directory
// without search permission, is refused like a dangling base: exit 3 and the
// path-scope code, never exit 4. The refusal names the loop or the directory
// and the system error; for the loop, which stopped resolution, it also names
// the variable to set. Doctor reports it as a failing
// finding and still reports every target it can inspect; a broken state base
// leaves no target to inspect, as an unusable install state root. Nothing is
// written by any refusal. Bare install skips what it cannot detect and
// refuses only a detected target.
func TestUnreachableBaseDirectory(t *testing.T) {
	for _, kind := range []string{"loop", "permission"} {
		for _, c := range []struct {
			name, variable string
			unsetXDG       bool
			refused        []string // named targets that are refused
			bare           string   // bare install's line for the refused or skipped targets
			bareExit       int
		}{
			{"home", "HOME", false, []string{"pi"}, "skipped pi — not detected", 0},
			{"home-defaults", "HOME", true, []string{"ky", "ky@xy", "pi"}, "no harness detected on this host", 0},
			{"config", "XDG_CONFIG_HOME", false, []string{"ky", "ky@xy"}, "skipped ky — not detected", 0},
			{"data", "XDG_DATA_HOME", false, []string{"ky", "ky@xy"}, "refused ky — ", 1},
			{"state", "XDG_STATE_HOME", false, []string{"ky", "ky@xy", "pi"}, "refused pi — ", 1},
		} {
			t.Run(kind+"-"+c.name, func(t *testing.T) {
				if kind == "permission" && os.Geteuid() == 0 {
					t.Skip("root ignores directory permissions")
				}
				root := t.TempDir()
				// Both harnesses are detected where their bases are readable.
				for _, dir := range []string{"config/ky", "home/.pi"} {
					if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
						t.Fatal(err)
					}
				}
				at := filepath.Join(root, "bad")
				base := at
				var want string
				snap := func() map[string]string { return snapshot(t, root) }
				if kind == "loop" {
					if err := os.Symlink(at, at); err != nil {
						t.Fatal(err)
					}
					want = fmt.Sprintf("path-scope conflict at %q: symlink to %q is a loop (too many levels of symbolic links); %s could not be resolved through it: break the symlink loop, or set %s to a real path", at, at, c.variable, c.variable)
				} else {
					base = filepath.Join(at, "base")
					if err := os.MkdirAll(base, 0o755); err != nil {
						t.Fatal(err)
					}
					chmod := func(mode os.FileMode) {
						if err := os.Chmod(at, mode); err != nil {
							t.Fatal(err)
						}
					}
					chmod(0o000)
					t.Cleanup(func() { chmod(0o755) })
					snap = func() map[string]string {
						chmod(0o755)
						defer chmod(0o000)
						return snapshot(t, root)
					}
					// A plain directory is the culprit: only a symlink that
					// stopped resolution gets the variable remedy.
					want = fmt.Sprintf("path-scope conflict at %q: directory without search permission (permission denied); give the directory search permission", at)
				}
				env := []string{c.variable + "=" + base}
				if c.unsetXDG {
					env = append(env, "XDG_CONFIG_HOME=", "XDG_DATA_HOME=", "XDG_STATE_HOME=")
				}
				run := func(extra []string, args ...string) result {
					return runBinary(t, binPath, root, append(append([]string{}, env...), extra...), args...)
				}
				before := snap()
				for _, target := range c.refused {
					for _, args := range [][]string{{"install", target}, {"install", target, "--force"}, {"uninstall", target}} {
						expectRefusal(t, run, want, args...)
					}
				}
				p, r := doctorJSONWith(t, run)
				code := "refusal.path-scope-conflict"
				if slices.Contains(c.refused, "pi") && slices.Contains(c.refused, "ky") {
					// The install state root is below the broken base.
					code = "validation.install-state-root-unusable"
					if len(p.Targets) != 0 {
						t.Fatalf("doctor inspected targets below an unusable state root: %+v", r)
					}
				} else {
					for _, target := range []string{"ky", "pi"} {
						state := "missing"
						if slices.Contains(c.refused, target) {
							state = "incompatible"
						}
						if p.target(target) != state {
							t.Fatalf("doctor %s: want %s: %+v", target, state, r)
						}
					}
				}
				found := false
				for _, f := range p.Findings {
					found = found || (f.Code == code && strings.Contains(f.Message, want))
				}
				if r.exit != 1 || !found || !strings.Contains(r.stderr, `"code":"doctor.findings-present"`) {
					t.Fatalf("doctor: want exit 1 and %s %q: %+v", code, want, r)
				}
				sameSnapshot(t, before, snap())
				r = run(nil, "install")
				expect(t, r, c.bareExit, c.bare)
				if c.bareExit != 0 {
					expect(t, r, c.bareExit, want)
				}
			})
		}
	}
}

// Any other system error on the way to a destination is an I/O failure, not
// a refusal: a base whose name is too long still stops with exit 4.
func TestBaseDirectoryOtherErrorIsInternal(t *testing.T) {
	root := t.TempDir()
	env := []string{"XDG_STATE_HOME=" + filepath.Join(root, strings.Repeat("x", 300))}
	r := runBinary(t, binPath, root, env, "install", "pi", "--json")
	expect(t, r, 4, `"code":"internal.command-failed"`)
	expect(t, r, 4, "file name too long")
}

// A receipt directory without search permission, or a symlinked receipt or
// pending record, is a failing doctor finding for that target, which doctor
// reports incompatible beside the other targets (exit 1). Install and
// uninstall of that target still refuse with exit 3, and nothing is written.
func TestUnreadableReceiptIsDoctorFinding(t *testing.T) {
	for _, c := range []struct{ name, file string }{
		{"permission-fresh", ""},
		{"permission-installed", ""},
		{"symlinked-receipt", ".ky-tavily-manifest-stamp.json"},
		{"symlinked-pending", "pending.json"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.file == "" && os.Geteuid() == 0 {
				t.Skip("root ignores directory permissions")
			}
			root := t.TempDir()
			dir := filepath.Join(root, "state/ky-tavily/install/pi")
			run := func(extra []string, args ...string) result { return runBinary(t, binPath, root, extra, args...) }
			ky := "missing"
			if c.name != "permission-fresh" {
				expect(t, run(nil, "install", "ky"), 0, "installed")
				expect(t, run(nil, "install", "pi"), 0, "installed")
				ky = "current"
			}
			snap := func() map[string]string { return snapshot(t, root) }
			var want string
			if c.file == "" {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				chmod := func(mode os.FileMode) {
					if err := os.Chmod(dir, mode); err != nil {
						t.Fatal(err)
					}
				}
				chmod(0o000)
				t.Cleanup(func() { chmod(0o755) })
				snap = func() map[string]string {
					chmod(0o755)
					defer chmod(0o000)
					return snapshot(t, root)
				}
				want = fmt.Sprintf("path-scope conflict at %q: directory without search permission (permission denied); give the directory search permission", dir)
			} else {
				at, target := filepath.Join(dir, c.file), filepath.Join(root, "elsewhere.json")
				write(t, target, "{}")
				if err := os.Remove(at); err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
				if err := os.Symlink(target, at); err != nil {
					t.Fatal(err)
				}
				want = fmt.Sprintf("path-scope conflict at %q: symlink to %q; %s", at, target, destinationRemedy)
			}
			before := snap()
			expectRefusal(t, run, want, "install", "pi")
			expectRefusal(t, run, want, "uninstall", "pi")
			p, r := doctorJSONWith(t, run)
			found := false
			for _, f := range p.Findings {
				found = found || (f.Code == "refusal.path-scope-conflict" && f.Message == want)
			}
			if r.exit != 1 || !found || p.target("pi") != "incompatible" || p.target("ky") != ky || !strings.Contains(r.stderr, `"code":"doctor.findings-present"`) {
				t.Fatalf("doctor: want exit 1, pi incompatible, ky %s and %q: %+v", ky, want, r)
			}
			expect(t, run(nil, "doctor"), 1, "pi: incompatible at "+dir)
			sameSnapshot(t, before, snap())
		})
	}
}

// A folder that ky-tavily must list but cannot read is refused, never exit 4:
// a Ky skills tree root, the Pi skill folder, or a folder inside either tree,
// at mode 000, 0300 or 0600. A folder at 000 or 0300 cannot be read, and the
// refusal names it and tells you to give it read and search permission. A
// folder at 0600 can be listed but not searched, and the refusal names it as
// a directory without search permission. Install (also --force) and uninstall
// refuse with exit 3; doctor reports the target incompatible with a failing
// finding and still reports the other targets; bare install refuses that
// target and installs the others. Nothing is written.
func TestUnreadableTreeFolder(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	trees := map[string]string{
		"ky":    "data/ky-tavily/ky/skills",
		"ky@xy": "data/ky-tavily/ky@xy/skills",
		"pi":    "home/.pi/agent/skills/researching-with-tavily",
	}
	targets := []string{"ky", "ky@xy", "pi"}
	for _, target := range targets {
		for _, folder := range []string{"root", "inner"} {
			for _, mode := range []os.FileMode{0o000, 0o300, 0o600} {
				t.Run(fmt.Sprintf("%s-%s-%04o", target, folder, mode), func(t *testing.T) {
					root := t.TempDir()
					for _, dir := range []string{"config/ky", "config/xy", "home/.pi"} {
						if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
							t.Fatal(err)
						}
					}
					write(t, filepath.Join(root, "config/ky-tavily/config.yaml"), "ky:\n  namespaces: [xy]\n")
					run := func(extra []string, args ...string) result { return runBinary(t, binPath, root, extra, args...) }
					expect(t, run(nil, "install"), 0, "installed "+target)
					at := filepath.Join(root, trees[target])
					if folder == "inner" {
						// Ky's tree holds a folder of its own; Pi's holds only
						// SKILL.md, so the folder is extra content.
						if target == "pi" {
							at = filepath.Join(at, "extra")
							write(t, filepath.Join(at, "file"), "x")
						} else {
							at = filepath.Join(at, "researching-with-tavily")
						}
					}
					chmod := func(m os.FileMode) {
						if err := os.Chmod(at, m); err != nil {
							t.Fatal(err)
						}
					}
					chmod(mode)
					t.Cleanup(func() { chmod(0o755) })
					snap := func() map[string]string {
						chmod(0o755)
						defer chmod(mode)
						return snapshot(t, root)
					}
					want := fmt.Sprintf("path-scope conflict at %q: directory that cannot be read (permission denied); give the directory read and search permission", at)
					if mode == 0o600 {
						want = fmt.Sprintf("path-scope conflict at %q: directory without search permission (permission denied); give the directory search permission", at)
					}
					before := snap()
					for _, args := range [][]string{{"install", target}, {"install", target, "--force"}, {"uninstall", target}} {
						expectRefusal(t, run, want, args...)
					}
					p, r := doctorJSONWith(t, run)
					found := false
					for _, f := range p.Findings {
						found = found || (f.Code == "refusal.path-scope-conflict" && f.Message == want)
					}
					if r.exit != 1 || !found || !strings.Contains(r.stderr, `"code":"doctor.findings-present"`) {
						t.Fatalf("doctor: want exit 1 and %q: %+v", want, r)
					}
					for _, other := range targets {
						state := "current"
						if other == target {
							state = "incompatible"
						}
						if p.target(other) != state {
							t.Fatalf("doctor %s: want %s: %+v", other, state, r)
						}
					}
					sameSnapshot(t, before, snap())
					r = run(nil, "install")
					expect(t, r, 1, "refused "+target+" — "+want+"\n")
					for _, other := range targets {
						if other != target {
							expect(t, r, 1, "current "+other+" skill")
						}
					}
					sameSnapshot(t, before, snap())
				})
			}
		}
	}
}

// An install state root that doctor must list but cannot read (mode 000 or
// 0300) is validation.install-state-root-unusable, never exit 4: doctor
// inspects no target and still runs its other checks. Install and uninstall
// need only search permission there: at 000 they refuse with exit 3, at 0300
// they work. Doctor writes nothing.
func TestUnreadableInstallStateRoot(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	for _, mode := range []os.FileMode{0o000, 0o300} {
		t.Run(fmt.Sprintf("%04o", mode), func(t *testing.T) {
			root := t.TempDir()
			expect(t, run(t, root, "install", "pi"), 0, "installed")
			installRoot := filepath.Join(root, "state/ky-tavily/install")
			chmod := func(m os.FileMode) {
				if err := os.Chmod(installRoot, m); err != nil {
					t.Fatal(err)
				}
			}
			chmod(mode)
			t.Cleanup(func() { chmod(0o755) })
			snap := func() map[string]string {
				chmod(0o755)
				defer chmod(mode)
				return snapshot(t, root)
			}
			// Other checks still run: a config problem and a discovery advisory.
			write(t, filepath.Join(root, "config/ky-tavily/config.yaml"), "ky:\n  namespaces: [xy, BAD]\n")
			write(t, filepath.Join(root, "runtime/ky/1.json"), `{"initial_state":{"application":"zz"}}`)
			before := snap()
			p, r := doctorJSON(t, root)
			want := fmt.Sprintf("install state root %q cannot be read safely (path-scope conflict at %q: directory that cannot be read (permission denied); give the directory read and search permission); no ky, pi or ky@<namespace> target is inspected; inspect the path manually", installRoot, installRoot)
			found := false
			for _, f := range p.Findings {
				found = found || (f.Code == "validation.install-state-root-unusable" && f.Message == want)
			}
			if r.exit != 1 || !found || len(p.Targets) != 0 || !p.hasCode("validation.config-ky-namespaces") || !p.hasCode("advisory.ky-namespace-discovered") {
				t.Fatalf("doctor: want exit 1, no target and %q: %+v", want, r)
			}
			expect(t, run(t, root, "doctor"), 1, "validation.install-state-root-unusable: "+want+"\n")
			sameSnapshot(t, before, snap())
			if mode == 0o000 {
				blocked := fmt.Sprintf("path-scope conflict at %q: directory without search permission (permission denied); give the directory search permission", installRoot)
				run := func(extra []string, args ...string) result { return runBinary(t, binPath, root, extra, args...) }
				expectRefusal(t, run, blocked, "install", "pi")
				expectRefusal(t, run, blocked, "uninstall", "pi")
				sameSnapshot(t, before, snap())
			} else {
				expect(t, run(t, root, "uninstall", "pi"), 0, "uninstalled")
			}
		})
	}
}

// A relative XDG_CONFIG_HOME is refused like a relative XDG_STATE_HOME:
// install (also --force) and uninstall of ky and ky@<namespace> exit 3 with
// "XDG_CONFIG_HOME must be absolute", never exit 4. Pi does not use the config
// base and still works. Bare install cannot detect Ky without the config base,
// so it skips ky. A relative XDG_DATA_HOME or XDG_STATE_HOME keeps its
// refusal in install, uninstall and bare install. Doctor never stops on one of
// them: a relative XDG_CONFIG_HOME or XDG_DATA_HOME is one failing finding per
// Ky target, which doctor does not report, and it still reports pi; a relative
// XDG_STATE_HOME is validation.install-state-root-unusable and no target.
// Nothing is written, also not below the working directory.
func TestRelativeXDGBase(t *testing.T) {
	rel := "ky-tavily-relative-xdg"
	for _, c := range []struct {
		variable string
		want     func(target string) string
		refused  []string
	}{
		{"XDG_CONFIG_HOME", func(string) string {
			return fmt.Sprintf("path-scope conflict at %q: XDG_CONFIG_HOME must be absolute", rel)
		}, []string{"ky", "ky@xy"}},
		{"XDG_DATA_HOME", func(target string) string {
			return fmt.Sprintf("path-scope conflict at %q: invalid component ID, kind or root", rel+"/ky-tavily/"+target+"/skills")
		}, []string{"ky", "ky@xy"}},
		{"XDG_STATE_HOME", func(string) string {
			return fmt.Sprintf("path-scope conflict at %q: XDG_STATE_HOME must be absolute", rel)
		}, []string{"ky", "ky@xy", "pi"}},
	} {
		t.Run(c.variable, func(t *testing.T) {
			root := t.TempDir()
			for _, dir := range []string{"config/ky", "config/xy", "home/.pi"} {
				if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			write(t, filepath.Join(root, "config/ky-tavily/config.yaml"), "ky:\n  namespaces: [xy]\n")
			expect(t, run(t, root, "install"), 0, "installed ky@xy")
			// Discovery still reads the registry, and without a config base
			// it has nothing to compare config_d with: no mismatch finding.
			write(t, filepath.Join(root, "state/ky-applications/qq.json"), `{"schema":1,"application":"qq","config_d":"/elsewhere/qq/config.d","capabilities":["config.d","mcp.servers","skills.sources"]}`)
			env := []string{c.variable + "=" + rel}
			run := func(extra []string, args ...string) result {
				return runBinary(t, binPath, root, append(append([]string{}, env...), extra...), args...)
			}
			before := snapshot(t, root)
			for _, target := range c.refused {
				for _, args := range [][]string{{"install", target}, {"install", target, "--force"}, {"uninstall", target}} {
					expectRefusal(t, run, c.want(target), args...)
				}
			}
			if !slices.Contains(c.refused, "pi") {
				expect(t, run(nil, "install", "pi"), 0, "pi skill at "+root+"/state/ky-tavily/install/pi is already current")
			}
			p, r := doctorJSONWith(t, run)
			text := run(nil, "doctor")
			var msgs, lines []string
			for _, f := range p.Findings {
				if f.Code == "refusal.path-scope-conflict" || f.Code == "validation.install-state-root-unusable" {
					msgs = append(msgs, f.Code+": "+f.Message)
				}
				lines = append(lines, f.Code+": "+f.Message)
			}
			// One finding each for ky and the receipted ky@xy; with a
			// relative XDG_CONFIG_HOME the tool config that lists xy is not
			// found, so the receipt alone makes ky@xy visible.
			want := []string{"refusal.path-scope-conflict: ky: " + c.want("ky"), "refusal.path-scope-conflict: ky@xy: " + c.want("ky@xy")}
			targets := []string{"pi"}
			if c.variable == "XDG_STATE_HOME" {
				stateRoot := rel + "/ky-tavily/install"
				want = []string{fmt.Sprintf("validation.install-state-root-unusable: install state root %q cannot be read safely (%s); no ky, pi or ky@<namespace> target is inspected; inspect the path manually", stateRoot, c.want(""))}
				targets = nil
			}
			if r.exit != 1 || strings.Join(msgs, "\n") != strings.Join(want, "\n") || len(p.Targets) != len(targets) || (targets != nil && p.target("pi") != "current") ||
				!strings.Contains(r.stderr, `"code":"doctor.findings-present"`) {
				t.Fatalf("doctor: want exit 1, targets %v and findings %q: %+v", targets, want, r)
			}
			if c.variable != "XDG_STATE_HOME" && !p.hasCode("advisory.ky-namespace-discovered") {
				t.Fatalf("doctor skipped discovery: %+v", r)
			}
			if c.variable == "XDG_CONFIG_HOME" && p.hasCode("advisory.ky-namespace-config-dir-mismatch") {
				t.Fatalf("doctor compared config_d with a relative config base: %+v", r)
			}
			if text.exit != 1 || !strings.HasSuffix(text.stdout, strings.Join(lines, "\n")+"\n") {
				t.Fatalf("text and --json disagree: %+v\n%v", text, lines)
			}
			bare := run(nil, "install")
			if c.variable == "XDG_CONFIG_HOME" {
				expect(t, bare, 0, "skipped ky — not detected\n")
				expect(t, bare, 0, "current pi skill")
			} else {
				for _, target := range c.refused {
					expect(t, bare, 1, "refused "+target+" — "+c.want(target)+"\n")
				}
			}
			sameSnapshot(t, before, snapshot(t, root))
			if _, err := os.Lstat(rel); !os.IsNotExist(err) {
				t.Fatalf("relative base created below the working directory: %v", err)
			}
		})
	}
}

// Doctor turns any path-scope refusal while planning a target into that
// target's failing finding, named with the target, and still reports the
// other targets; install refuses the same target with exit 3 and the plain
// message. A relative XDG_CONFIG_HOME that still reaches the tool config
// gives one finding per Ky target, each with its own name. Other planning
// refusals are covered too: a data base inside the install state root and a
// relative HOME. An unset HOME with an unset XDG_CONFIG_HOME is not a
// relative XDG_CONFIG_HOME and keeps the system error (exit 4).
func TestDoctorPlanRefusalNamesTarget(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name    string
		env     func(root string) []string
		finding func(root string) []string // want, in doctor's order
		install string                     // a target install refuses
		other   string                     // a target doctor still reports
	}{
		{
			"relative-config",
			func(root string) []string {
				rel, err := filepath.Rel(cwd, filepath.Join(root, "config"))
				if err != nil {
					t.Fatal(err)
				}
				return []string{"XDG_CONFIG_HOME=" + rel}
			},
			func(root string) []string {
				rel, _ := filepath.Rel(cwd, filepath.Join(root, "config"))
				msg := fmt.Sprintf("path-scope conflict at %q: XDG_CONFIG_HOME must be absolute", rel)
				return []string{"ky: " + msg, "ky@abc: " + msg, "ky@xy: " + msg}
			},
			"ky@abc",
			"pi",
		},
		{
			"data-in-bookkeeping",
			func(root string) []string {
				return []string{"XDG_DATA_HOME=" + root + "/state/ky-tavily/install/ky@abc"}
			},
			func(root string) []string {
				return []string{fmt.Sprintf("ky@abc: path-scope conflict at %q: component overlaps private bookkeeping", root+"/state/ky-tavily/install/ky@abc/ky-tavily/ky@abc/skills")}
			},
			"ky@abc",
			"pi",
		},
		{
			"relative-home",
			func(string) []string { return []string{"HOME=relhome"} },
			func(string) []string {
				return []string{`pi: path-scope conflict at "relhome/.pi/agent/skills/researching-with-tavily": invalid component ID, kind or root`}
			},
			"pi",
			"ky",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			for _, dir := range []string{"config/ky", "config/xy", "home/.pi"} {
				if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			expect(t, run(t, root, "install", "ky@xy"), 0, "installed")
			write(t, filepath.Join(root, "config/ky-tavily/config.yaml"), "ky:\n  namespaces: [abc]\n")
			env := c.env(root)
			run := func(extra []string, args ...string) result {
				return runBinary(t, binPath, root, append(append([]string{}, env...), extra...), args...)
			}
			before := snapshot(t, root)
			p, r := doctorJSONWith(t, run)
			var got []string
			for _, f := range p.Findings {
				if f.Code == "refusal.path-scope-conflict" {
					got = append(got, f.Message)
				}
			}
			want := c.finding(root)
			if r.exit != 1 || strings.Join(got, "\n") != strings.Join(want, "\n") || p.target(c.other) == "" {
				t.Fatalf("doctor: want exit 1, %s reported and findings %q: %+v", c.other, want, r)
			}
			for _, f := range want {
				if p.target(strings.SplitN(f, ": ", 2)[0]) != "" {
					t.Fatalf("doctor reports a target it could not plan: %+v", r)
				}
			}
			// Install keeps the plain refusal, without the target name.
			expectRefusal(t, run, strings.SplitN(want[0], ": ", 2)[1], "install", c.install)
			sameSnapshot(t, before, snapshot(t, root))
		})
	}

	t.Run("unset-home-and-config", func(t *testing.T) {
		root := t.TempDir()
		env := []string{"HOME=", "XDG_CONFIG_HOME="}
		for _, args := range [][]string{{"install", "ky"}, {"doctor"}} {
			r := runBinary(t, binPath, root, env, args...)
			expect(t, r, 4, "ky-tavily: "+args[0]+": neither $XDG_CONFIG_HOME nor $HOME are defined\n")
		}
	})
}
