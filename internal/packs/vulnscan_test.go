package packs

import (
	"io/fs"
	"reflect"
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
	want := map[string][]string{"go": {"go.mod"}, "node": nodeLocks, "expo": nodeLocks, "python": nil}
	for _, name := range []string{"go", "python", "node", "expo"} {
		t.Run(name, func(t *testing.T) {
			p := loadShipped(t, name)
			if p.VulnScan == nil || len(p.VulnScan.Lockfiles) == 0 {
				t.Fatalf("VulnScan = %+v, want a declaration with lockfiles", p.VulnScan)
			}
			if w := want[name]; w != nil && !reflect.DeepEqual(p.VulnScan.Lockfiles, w) {
				t.Errorf("Lockfiles = %v, want %v", p.VulnScan.Lockfiles, w)
			}
		})
	}
}

func TestVulnScanDeclRejectsUnknownKey(t *testing.T) {
	_, err := Load(fstest.MapFS{"vuln-scan.toml": {Data: []byte("lockfile = [\"go.mod\"]\n")}}, "x", "dev")
	if err == nil || !strings.Contains(err.Error(), "vuln-scan.toml") {
		t.Errorf("err = %v, want an error naming vuln-scan.toml", err)
	}
}

func TestVulnScanDeclRejectsEmptyLockfiles(t *testing.T) {
	_, err := Load(fstest.MapFS{"vuln-scan.toml": {Data: []byte("triggers = [\"a\"]\n")}}, "x", "dev")
	if err == nil || !strings.Contains(err.Error(), "vuln-scan.toml") {
		t.Errorf("err = %v, want an error naming vuln-scan.toml", err)
	}
}

func TestLanguagePacksRequireOSVScanner(t *testing.T) {
	for _, name := range []string{"go", "python", "node", "expo"} {
		t.Run(name, func(t *testing.T) {
			for _, r := range loadShipped(t, name).Requires {
				if r.Tool == "osv-scanner" && r.Forge == "" && slices.Equal(r.NeededBy, []string{"vuln-scan"}) {
					return
				}
			}
			t.Errorf("Requires = %+v, want osv-scanner needed by vuln-scan", loadShipped(t, name).Requires)
		})
	}
}
