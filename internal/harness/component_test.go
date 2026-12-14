package harness

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kybernata/ky-tavily/internal/manifest"
)

// componentFixture compiles plan N (a file-set and a tree component) or, with
// added, plan N+1, which a later release extends with one more tree and one
// more file-set component (T45). All roots live under a disposable folder.
type componentFixture struct{ root string }

func newComponentFixture(t *testing.T) componentFixture {
	t.Helper()
	root := t.TempDir()
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	return componentFixture{root}
}

func (f componentFixture) shared() string {
	return filepath.Join(f.root, "config", "ky", "config.d")
}

func (f componentFixture) skill() string {
	return filepath.Join(f.root, "data", "ky-tavily", "skill")
}

func (f componentFixture) addonTree() string {
	return filepath.Join(f.root, "data", "ky-tavily", "addon")
}

func (f componentFixture) addonFile(name string) string {
	return filepath.Join(f.shared(), name)
}

func (f componentFixture) receipt(t *testing.T) string {
	t.Helper()
	return filepath.Join(f.target(t, false, false).Dir, manifest.StampFileName)
}

// addedMembers lists the destinations plan N+1 writes and plan N does not.
func (f componentFixture) addedMembers() []string {
	return []string{filepath.Join(f.addonTree(), "addon.txt"), f.addonFile("ky-tavily-addon.yaml")}
}

func (f componentFixture) plan(added, render bool) []Component {
	components := []Component{
		{ID: "config", Kind: Files, Root: f.shared(), Allowed: []string{"ky-tavily.yaml"}},
		{ID: "skills", Kind: Tree, Root: f.skill()},
	}
	if render {
		components[0].Output = map[string][]byte{"ky-tavily.yaml": []byte("ky-tavily fragment")}
		components[1].Output = map[string][]byte{"nested/SKILL.md": []byte("ky-tavily skill")}
	}
	if added {
		tree := Component{ID: "addon", Kind: Tree, Root: f.addonTree()}
		files := Component{ID: "addon-config", Kind: Files, Root: f.shared(), Allowed: []string{"ky-tavily-addon.yaml", "ky-tavily-addon-old.yaml"}}
		if render {
			tree.Output = map[string][]byte{"addon.txt": []byte("ky-tavily addon")}
			files.Output = map[string][]byte{"ky-tavily-addon.yaml": []byte("ky-tavily addon fragment")}
		}
		components = append(components, tree, files)
	}
	return components
}

func (f componentFixture) target(t *testing.T, added, render bool) *Target {
	t.Helper()
	target, err := NewTarget("shared", f.plan(added, render))
	if err != nil {
		t.Fatal(err)
	}
	return target
}

func (f componentFixture) inspect(t *testing.T, added bool) Inspection {
	t.Helper()
	i, err := f.target(t, added, true).Inspect()
	if err != nil {
		t.Fatal(err)
	}
	return i
}

// run is one locked verb run without the verb's policy: it applies whatever
// the inspection prepared, so a refusal here comes from the harness itself.
// The install verb adds its policy (no --force for incompatible) on top.
func (f componentFixture) run(t *testing.T, added, uninstall, recoverOperation bool) error {
	t.Helper()
	s, err := f.target(t, added, !uninstall).Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}()
	if _, err := s.Inspect(uninstall); err != nil {
		t.Fatal(err)
	}
	return s.Apply("v1", uninstall, recoverOperation)
}

func states(i Inspection) map[string]State {
	out := map[string]State{}
	for _, c := range i.Components {
		out[c.ID] = c.State
	}
	return out
}

func messages(i Inspection) string {
	var b strings.Builder
	for _, finding := range i.Findings {
		b.WriteString(finding.Code + ": " + finding.Message + "\n")
	}
	return b.String()
}

