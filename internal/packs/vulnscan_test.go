package packs

import (
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/CorneeldH/lighthouse/pack"
)

func loadShipped(t *testing.T, name string) Pack {
	t.Helper()
	sub, err := fs.Sub(pack.Files, name)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Load(sub, name, "dev")
	if err != nil {
		t.Fatalf("Load %s: %v", name, err)
	}
	return p
}

func TestShippedLanguagePacksDeclareVulnScan(t *testing.T) {
	nodeLocks := []string{"package-lock.json", "pnpm-lock.yaml", "yarn.lock", "bun.lock"}
	want := map[string]VulnScanDecl{
		"go": {Lockfiles: []string{"go.mod"}, Triggers: []string{}},
		"python": {
			Lockfiles: []string{"uv.lock", "poetry.lock", "pylock.toml", "pdm.lock", "Pipfile.lock", "requirements*.txt"},
			Triggers:  []string{"pyproject.toml"},
		},
		"node": {Lockfiles: nodeLocks, Triggers: []string{"package.json"}},
		"expo": {Lockfiles: nodeLocks, Triggers: []string{"package.json"}},
	}
	for _, name := range []string{"go", "python", "node", "expo"} {
		t.Run(name, func(t *testing.T) {
			p := loadShipped(t, name)
			if p.VulnScan == nil {
				t.Fatal("VulnScan = nil, want a declaration")
			}
			w := want[name]
			if !slices.Equal(p.VulnScan.Lockfiles, w.Lockfiles) || !slices.Equal(p.VulnScan.Triggers, w.Triggers) {
				t.Errorf("VulnScan = %+v, want %+v", *p.VulnScan, w)
			}
		})
	}
}

func TestVulnScanDeclRejectsUnknownKey(t *testing.T) {
	data := "lockfiles = [\"go.mod\"]\ntrigger = [\"x\"]\n"
	_, err := Load(fstest.MapFS{"vuln-scan.toml": {Data: []byte(data)}}, "x", "dev")
	if err == nil || !strings.Contains(err.Error(), "vuln-scan.toml") || !strings.Contains(err.Error(), "trigger") {
		t.Errorf("err = %v, want an error naming vuln-scan.toml and the key trigger", err)
	}
}

func TestVulnScanDeclRejectsEmptyLockfiles(t *testing.T) {
	_, err := Load(fstest.MapFS{"vuln-scan.toml": {Data: []byte("triggers = [\"a\"]\n")}}, "x", "dev")
	if err == nil || !strings.Contains(err.Error(), "vuln-scan.toml") || !strings.Contains(err.Error(), "lockfiles is empty") {
		t.Errorf("err = %v, want an error naming vuln-scan.toml and an empty lockfiles", err)
	}
}

func TestLanguagePacksRequireOSVScanner(t *testing.T) {
	for _, name := range []string{"go", "python", "node", "expo"} {
		t.Run(name, func(t *testing.T) {
			p := loadShipped(t, name)
			for _, r := range p.Requires {
				if r.Tool == "osv-scanner" && r.Forge == "" && slices.Equal(r.NeededBy, []string{"vuln-scan"}) {
					return
				}
			}
			t.Errorf("Requires = %+v, want osv-scanner needed by vuln-scan", p.Requires)
		})
	}
}
