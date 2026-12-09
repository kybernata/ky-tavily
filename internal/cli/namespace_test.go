package cli_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func xyFragment(root string) string {
	return filepath.Join(root, "config/xy/config.d/ky-tavily.yaml")
}

func xySkill(root string) string {
	return filepath.Join(root, "data/ky-tavily/ky@xy/skills/researching-with-tavily/SKILL.md")
}

// snapshot lists every path under root with its file bytes, so a test can prove
// a command wrote nothing (no config, data, state or lock dirs or files).
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		if d.IsDir() || d.Type()&os.ModeSymlink != 0 {
			out[rel+"/"] = ""
			return nil
		}
		b, err := os.ReadFile(p)
		out[rel] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func sameSnapshot(t *testing.T, before, after map[string]string) {
	t.Helper()
	if len(before) != len(after) {
		t.Fatalf("filesystem changed: %v -> %v", before, after)
	}
	for k, v := range before {
		if w, ok := after[k]; !ok || w != v {
			t.Fatalf("filesystem changed at %s", k)
		}
	}
}

type doctorPayload struct {
	Findings []struct{ Code, Message string }
	Targets  []struct{ Harness, State string }
}

func doctorJSON(t *testing.T, root string, args ...string) (doctorPayload, result) {
	t.Helper()
	r := run(t, root, append([]string{"doctor", "--json"}, args...)...)
	var p doctorPayload
	if err := json.Unmarshal([]byte(r.stdout), &p); err != nil {
		t.Fatalf("doctor: %+v %v", r, err)
	}
	return p, r
}

func (p doctorPayload) target(name string) string {
	for _, v := range p.Targets {
		if v.Harness == name {
			return v.State
		}
	}
	return ""
}

func (p doctorPayload) hasCode(code string) bool {
	for _, f := range p.Findings {
		if f.Code == code {
			return true
		}
	}
	return false
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func TestKyNamespaceLifecycleAndIndependence(t *testing.T) {
	root := t.TempDir()
	kyFragment := filepath.Join(root, "config/ky/config.d/ky-tavily.yaml")
	expect(t, run(t, root, "install", "ky@xy"), 0, "installed ky@xy skill at")
	expect(t, run(t, root, "install", "ky", "--access-mode", "keyless"), 0, "installed ky skill")
	if !exists(receipt(root, "ky@xy")) || !exists(receipt(root, "ky")) || !exists(xySkill(root)) {
		t.Fatal("missing ky@xy or ky outputs")
	}
	xy, plain := read(t, xyFragment(root)), read(t, kyFragment)
	if !strings.Contains(xy, "from_env: TAVILY_API_KEY") || strings.Contains(plain, "TAVILY_API_KEY") {
		t.Fatalf("keyed/keyless per target:\n%s\n---\n%s", xy, plain)
	}
	if !strings.Contains(xy, filepath.Join(root, "data/ky-tavily/ky@xy/skills")) || !strings.Contains(plain, filepath.Join(root, "data/ky-tavily/ky/skills")) {
		t.Fatalf("skill source path per target:\n%s\n---\n%s", xy, plain)
	}
	state(t, root, "ky@xy", "current")
	if p, _ := doctorJSON(t, root, "--access-mode", "keyless"); p.target("ky") != "current" {
		t.Fatalf("keyless ky not current: %+v", p)
	}
	kyBytes, kySkillBytes := plain, read(t, skill(root, "ky"))

	expect(t, run(t, root, "uninstall", "ky@xy", "--json"), 0, `"harness":"ky@xy"`)
	if exists(xyFragment(root)) || exists(xySkill(root)) || exists(receipt(root, "ky@xy")) {
		t.Fatal("ky@xy output survived uninstall")
	}
	if read(t, kyFragment) != kyBytes || read(t, skill(root, "ky")) != kySkillBytes {
		t.Fatal("uninstalling ky@xy changed ky")
	}
	expect(t, run(t, root, "uninstall", "ky"), 0, "uninstalled")
}

func TestKyAtKyIsKy(t *testing.T) {
	root := t.TempDir()
	expect(t, run(t, root, "install", "ky@ky", "--json"), 0, `"harness":"ky","dir"`)
	if !exists(receipt(root, "ky")) || exists(receipt(root, "ky@ky")) || !exists(skill(root, "ky")) {
		t.Fatal("ky@ky must be the ky target")
	}
	expect(t, run(t, root, "install", "ky"), 0, "already current")
	expect(t, run(t, root, "uninstall", "ky@ky"), 0, "uninstalled ky skill")
}

func TestKyNamespaceInvalidTargets(t *testing.T) {
	root := t.TempDir()
	before := snapshot(t, root)
	long := "ky@" + strings.Repeat("a", 65)
	for _, bad := range []string{"ky@", "ky@.", "ky@a/b", `ky@a\b`, "ky@..", "ky@a/", "ky@KY", "ky@Xy", "ky@a:b", "ky@ ky", "ky@a\nb", "ky@-x", "ky@.x", "ky@ky-tavily", long} {
		for _, verb := range []string{"install", "uninstall"} {
			for _, extra := range [][]string{nil, {"--force"}} {
				if verb == "uninstall" && extra != nil {
					continue
				}
				expect(t, run(t, root, append([]string{verb, bad, "--json"}, extra...)...), 1, "validation.ky-namespace")
			}
		}
	}
	for _, bad := range []string{"pi@x", "foo@x", "kyx@xy", "xy"} {
		expect(t, run(t, root, "install", bad), 1, "unknown harness")
		expect(t, run(t, root, "uninstall", bad), 1, "unknown harness")
	}
	expect(t, run(t, root, "install", "--help"), 0, "ky@<namespace>")
	expect(t, run(t, root, "uninstall"), 0, "ky@<namespace>")
	sameSnapshot(t, before, snapshot(t, root))
	// Boundary-valid names are accepted.
	expect(t, run(t, root, "install", "ky@"+strings.Repeat("a", 64)), 0, "installed")
	expect(t, run(t, root, "install", "ky@a.b_c-1"), 0, "installed")
}

func TestBareInstallConfiguredNamespaces(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "config/ky-tavily/config.yaml"), "ky:\n  namespaces: [xy, ky, xy, zz]\n")
	write(t, filepath.Join(root, "config/xy/keep"), "x")
	r := run(t, root, "install", "--json")
	expect(t, r, 0, `"harness":"ky@xy","status":"installed"`)
	expect(t, r, 0, `"harness":"ky@zz","status":"skipped"`)
	if strings.Count(r.stdout, `"harness":"ky",`) != 1 || strings.Contains(r.stdout, "ky@ky") || !exists(xyFragment(root)) {
		t.Fatalf("bad bare install: %+v", r)
	}
	if exists(filepath.Join(root, "config/zz")) {
		t.Fatal("skipped namespace was created")
	}
}