func readBytes(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func receiptIDs(t *testing.T, f componentFixture) []string {
	t.Helper()
	var r Receipt
	if err := json.Unmarshal(readBytes(t, f.receipt(t)), &r); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, c := range r.Components {
		ids = append(ids, c.ID)
	}
	return ids
}

func assertCurrent(t *testing.T, f componentFixture, added bool) {
	t.Helper()
	i := f.inspect(t, added)
	if i.State != Current || i.Pending {
		t.Fatalf("state = %s, pending = %v, want current\n%s", i.State, i.Pending, messages(i))
	}
}

// assertAddedContent checks the bytes plan N+1 writes for its added components.
func assertAddedContent(t *testing.T, f componentFixture) {
	t.Helper()
	if got := string(readBytes(t, filepath.Join(f.addonTree(), "addon.txt"))); got != "ky-tavily addon" {
		t.Fatalf("addon tree member = %q", got)
	}
	if got := string(readBytes(t, f.addonFile("ky-tavily-addon.yaml"))); got != "ky-tavily addon fragment" {
		t.Fatalf("addon file member = %q", got)
	}
	if got := strings.Join(receiptIDs(t, f), ","); got != "config,skills,addon,addon-config" {
		t.Fatalf("receipt components = %s", got)
	}
}

// upgrade installs plan N+1 over plan N with a plain install and checks that
// the receipt now records every component.
func upgrade(t *testing.T, f componentFixture) {
	t.Helper()
	if err := f.run(t, true, false, false); err != nil {
		t.Fatalf("plain install of plan N+1: %v", err)
	}
	assertAddedContent(t, f)
	assertCurrent(t, f, true)
}

// TestComponentAdded_Upgrade proves T45 (C4.6): a component absent from an
// otherwise valid receipt, with no content at its destinations, is missing,
// the target is stale with "desired versus receipt: added", and a plain
// install adds it to the receipt.
func TestComponentAdded_Upgrade(t *testing.T) {
	f := newComponentFixture(t)
	if err := f.run(t, false, false, false); err != nil {
		t.Fatal(err)
	}
	assertCurrent(t, f, false)

	i := f.inspect(t, true)
	want := map[string]State{"config": Current, "skills": Current, "addon": Missing, "addon-config": Missing}
	if i.State != Stale || !maps.Equal(states(i), want) {
		t.Fatalf("state = %s, components = %v, want stale with %v\n%s", i.State, states(i), want, messages(i))
	}
	for _, p := range f.addedMembers() {
		if !strings.Contains(messages(i), "desired versus receipt: added "+p) {
			t.Fatalf("doctor did not name the added member %s\n%s", p, messages(i))
		}
	}

	upgrade(t, f)

	if err := f.run(t, true, true, false); err != nil {
		t.Fatalf("uninstall: %v", err)
	}
	for _, p := range f.addedMembers() {
		if _, err := os.Lstat(p); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("uninstall left an added member %s: %v", p, err)
		}
	}
}

// TestComponentAdded_EmptyTreeRoot proves that an empty tree root holds no
// content, so it does not block the upgrade.
func TestComponentAdded_EmptyTreeRoot(t *testing.T) {
	f := newComponentFixture(t)
	if err := f.run(t, false, false, false); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(f.addonTree(), 0o755); err != nil {
		t.Fatal(err)
	}
	i := f.inspect(t, true)
	if i.State != Stale || states(i)["addon"] != Missing {
		t.Fatalf("state = %s, components = %v, want stale with addon missing\n%s", i.State, states(i), messages(i))
	}
	upgrade(t, f)
}

// TestComponentAdded_ContentPresent proves that content at a new component's
// destination keeps the receipt incompatible: the harness prepares no
// operation, so nothing is written and the receipt does not change.
func TestComponentAdded_ContentPresent(t *testing.T) {
	for _, tc := range []struct {
		name, id string
		path     func(componentFixture) string
	}{
		{"tree", "addon", func(f componentFixture) string { return filepath.Join(f.addonTree(), "hand-made.txt") }},
		{"files-desired", "addon-config", func(f componentFixture) string { return f.addonFile("ky-tavily-addon.yaml") }},
		{"files-historical", "addon-config", func(f componentFixture) string { return f.addonFile("ky-tavily-addon-old.yaml") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newComponentFixture(t)
			if err := f.run(t, false, false, false); err != nil {
				t.Fatal(err)
			}
			p := tc.path(f)
			writeFile(t, filepath.Dir(p), filepath.Base(p), []byte("hand-made"))
			before := readBytes(t, f.receipt(t))

			i := f.inspect(t, true)
			got := states(i)
			if i.State != Incompatible || got[tc.id] != Incompatible || got["config"] != Current || got["skills"] != Current {
				t.Fatalf("state = %s, components = %v\n%s", i.State, got, messages(i))
			}
			if !strings.Contains(messages(i), "receipt lacks component with content at its destinations: "+tc.id) || strings.Contains(messages(i), "duplicate") {
				t.Fatalf("finding does not name the present destination\n%s", messages(i))
			}

			// The install verb refuses an incompatible inspection with and
			// without --force; under it, the harness prepares no operation.
			if err := f.run(t, true, false, false); err == nil {
				t.Fatal("install of plan N+1 succeeded over an incompatible receipt")
			}
			if string(readBytes(t, p)) != "hand-made" || !bytes.Equal(before, readBytes(t, f.receipt(t))) {
				t.Fatal("an incompatible receipt authorized a mutation")
			}
			for _, m := range f.addedMembers() {
				if m == p {
					continue
				}
				if _, err := os.Lstat(m); !errors.Is(err, fs.ErrNotExist) {
					t.Fatalf("refused install wrote %s: %v", m, err)
				}
			}
			// The plan that wrote the receipt still reads its install as current.
			assertCurrent(t, f, false)
		})
	}
}

