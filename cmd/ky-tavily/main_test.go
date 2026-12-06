package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOfflineAndProjectionCLI(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	t.Setenv("TAVILY_API_KEY", "")
	call := func(args ...string) (string, error) {
		var out, stderr bytes.Buffer
		err := run(context.Background(), args, &out, &stderr)
		return out.String(), err
	}
	for _, args := range [][]string{{"help"}, {"version"}, {"search", "--help"}, {"mcp", "--help"}} {
		if _, err := call(args...); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "config")); !os.IsNotExist(err) {
		t.Fatal("offline command created configuration")
	}
	if _, err := call("search", "--query", "public"); err == nil || !strings.Contains(err.Error(), "missing TAVILY_API_KEY") {
		t.Fatal(err)
	}
	if _, err := call("search", "--access-mode", "keyless", "--query", "public", "--max-results", "21"); err == nil {
		t.Fatal("invalid vendor parameter accepted")
	}
	if _, err := call("install", "unknown"); err == nil {
		t.Fatal("unknown target accepted")
	}
	if out, err := call("install"); err != nil || !strings.Contains(out, "not detected") {
		t.Fatal(out, err)
	}
	if err := os.MkdirAll(filepath.Join(root, "home", ".pi"), 0755); err != nil {
		t.Fatal(err)
	}
	if out, err := call("install", "--access-mode", "keyless"); err != nil || !strings.Contains(out, "pi: installed") || !strings.Contains(out, "ky: not detected") {
		t.Fatal(out, err)
	}
	if out, err := call("install", "ky", "--access-mode", "keyless"); err != nil || !strings.Contains(out, "ky: installed") {
		t.Fatal(out, err)
	}
	if out, err := call("doctor", "ky", "--access-mode", "keyless"); err != nil || !strings.Contains(out, "current") {
		t.Fatal(out, err)
	}
	if _, err := call("uninstall", "pi"); err != nil {
		t.Fatal(err)
	}
	if _, err := call("uninstall", "ky"); err != nil {
		t.Fatal(err)
	}
}