func TestInvalidConfiguredNamespaces(t *testing.T) {
	root := t.TempDir()
	for _, body := range []string{"ky:\n  namespaces: [a/b]\n", "ky:\n  namespaces: xy\n", "ky:\n  namespaces: [1]\n", "ky: 3\n", "ky:\n  namespaces: [KY]\n", "ky: [unclosed\n"} {
		write(t, filepath.Join(root, "config/ky-tavily/config.yaml"), body)
		expect(t, run(t, root, "install", "--json"), 1, "validation.config-")
		p, r := doctorJSON(t, root)
		if r.exit != 1 || p.target("ky") == "" || p.target("pi") == "" || (!p.hasCode("validation.config-ky-namespaces") && !p.hasCode("validation.config-invalid")) {
			t.Fatalf("doctor must report findings and still list ky, pi: %+v", r)
		}
	}
	// Valid entries are still reported beside an invalid one.
	write(t, filepath.Join(root, "config/ky-tavily/config.yaml"), "ky:\n  namespaces: [good, BAD]\n")
	p, r := doctorJSON(t, root)
	if r.exit != 1 || !p.hasCode("validation.config-ky-namespaces") || p.target("ky@good") != "missing" {
		t.Fatalf("%+v", r)
	}
	// Named targets never read tool config.
	expect(t, run(t, root, "install", "ky@xy"), 0, "installed")
}

