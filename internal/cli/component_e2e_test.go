package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// dropReceiptComponent rewrites target's receipt without component id, as a
// receipt from a release before that component was added would read (T45).
func dropReceiptComponent(t *testing.T, root, target, id string) string {
	t.Helper()
	var r map[string]any
	if err := json.Unmarshal([]byte(read(t, receipt(root, target))), &r); err != nil {
		t.Fatal(err)
	}
	var kept []any
	for _, c := range r["components"].([]any) {
		if c.(map[string]any)["id"] != id {
			kept = append(kept, c)
		}
	}
	r["components"] = kept
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	write(t, receipt(root, target), string(b))
	return string(b)
}

// TestReceiptLacksComponent drives T45 through the binary with Ky's real
// plan: a receipt without the skills component upgrades when the skill tree
// is absent, and stays incompatible, even with --force, when it holds content.
func TestReceiptLacksComponent(t *testing.T) {
	t.Run("absent destination", func(t *testing.T) {
		root := t.TempDir()
		expect(t, run(t, root, "install", "ky"), 0, "installed")
		dropReceiptComponent(t, root, "ky", "skills")
		if err := os.RemoveAll(filepath.Dir(filepath.Dir(skill(root, "ky")))); err != nil {
			t.Fatal(err)
		}
		state(t, root, "ky", "stale")
		expect(t, run(t, root, "doctor"), 0, "desired versus receipt: added")
		expect(t, run(t, root, "install", "ky"), 0, "installed")
		state(t, root, "ky", "current")
		if _, err := os.Stat(skill(root, "ky")); err != nil {
			t.Fatal("install did not write the added component", err)
		}
	})
	t.Run("content at destination", func(t *testing.T) {
		root := t.TempDir()
		expect(t, run(t, root, "install", "ky"), 0, "installed")
		body := read(t, skill(root, "ky"))
		text := dropReceiptComponent(t, root, "ky", "skills")
		state(t, root, "ky", "incompatible")
		expect(t, run(t, root, "doctor"), 1, "receipt lacks component with content at its destinations: skills")
		expect(t, run(t, root, "install", "ky"), 3, "receipt lacks component")
		expect(t, run(t, root, "install", "ky", "--force"), 3, "--force cannot authorize")
		expect(t, run(t, root, "uninstall", "ky"), 3, "receipt lacks component")
		if read(t, receipt(root, "ky")) != text || read(t, skill(root, "ky")) != body {
			t.Fatal("a refused run changed the receipt or the skill")
		}
	})
}
