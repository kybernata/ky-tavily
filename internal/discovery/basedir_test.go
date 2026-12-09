package discovery

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ky-tavily writes below the resolved config base. A config_d that names the
// same folder through the symlink or resolved is not a mismatch; another
// folder still is, and the finding names the resolved folder.
func TestConfigDirMismatchThroughSymlinkedBase(t *testing.T) {
	root := roots(t)
	realDir, link := filepath.Join(root, "realcfg"), filepath.Join(root, "cfglink")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realDir, link); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", link)
	res := Result{Observations: []Observation{
		{Source: "registry", Name: "viasymlink", ConfigD: link + "/viasymlink/config.d"},
		{Source: "registry", Name: "resolved", ConfigD: realDir + "/resolved/config.d"},
		{Source: "registry", Name: "moved", ConfigD: root + "/elsewhere/moved/config.d"},
	}}
	var mismatch []string
	for _, f := range Findings(res, map[string]bool{"viasymlink": true, "resolved": true, "moved": true}) {
		if f.Code == CodeConfigDirMatch {
			mismatch = append(mismatch, f.Message)
		}
	}
	if len(mismatch) != 1 || !strings.Contains(mismatch[0], `"moved"`) || !strings.Contains(mismatch[0], "("+realDir+"/moved/config.d)") {
		t.Fatalf("mismatch findings: %v", mismatch)
	}
}