func TestDoctorReceiptProblemsDoNotAbort(t *testing.T) {
	root := t.TempDir()
	expect(t, run(t, root, "install", "ky@xy"), 0, "installed")
	installRoot := filepath.Join(root, "state/ky-tavily/install")
	for _, name := range []string{"ky@a:b", "ky@ky", "ky@KY", "ky@ a"} {
		if err := os.MkdirAll(filepath.Join(installRoot, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(installRoot, "ky@xy"), filepath.Join(installRoot, "ky@link")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(installRoot, "ky@file"), "x")
	before := snapshot(t, root)
	p, r := doctorJSON(t, root)
	if r.exit != 1 || p.target("ky") == "" || p.target("pi") == "" || p.target("ky@xy") != "current" {
		t.Fatalf("%+v", r)
	}
	names, links := 0, 0
	for _, f := range p.Findings {
		switch f.Code {
		case "validation.ky-receipt-name":
			names++
		case "validation.ky-receipt-not-directory":
			links++
		}
	}
	if names != 4 || links != 2 {
		t.Fatalf("names=%d links=%d: %+v", names, links, p.Findings)
	}
	for _, v := range p.Targets {
		if strings.Contains(v.Harness, "link") || strings.Contains(v.Harness, "KY") {
			t.Fatalf("bad entry reported as target: %+v", p.Targets)
		}
	}
	sameSnapshot(t, before, snapshot(t, root))
	expect(t, run(t, root, "doctor"), 1, "validation.ky-receipt-name")

	// Listed namespaces whose receipt entry is a regular file or a symlink.
	write(t, filepath.Join(root, "config/ky-tavily/config.yaml"), "ky:\n  namespaces: [zz, qq, good]\n")
	write(t, filepath.Join(installRoot, "ky@zz"), "x")
	if err := os.Symlink(filepath.Join(installRoot, "ky@xy"), filepath.Join(installRoot, "ky@qq")); err != nil {
		t.Fatal(err)
	}
	before = snapshot(t, root)
	p, r = doctorJSON(t, root)
	if r.exit != 1 || p.target("ky") == "" || p.target("pi") == "" || p.target("ky@xy") != "current" || p.target("ky@good") != "missing" {
		t.Fatalf("%+v", r)
	}
	if p.target("ky@zz") != "" || p.target("ky@qq") != "" || !p.hasCode("validation.ky-receipt-not-directory") {
		t.Fatalf("listed non-directory receipts: %+v", p)
	}
	var msgs []string
	for _, f := range p.Findings {
		if f.Code == "validation.ky-receipt-not-directory" {
			msgs = append(msgs, f.Message)
		}
	}
	for _, n := range []string{"ky@zz", "ky@qq"} {
		if !strings.Contains(strings.Join(msgs, "\n"), n) {
			t.Fatalf("no finding for %s: %v", n, msgs)
		}
	}
	sameSnapshot(t, before, snapshot(t, root))
}

// A static target (ky, pi) whose receipt entry is a symlink or a regular file
// is a failing finding, not an abort; named install/uninstall still refuse.
func TestDoctorStaticReceiptNotDirectory(t *testing.T) {
	cases := []struct{ target, other, code string }{
		{"ky", "pi", "validation.ky-receipt-not-directory"},
		{"pi", "ky", "validation.pi-receipt-not-directory"},
	}
	for _, c := range cases {
		for _, kind := range []string{"symlink", "file"} {
			t.Run(c.target+"/"+kind, func(t *testing.T) {
				root := t.TempDir()
				expect(t, run(t, root, "install", "ky@xy"), 0, "installed")
				installRoot := filepath.Join(root, "state/ky-tavily/install")
				entry := filepath.Join(installRoot, c.target)
				if kind == "symlink" {
					if err := os.Symlink(filepath.Join(installRoot, "ky@xy"), entry); err != nil {
						t.Fatal(err)
					}
				} else {
					write(t, entry, "x")
				}
				before := snapshot(t, root)
				p, r := doctorJSON(t, root)
				if r.exit != 1 || p.target(c.target) != "" || p.target(c.other) == "" || p.target("ky@xy") != "current" {
					t.Fatalf("%+v", r)
				}
				var msgs []string
				for _, f := range p.Findings {
					if strings.HasSuffix(f.Code, "-receipt-not-directory") {
						msgs = append(msgs, f.Code+": "+f.Message)
					}
				}
				if len(msgs) != 1 || !strings.HasPrefix(msgs[0], c.code+": ") || !strings.Contains(msgs[0], `"`+c.target+`"`) {
					t.Fatalf("findings: %v", msgs)
				}
				expect(t, run(t, root, "doctor"), 1, c.code)
				sameSnapshot(t, before, snapshot(t, root))
				for _, args := range [][]string{
					{"install", c.target},
					{"install", c.target, "--force"},
					{"install", c.target, "--recover"},
					{"uninstall", c.target},
					{"uninstall", c.target, "--recover"},
				} {
					expect(t, run(t, root, args...), 3, `path-scope conflict at "`+entry+`"`)
				}
			})
		}
	}
}

// Bare install refuses only the target whose receipt entry is not a
// directory, for a symlink and a regular file alike, and still installs the
// other detected target.
func TestBareInstallReceiptNotDirectory(t *testing.T) {
	for _, c := range [][2]string{{"ky", "pi"}, {"pi", "ky"}} {
		target, other := c[0], c[1]
		for _, kind := range []string{"symlink", "file"} {
			t.Run(target+"/"+kind, func(t *testing.T) {
				root := t.TempDir()
				for _, dir := range []string{"config/ky", "home/.pi"} {
					if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
						t.Fatal(err)
					}
				}
				entry := filepath.Join(root, "state/ky-tavily/install", target)
				if kind == "symlink" {
					if err := os.MkdirAll(filepath.Dir(entry), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(t.TempDir(), entry); err != nil {
						t.Fatal(err)
					}
				} else {
					write(t, entry, "x")
				}
				r := run(t, root, "install")
				expect(t, r, 1, "refused "+target+` — path-scope conflict at "`+entry+`"`)
				expect(t, r, 1, "installed "+other+" skill")
				expect(t, r, 1, "did not install ("+target+")")
				if !exists(receipt(root, other)) || !exists(skill(root, other)) {
					t.Fatal("missing outputs for", other)
				}
				info, err := os.Lstat(entry)
				if err != nil {
					t.Fatal(err)
				}
				if (kind == "symlink") != (info.Mode()&os.ModeSymlink != 0) || (kind == "file" && read(t, entry) != "x") {
					t.Fatal("receipt entry changed")
				}
				if exists(skill(root, target)) || exists(filepath.Join(root, "config/ky/config.d/ky-tavily.yaml")) != (target == "pi") {
					t.Fatal("wrote outputs for refused", target)
				}
			})
		}
	}
}

// symlinkReason matches the symlink refusal's reason, raw or JSON-escaped,
// for a symlinked ancestor below the base or a symlinked destination.
var symlinkReason = regexp.MustCompile(`symlink to \\?"[^"]*?\\?"; (` + regexp.QuoteMeta(ancestorRemedy) + `|` + regexp.QuoteMeta(destinationRemedy) + `)`)

// sameButReason checks that the symlink refusal carries the remedy and is
// otherwise identical to the regular-file refusal at the same path.
func sameButReason(t *testing.T, label string, file, symlink result) {
	t.Helper()
	if !symlinkReason.MatchString(symlink.stdout + symlink.stderr) {
		t.Fatalf("%s: symlink refusal has no remedy:\n%+v", label, symlink)
	}
	norm := func(s string) string { return symlinkReason.ReplaceAllString(s, "symlink or non-directory ancestor") }
	symlink.stdout, symlink.stderr = norm(symlink.stdout), norm(symlink.stderr)
	if file != symlink {
		t.Fatalf("%s: file and symlink differ:\n%+v\n%+v", label, file, symlink)
	}
}

// placeNonDirectory puts a regular file or a symlink to an outside directory
// at p, replacing what is there.
func placeNonDirectory(t *testing.T, p, kind string) {
	t.Helper()
	if err := os.RemoveAll(p); err != nil {
		t.Fatal(err)
	}
	if kind == "file" {
		write(t, p, "x")
		return
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), p); err != nil {
		t.Fatal(err)
	}
}

// A regular file where a component-root ancestor directory belongs is a
// read-only doctor finding, exactly as a symlink there is, never an abort.
// Only the reason differs: a symlink names its target and the remedy.
func TestDoctorComponentAncestorNotDirectory(t *testing.T) {
	for _, c := range []struct{ target, other, rel string }{
		{"ky", "pi", "config/ky"},
		{"ky", "pi", "config/ky/config.d"},
		{"ky", "pi", "data/ky-tavily"},
		{"pi", "ky", "home/.pi/agent"},
		{"pi", "ky", "home/.pi/agent/skills"},
	} {
		t.Run(c.rel, func(t *testing.T) {
			root := t.TempDir()
			ancestor := filepath.Join(root, c.rel)
			outputs := map[string]result{}
			for _, kind := range []string{"symlink", "file"} {
				placeNonDirectory(t, ancestor, kind)
				before := snapshot(t, root)
				p, r := doctorJSON(t, root)
				sameSnapshot(t, before, snapshot(t, root))
				outputs[kind] = r
				found := false
				for _, f := range p.Findings {
					found = found || f.Code == "refusal.path-scope-conflict" && strings.Contains(f.Message, `at "`+ancestor+`"`)
				}
				if r.exit != 1 || !found || p.target(c.target) != "incompatible" || p.target(c.other) == "" {
					t.Fatalf("%s: %+v", kind, r)
				}
			}
			sameButReason(t, c.rel, outputs["file"], outputs["symlink"])
		})
	}
}

// Named install and uninstall refuse a regular file at a destination
// ancestor exactly as they refuse a symlink there (only the reason differs),
// and write nothing: no destination, and no install state directory or lock.
func TestNamedComponentAncestorNotDirectory(t *testing.T) {
	for _, c := range []struct{ target, rel string }{
		{"ky", "config/ky"},
		{"ky", "config/ky/config.d"},
		{"ky", "data/ky-tavily"},
		{"ky@xy", "config/xy"},
		{"pi", "home/.pi/agent"},
		{"pi", "home/.pi/agent/skills"},
	} {
		t.Run(c.target+"/"+c.rel, func(t *testing.T) {
			root := t.TempDir()
			ancestor := filepath.Join(root, c.rel)
			for _, args := range [][]string{
				{"install", c.target},
				{"install", c.target, "--force"},
				{"install", c.target, "--recover"},
				{"uninstall", c.target},
				{"uninstall", c.target, "--recover"},
			} {
				if args[0] == "uninstall" && strings.HasSuffix(c.rel, "config.d") {
					// Without a receipt, uninstall checks the Files root
					// only, not the member below it: a regular file there
					// is "not installed", a symlink a path-scope conflict.
					continue
				}
				outputs := map[string]result{}
				for _, kind := range []string{"symlink", "file"} {
					placeNonDirectory(t, ancestor, kind)
					before := snapshot(t, root)
					r := run(t, root, args...)
					expect(t, r, 3, `path-scope conflict at "`+ancestor+`"`)
					sameSnapshot(t, before, snapshot(t, root))
					outputs[kind] = r
				}
				sameButReason(t, strings.Join(args, " "), outputs["file"], outputs["symlink"])
			}
		})
	}
}

// Hand-made bookkeeping without a lock: a path-scope refusal still writes
// nothing, and the refusal is the one locked inspection gives first.
func TestNamedRefusalBookkeepingWithoutLock(t *testing.T) {
	unknown := `{"format":1,"tool":"ky-tavily","target":"ky","components":[{"id":"bogus","kind":"tree","root":"/bogus","files":{}}]}`
	for _, c := range []struct {
		name, stamp, pending, want string
		unchanged                  bool
	}{
		// An undecodable pending record is pending work; components still refuse.
		{"undecodable pending", "", "{", `"code":"refusal.path-scope-conflict","message":"path-scope conflict at \"%CONFIGD%\"`, true},
		{"pending symlink, undecodable receipt", "{", "symlink", `"code":"refusal.path-scope-conflict","message":"path-scope conflict at \"%PENDING%\"`, true},
		// Binding errors are path-scope errors, but the receipt is incompatible.
		{"receipt with an unknown component", unknown, "", `"code":"refusal.incompatible-harness-target"`, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "state/ky-tavily/install/ky")
			pending := filepath.Join(dir, "pending.json")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if c.stamp != "" {
				write(t, receipt(root, "ky"), c.stamp)
			}
			switch c.pending {
			case "symlink":
				if err := os.Symlink(t.TempDir(), pending); err != nil {
					t.Fatal(err)
				}
			case "":
			default:
				write(t, pending, c.pending)
			}
			configD := filepath.Join(root, "config/ky/config.d")
			placeNonDirectory(t, configD, "symlink")
			want := strings.NewReplacer("%CONFIGD%", configD, "%PENDING%", pending).Replace(c.want)
			for _, args := range [][]string{{"install", "ky"}, {"uninstall", "ky"}} {
				before := snapshot(t, root)
				expect(t, run(t, root, append(args, "--json")...), 3, want)
				if c.unchanged {
					sameSnapshot(t, before, snapshot(t, root))
				}
			}
		})
	}
}