// TestComponentAdded_SymlinkedRoot proves that Begin's preflight reads the
// receipt as inspection does: a path-scope problem at an added component's
// destination makes the receipt incompatible under the lock, so preflight
// must not refuse it first as a path-scope conflict.
func TestComponentAdded_SymlinkedRoot(t *testing.T) {
	f := newComponentFixture(t)
	if err := f.run(t, false, false, false); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), f.addonTree()); err != nil {
		t.Fatal(err)
	}
	s, err := f.target(t, true, true).Begin()
	if err != nil {
		t.Fatalf("Begin() = %v, want lock", err)
	}
	defer func() {
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}()
	i, err := s.Inspect(false)
	if err != nil {
		t.Fatal(err)
	}
	if i.State != Incompatible || states(i)["addon"] != Incompatible || !strings.Contains(messages(i), "symlink") {
		t.Fatalf("state = %s, components = %v\n%s", i.State, states(i), messages(i))
	}
}

// TestComponentReceipt_DistinctMessages proves that duplicate, unknown and
// missing-but-present receipt components are incompatible, each with its own
// message.
func TestComponentReceipt_DistinctMessages(t *testing.T) {
	for _, tc := range []struct {
		name, want, not string
		edit            func(*Receipt)
	}{
		{"duplicate", "duplicate receipt component: config", "receipt lacks component", func(r *Receipt) {
			r.Components = append(r.Components, r.Components[0])
		}},
		{"unknown", "unknown receipt component", "receipt lacks component", func(r *Receipt) {
			extra := r.Components[0]
			extra.ID = "retired-long-ago"
			r.Components = append(r.Components, extra)
		}},
		{"missing-but-present", "receipt lacks component with content at its destinations: config", "duplicate", func(r *Receipt) {
			r.Components = r.Components[1:]
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newComponentFixture(t)
			if err := f.run(t, false, false, false); err != nil {
				t.Fatal(err)
			}
			var r Receipt
			if err := json.Unmarshal(readBytes(t, f.receipt(t)), &r); err != nil {
				t.Fatal(err)
			}
			tc.edit(&r)
			if err := writeJSON(f.receipt(t), r); err != nil {
				t.Fatal(err)
			}
			for _, added := range []bool{false, true} {
				i := f.inspect(t, added)
				if i.State != Incompatible || !strings.Contains(messages(i), tc.want) || strings.Contains(messages(i), tc.not) {
					t.Fatalf("added=%v: state = %s\n%s", added, i.State, messages(i))
				}
			}
		})
	}
}

// TestComponentAdded_Recovery interrupts the upgrade at each durable boundary
// that Apply passes: the pending record, each new member and the receipt
// commit. The destinations of the new components then hold content that the
// old receipt does not name. Recovery must trust the pending record, not read
// those destinations as content that makes the receipt incompatible.
func TestComponentAdded_Recovery(t *testing.T) {
	for _, boundary := range []string{"pending", "member-1", "member-2", "receipt"} {
		t.Run(boundary, func(t *testing.T) {
			f := newComponentFixture(t)
			if err := f.run(t, false, false, false); err != nil {
				t.Fatal(err)
			}
			interruptUpgrade(t, f, boundary)

			i := f.inspect(t, true)
			if !i.Pending || !strings.Contains(messages(i), "refusal.incomplete-operation") {
				t.Fatalf("doctor does not report the pending operation\n%s", messages(i))
			}
			err := f.run(t, true, false, false)
			if err == nil || !strings.Contains(err.Error(), "incomplete operation") || strings.Contains(err.Error(), "receipt lacks component") {
				t.Fatalf("install without --recover: %v", err)
			}
			if err := f.run(t, true, false, true); err != nil {
				t.Fatalf("install --recover: %v", err)
			}
			assertAddedContent(t, f)
			assertCurrent(t, f, true)
		})
	}
}

// interruptUpgrade leaves the durable state that a crash after boundary
// leaves. The harness has no in-process fault seam (internal/cli's recovery
// test builds an instrumented binary), so this records the pending operation
// as Apply does, then performs the first steps of execute in its order.
func interruptUpgrade(t *testing.T, f componentFixture, boundary string) {
	t.Helper()
	target := f.target(t, true, true)
	s, err := target.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}()
	if _, err := s.Inspect(false); err != nil {
		t.Fatal(err)
	}
	if s.op == nil {
		t.Fatal("inspection prepared no operation for plan N+1")
	}
	op := *s.op
	op.New.Version = "v1"
	if err := writeJSON(filepath.Join(target.Dir, pendingName), op); err != nil {
		t.Fatal(err)
	}
	writes := map[string]int{"pending": 0, "member-1": 1, "member-2": 2, "receipt": 2}[boundary]
	for _, m := range op.Members {
		if writes == 0 {
			break
		}
		if m.Before == m.After {
			continue
		}
		c, _ := target.component(m.Component)
		if err := atomicWrite(filepath.Join(c.Root, filepath.FromSlash(m.Path)), c.Output[m.Path], 0o644); err != nil {
			t.Fatal(err)
		}
		writes--
	}
	if boundary == "receipt" {
		if err := writeJSON(f.receipt(t), op.New); err != nil {
			t.Fatal(err)
		}
	}
}
