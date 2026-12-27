//go:build unix

package cli

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/sensitiverefs"
)

// srRealGitleaks skips without gitleaks, unless LIGHTHOUSE_REQUIRE_GITLEAKS is set: then it fails.
func srRealGitleaks(t *testing.T) sensitiverefs.Deps {
	t.Helper()
	if _, err := exec.LookPath("gitleaks"); err != nil {
		if os.Getenv("LIGHTHOUSE_REQUIRE_GITLEAKS") != "" {
			t.Fatal("gitleaks is not installed but LIGHTHOUSE_REQUIRE_GITLEAKS is set")
		}
		t.Skip("gitleaks is not installed")
	}
	return sensitiverefs.DefaultDeps()
}

func TestCheck_ExampleValueExit0(t *testing.T) {
	deps := srRealGitleaks(t)
	e := newSREnv(t, map[string]string{srNetFile: "intro\nserver at 192.0.2.10\n"})
	e.list(t, "client: "+srName+"\n")

	code, out, errOut := runSR(t, deps, "check")

	wantSR(t, code, out, errOut, 0, "")
	if errOut != "" {
		t.Errorf("stderr %q; want nothing", errOut)
	}
}

func TestCheck_HomePathExit1(t *testing.T) {
	deps := srRealGitleaks(t)
	e := newSREnv(t, map[string]string{"docs/setup.md": "intro\nclone into /home/somebody/src\n"})
	e.list(t, "client: "+srName+"\n")

	code, out, errOut := runSR(t, deps, "check")

	wantSR(t, code, out, errOut, 1, "docs/setup.md:2: home-path\n")
	if strings.Contains(out+errOut, "somebody") {
		t.Errorf("output holds the value: %q %q", out, errOut)
	}
}

func TestCheck_RealPatternExit1(t *testing.T) {
	deps := srRealGitleaks(t)
	e := newSREnv(t, map[string]string{srNetFile: "intro\nserver at 10.20.30.40\n"})
	e.list(t, "client: "+srName+"\n")

	code, out, errOut := runSR(t, deps, "check")

	wantSR(t, code, out, errOut, 1, "docs/net.md:2: ipv4\n")
	if strings.Contains(out+errOut, "10.20.30.40") {
		t.Errorf("output holds the value: %q %q", out, errOut)
	}
}