// Bare install refuses only the target with a non-directory destination
// ancestor, creates no install state for it, and still installs the other
// detected target.
func TestBareInstallComponentAncestorNotDirectory(t *testing.T) {
	for _, c := range []struct{ target, other, rel string }{
		{"ky", "pi", "config/ky/config.d"},
		{"ky", "pi", "data/ky-tavily"},
		{"pi", "ky", "home/.pi/agent"},
		{"pi", "ky", "home/.pi/agent/skills"},
	} {
		for _, kind := range []string{"symlink", "file"} {
			t.Run(c.rel+"/"+kind, func(t *testing.T) {
				root := t.TempDir()
				for _, dir := range []string{"config/ky", "home/.pi"} {
					if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
						t.Fatal(err)
					}
				}
				ancestor := filepath.Join(root, c.rel)
				placeNonDirectory(t, ancestor, kind)
				r := run(t, root, "install")
				expect(t, r, 1, "refused "+c.target+` — path-scope conflict at "`+ancestor+`"`)
				expect(t, r, 1, "installed "+c.other+" skill")
				if !exists(receipt(root, c.other)) || !exists(skill(root, c.other)) {
					t.Fatal("missing outputs for", c.other)
				}
				entry := filepath.Join(root, "state/ky-tavily/install", c.target)
				if _, err := os.Lstat(entry); !errors.Is(err, fs.ErrNotExist) {
					t.Fatalf("install state for refused %s: %v", c.target, err)
				}
				info, err := os.Lstat(ancestor)
				if err != nil || (kind == "symlink") != (info.Mode()&os.ModeSymlink != 0) || (kind == "file" && read(t, ancestor) != "x") {
					t.Fatal("ancestor changed")
				}
			})
		}
	}
}

