package harness

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kybernata/ky-tavily/internal/kytavilyerr"
	"github.com/kybernata/ky-tavily/internal/manifest"
)

// TestBegin_Preflight pins which path-scope conflicts Begin refuses before it
// creates the state directory and lock: exactly those locked inspection would
// return, and in the same order. Anything else is left to inspection.
func TestBegin_Preflight(t *testing.T) {
	state := filepath.Join("state", "ky-tavily", "install", "x")
	out := map[string][]byte{"a.yaml": []byte("a")}
	symlink := func(t *testing.T, dir, rel string) {
		t.Helper()
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(t.TempDir(), p); err != nil {
			t.Fatal(err)
		}
	}
	file := func(rel, data string) func(*testing.T, string) {
		return func(t *testing.T, dir string) { writeFile(t, dir, rel, []byte(data)) }
	}
	tree := func(rel string) func(string) []Component {
		return func(dir string) []Component {
			return []Component{{ID: "t", Kind: Tree, Root: filepath.Join(dir, rel)}}
		}
	}
	// A name too long to stat is an I/O error, not a path-scope conflict.
	tooLong := strings.Repeat("n", 300)
	cases := []struct {
		name   string
		setup  []func(t *testing.T, dir string)
		plan   func(dir string) []Component
		refuse string // "" means Begin takes the lock
	}{
		{
			name:  "files root not a directory, with output",
			setup: []func(*testing.T, string){file("files", "x")},
			plan: func(dir string) []Component {
				return []Component{{ID: "c", Kind: Files, Root: filepath.Join(dir, "files"), Allowed: []string{"a.yaml"}, Output: out}}
			},
			refuse: "files",
		},
		{
			// Without output or receipt, inspection checks only the root.
			name:  "files root not a directory, no output or receipt",
			setup: []func(*testing.T, string){file("files", "x")},
			plan: func(dir string) []Component {
				return []Component{{ID: "c", Kind: Files, Root: filepath.Join(dir, "files"), Allowed: []string{"a.yaml"}}}
			},
		},
		{
			name:   "tree root ancestor symlink",
			setup:  []func(*testing.T, string){func(t *testing.T, dir string) { symlink(t, dir, "link") }},
			plan:   tree(filepath.Join("link", "tree")),
			refuse: "link",
		},
		{
			name:   "tree root not a directory",
			setup:  []func(*testing.T, string){file("tree", "x")},
			plan:   tree("tree"),
			refuse: "tree",
		},
		{
			name:  "first conflicting component in plan order",
			setup: []func(*testing.T, string){file("one", "x"), file("two", "x")},
			plan: func(dir string) []Component {
				return []Component{
					{ID: "ok", Kind: Tree, Root: filepath.Join(dir, "ok")},
					{ID: "two", Kind: Tree, Root: filepath.Join(dir, "two", "tree")},
					{ID: "one", Kind: Tree, Root: filepath.Join(dir, "one", "tree")},
				}
			},
			refuse: "two",
		},
		{
			// Inspection returns a later component's I/O error before an
			// earlier component's conflict.
			name:  "component I/O error after a conflict",
			setup: []func(*testing.T, string){file("tree", "x")},
			plan: func(dir string) []Component {
				return []Component{
					{ID: "t", Kind: Tree, Root: filepath.Join(dir, "tree")},
					{ID: "long", Kind: Tree, Root: filepath.Join(dir, tooLong)},
				}
			},
		},
		{
			// An invalid receipt is an incompatible refusal under the lock.
			name:  "undecodable receipt",
			setup: []func(*testing.T, string){file("tree", "x"), file(filepath.Join(state, manifest.StampFileName), "{")},
			plan:  tree("tree"),
		},
		{
			// Its binding errors are path-scope errors, yet still incompatible.
			name: "receipt with an unknown component",
			setup: []func(*testing.T, string){
				file("tree", "x"),
				file(filepath.Join(state, manifest.StampFileName), `{"format":1,"tool":"ky-tavily","target":"x","components":[{"id":"bogus","kind":"tree","root":"/bogus","files":{}}]}`),
			},
			plan: tree("tree"),
		},
		{
			// Inspection reads the pending record before any component.
			name: "pending record symlink",
			setup: []func(*testing.T, string){
				file("tree", "x"),
				func(t *testing.T, dir string) { symlink(t, dir, filepath.Join(state, pendingName)) },
			},
			plan:   tree("tree"),
			refuse: filepath.Join(state, pendingName),
		},
		{
			name: "pending record symlink, undecodable receipt",
			setup: []func(*testing.T, string){
				file(filepath.Join(state, manifest.StampFileName), "{"),
				func(t *testing.T, dir string) { symlink(t, dir, filepath.Join(state, pendingName)) },
			},
			plan:   tree("tree"),
			refuse: filepath.Join(state, pendingName),
		},
		{
			// An undecodable pending record is pending work, so inspection
			// still reaches the components.
			name:   "undecodable pending record",
			setup:  []func(*testing.T, string){file("tree", "x"), file(filepath.Join(state, pendingName), "{")},
			plan:   tree("tree"),
			refuse: "tree",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "state"))
			for _, setup := range c.setup {
				setup(t, dir)
			}
			target, err := NewTarget("x", c.plan(dir))
			if err != nil {
				t.Fatal(err)
			}
			_, dirErr := os.Lstat(target.Dir)
			s, err := target.Begin()
			if c.refuse == "" {
				if err != nil {
					t.Fatalf("Begin() = %v, want lock", err)
				}
				if err := s.Close(); err != nil {
					t.Fatal(err)
				}
				return
			}
			var e *kytavilyerr.Error
			if !errors.As(err, &e) || e.Code != "refusal.path-scope-conflict" || !strings.Contains(e.Message, `"`+filepath.Join(dir, c.refuse)+`"`) {
				t.Fatalf("Begin() = %v, want path-scope conflict at %q", err, c.refuse)
			}
			if _, err := os.Lstat(filepath.Join(target.Dir, "lock")); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("lock exists after refusal: %v", err)
			}
			if _, err := os.Lstat(target.Dir); errors.Is(dirErr, fs.ErrNotExist) && !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("state directory created by refusal: %v", err)
			}
		})
	}
}
