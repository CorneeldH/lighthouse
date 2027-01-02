package repopins

import (
	"strings"
	"testing"
)

// A production change that fails this test: putting `go/bin/lighthouse` back in a unit, the
// plist or a guide, so the docs name two directories for the one binary again.
func TestNoGoBinBinaryInDocsOrUnits(t *testing.T) {
	files := [][]string{
		{"deploy", "systemd", "lighthouse.service"},
		{"deploy", "systemd", "lighthouse-upgrade.service"},
		{"deploy", "systemd", "lighthouse-tick.service"},
		{"deploy", "launchd", "com.lighthouse.serve.plist"},
		{"docs", "install.md"},
		{"docs", "triage.md"},
		{"docs", "secret-scan.md"},
		{"docs", "site", "install.html"},
		{"docs", "getting-started.md"},
	}
	for _, f := range files {
		if strings.Contains(read(t, f...), "go/bin/lighthouse") {
			t.Errorf("%s still names go/bin/lighthouse; the binary lives in ~/.local/bin", strings.Join(f, "/"))
		}
	}
}

// A production change that fails this test: pointing the upgrade unit's ExecStart or
// ReadWritePaths at another directory, so the unit cannot write the binary it runs.
func TestUpgradeUnitWritesWhereItRuns(t *testing.T) {
	unit := read(t, "deploy", "systemd", "lighthouse-upgrade.service")
	for _, want := range []string{
		"ExecStart=%h/.local/bin/lighthouse self-update",
		"ReadWritePaths=%h/.local/bin",
	} {
		if !strings.Contains(unit, want) {
			t.Errorf("lighthouse-upgrade.service lacks %q", want)
		}
	}
}

// A production change that fails this test: dropping from the serve unit the PATH that finds
// claude or the writable temporary directory, so a backlog judgment that serve starts (#439)
// cannot run its judge under the hardening; or opening ~/.claude for writing, which the unit
// leaves to the operator.
func TestServeUnitCanRunTheJudge(t *testing.T) {
	unit := read(t, "deploy", "systemd", "lighthouse.service")
	for _, want := range []string{
		"Environment=PATH=%h/.local/bin:",
		"RuntimeDirectory=lighthouse",
		"Environment=TMPDIR=%t/lighthouse",
	} {
		if !strings.Contains(unit, want) {
			t.Errorf("lighthouse.service lacks %q", want)
		}
	}
	for _, line := range strings.Split(unit, "\n") {
		if strings.HasPrefix(line, "ReadWritePaths=") && strings.Contains(line, ".claude") {
			t.Errorf("lighthouse.service makes ~/.claude writable: %s", line)
		}
	}
}

// A production change that fails this test: dropping the note that `go install` writes to
// GOPATH/bin, or the GOBIN that puts it in the one directory.
func TestInstallNamesGoInstallDirSeparately(t *testing.T) {
	text := section(t, read(t, "docs", "install.md"), "Install with Go")
	for _, want := range []string{"$(go env GOPATH)/bin", "GOBIN=~/.local/bin"} {
		if !strings.Contains(text, want) {
			t.Errorf("'Install with Go' lacks %q", want)
		}
	}
}

// A production change that fails this test: removing the step for a reader whose binary is
// still in ~/go/bin, or who fetched a unit from an older tag.
func TestInstallSaysWhatAnOldGoBinUserDoes(t *testing.T) {
	text := section(t, read(t, "docs", "install.md"), "Run it as a user service")
	for _, want := range []string{"~/go/bin", "~/.local/bin"} {
		if !strings.Contains(text, want) {
			t.Errorf("'Run it as a user service' lacks %q", want)
		}
	}
}