// An install state root that is (or sits below) a symlink or non-directory is
// one failing finding; doctor inspects no receipt-based target, never reads
// through the symlink, and still reports its other checks.
func TestDoctorInstallStateRootUnusable(t *testing.T) {
	for _, kind := range []string{"file", "symlink", "dangling", "state-file", "state-symlink"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			expect(t, run(t, root, "install", "ky@xy"), 0, "installed")
			installRoot := filepath.Join(root, "state/ky-tavily/install")
			elsewhere := filepath.Join(root, "elsewhere")
			move := func(from string) {
				if err := os.Rename(from, elsewhere); err != nil {
					t.Fatal(err)
				}
			}
			link := func(target, at string) {
				if err := os.Symlink(target, at); err != nil {
					t.Fatal(err)
				}
			}
			switch kind {
			case "file":
				move(installRoot)
				write(t, installRoot, "x")
			case "symlink": // points at real receipts, which must not be read
				move(installRoot)
				link(elsewhere, installRoot)
			case "dangling":
				move(installRoot)
				link(filepath.Join(root, "nowhere"), installRoot)
			case "state-file":
				move(filepath.Join(root, "state/ky-tavily"))
				write(t, filepath.Join(root, "state/ky-tavily"), "x")
			case "state-symlink": // a symlinked ancestor of the root below the
				// state base; a symlinked base itself is resolved and trusted
				move(filepath.Join(root, "state/ky-tavily"))
				link(elsewhere, filepath.Join(root, "state/ky-tavily"))
			}
			// Other checks still run: a config problem and a discovery advisory.
			write(t, filepath.Join(root, "config/ky-tavily/config.yaml"), "ky:\n  namespaces: [xy, BAD]\n")
			write(t, filepath.Join(root, "runtime/ky/1.json"), `{"initial_state":{"application":"zz"}}`)
			before := snapshot(t, root)
			p, r := doctorJSON(t, root)
			if r.exit != 1 || len(p.Targets) != 0 || !p.hasCode("validation.config-ky-namespaces") || !p.hasCode("advisory.ky-namespace-discovered") {
				t.Fatalf("%+v", r)
			}
			var msgs, lines []string
			for _, f := range p.Findings {
				if f.Code == "validation.install-state-root-unusable" {
					msgs = append(msgs, f.Message)
				}
				lines = append(lines, f.Code+": "+f.Message)
			}
			if len(msgs) != 1 || !strings.Contains(msgs[0], `"`+installRoot+`"`) || !strings.Contains(msgs[0], "inspect the path manually") {
				t.Fatalf("findings: %+v", p.Findings)
			}
			text := run(t, root, "doctor")
			if text.exit != 1 || text.stdout != strings.Join(lines, "\n")+"\n" {
				t.Fatalf("text and --json disagree: %+v\n%v", text, lines)
			}
			sameSnapshot(t, before, snapshot(t, root))
		})
	}
}

