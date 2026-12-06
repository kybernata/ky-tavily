package cli_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Instrument a build-only overlay, never production source or operator env.
// Failures after actual durable mutations exercise the public recovery verbs
// against this app's real targets, not a generic upstream stand-in.
func recoveryBinary(t *testing.T) string {
	t.Helper()
	path, err := filepath.Abs("../harness/operation.go")
	if err != nil {
		t.Fatal(err)
	}
	text := read(t, path)
	for _, hook := range []struct{ anchor, name string }{
		{"\tif err := t.execute(op); err != nil {", "pending"},
		{"\t\t} else if err := removeFile(p); err != nil {", "write"},
		{"\t// Verify the full boundary", "members"},
		{"\t} else {\n\t\tif err := removeFile(filepath.Join(t.Dir, manifest.StampFileName));", "receipt"},
		{"\t\tfor _, c := range t.Components {\n\t\t\tif c.Kind == Tree {", "removed"},
	} {
		if strings.Count(text, hook.anchor) != 1 {
			t.Fatalf("ambiguous instrumentation %s", hook.name)
		}
		failure := "errors.New(\"injected durable boundary\")"
		if hook.name == "pending" {
			failure = "incomplete(p, " + failure + ")"
		}
		text = strings.Replace(text, hook.anchor, "\tif os.Getenv(\"BDS296_TEST_FAILURE\") == \""+hook.name+"\" { return "+failure+" }\n"+hook.anchor, 1)
	}
	dir := t.TempDir()
	modified := filepath.Join(dir, "operation.go")
	write(t, modified, text)
	data, err := json.Marshal(map[string]any{"Replace": map[string]string{path: modified}})
	if err != nil {
		t.Fatal(err)
	}
	overlay := filepath.Join(dir, "overlay.json")
	write(t, overlay, string(data))
	bin := filepath.Join(dir, "ky-tavily")
	cmd := exec.Command("go", "build", "-overlay", overlay, "-o", bin, "../../cmd/ky-tavily")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("overlay build: %v\n%s", err, out)
	}
	return bin
}

func TestInterruptedKyPiRecovery(t *testing.T) {
	bin := recoveryBinary(t)
	for _, target := range []string{"ky", "pi"} {
		for _, phase := range []string{"pending", "write", "members", "receipt"} {
			t.Run(target+"/install/"+phase, func(t *testing.T) {
				root := t.TempDir()
				run := func(extra []string, args ...string) result { return runBinary(t, bin, root, extra, args...) }
				expect(t, run([]string{"BDS296_TEST_FAILURE=" + phase}, "install", target), 3, "incomplete")
				expect(t, run(nil, "doctor", "--json"), 1, "incomplete-operation")
				expect(t, run(nil, "install", target, "--force"), 3, "pending install/uninstall")
				expect(t, run(nil, "uninstall", target, "--recover"), 3, "pending install")
				expect(t, run(nil, "install", target, "--recover"), 0, "installed")
				expect(t, run(nil, "install", target), 0, "current")
				expect(t, run(nil, "uninstall", target), 0, "uninstalled")
			})
		}
		for _, phase := range []string{"pending", "members", "removed"} {
			t.Run(target+"/uninstall/"+phase, func(t *testing.T) {
				root := t.TempDir()
				run := func(extra []string, args ...string) result { return runBinary(t, bin, root, extra, args...) }
				expect(t, run(nil, "install", target), 0, "installed")
				expect(t, run([]string{"BDS296_TEST_FAILURE=" + phase}, "uninstall", target), 3, "incomplete")
				expect(t, run(nil, "uninstall", target, "--recover"), 0, "uninstalled")
				if _, err := os.Stat(skill(root, target)); !os.IsNotExist(err) {
					t.Fatal("owned output survived", err)
				}
			})
		}
		root := t.TempDir()
		expect(t, runBinary(t, bin, root, []string{"BDS296_TEST_FAILURE=write"}, "install", target), 3, "incomplete")
		// Edit the path known to have been written before the injected failure.
		p := skill(root, target)
		if target == "ky" {
			p = filepath.Join(root, "config/ky/config.d/ky-tavily.yaml")
		}
		write(t, p, "intervening operator edit")
		expect(t, runBinary(t, bin, root, nil, "install", target, "--recover", "--force"), 3, "neither recorded")
		if read(t, p) != "intervening operator edit" {
			t.Fatal("recovery erased edit")
		}
	}
}