func TestPendingOperationIndependence(t *testing.T) {
	bin := recoveryBinary(t)
	for _, pair := range [][2]string{{"ky@xy", "ky"}, {"ky", "ky@xy"}} {
		stuck, other := pair[0], pair[1]
		root := t.TempDir()
		expect(t, runBinary(t, bin, root, []string{"BDS296_TEST_FAILURE=pending"}, "install", stuck), 3, "incomplete")
		if !exists(filepath.Join(root, "state/ky-tavily/install", stuck, "pending.json")) {
			t.Fatal("no pending.json for", stuck)
		}
		expect(t, runBinary(t, bin, root, nil, "install", other), 0, "installed")
		expect(t, runBinary(t, bin, root, nil, "uninstall", other), 0, "uninstalled")
		expect(t, runBinary(t, bin, root, nil, "install", stuck), 3, "pending install/uninstall")
		expect(t, runBinary(t, bin, root, nil, "install", stuck, "--recover"), 0, "installed")
	}
}

func TestDoctorListsReceiptNamespaceNotInConfig(t *testing.T) {
	root := t.TempDir()
	empty := snapshot(t, root)
	r := run(t, root, "doctor", "--json")
	if strings.Contains(r.stdout, "ky@") {
		t.Fatalf("unexpected namespace target: %s", r.stdout)
	}
	sameSnapshot(t, empty, snapshot(t, root))
	expect(t, run(t, root, "install", "ky@xy"), 0, "installed")
	state(t, root, "ky@xy", "current")
	write(t, filepath.Join(root, "config/ky-tavily/config.yaml"), "ky:\n  namespaces: [other]\n")
	state(t, root, "ky@xy", "current")
	state(t, root, "ky@other", "missing")
	before := snapshot(t, root)
	run(t, root, "doctor")
	run(t, root, "doctor", "--json")
	sameSnapshot(t, before, snapshot(t, root))
	var payload struct{ Targets []struct{ Harness string } }
	if err := json.Unmarshal([]byte(run(t, root, "doctor", "--json").stdout), &payload); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, v := range payload.Targets {
		names = append(names, v.Harness)
	}
	if strings.Join(names, ",") != "ky,pi,ky@other,ky@xy" {
		t.Fatalf("targets = %v", names)
	}
}

func TestKyNamespaceForceAndRefusal(t *testing.T) {
	root := t.TempDir()
	write(t, xyFragment(root), "foreign fragment")
	r := run(t, root, "install", "ky@xy")
	expect(t, r, 3, "install ky@xy --force")
	expect(t, run(t, root, "install", "ky@xy", "--force"), 0, "installed")
	if strings.Contains(read(t, xyFragment(root)), "foreign") {
		t.Fatal("force did not overwrite")
	}
}

func TestKyNamespaceRecovery(t *testing.T) {
	bin := recoveryBinary(t)
	root := t.TempDir()
	expect(t, runBinary(t, bin, root, []string{"BDS296_TEST_FAILURE=members"}, "install", "ky@xy"), 3, "incomplete")
	expect(t, runBinary(t, bin, root, nil, "doctor", "--json"), 1, "incomplete-operation")
	expect(t, runBinary(t, bin, root, nil, "install", "ky@xy"), 3, "pending install/uninstall")
	expect(t, runBinary(t, bin, root, nil, "install", "ky@xy", "--recover"), 0, "installed")
	expect(t, runBinary(t, bin, root, nil, "install", "ky@xy"), 0, "already current")
	expect(t, runBinary(t, bin, root, []string{"BDS296_TEST_FAILURE=members"}, "uninstall", "ky@xy"), 3, "incomplete")
	expect(t, runBinary(t, bin, root, nil, "uninstall", "ky@xy", "--recover"), 0, "uninstalled")
	if exists(xySkill(root)) || exists(xyFragment(root)) {
		t.Fatal("owned output survived")
	}
}
