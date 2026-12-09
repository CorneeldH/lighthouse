package vulnscan

import (
	"strings"
	"testing"
)

// realVersionOutput is the exact output of `osv-scanner --version` of the pinned release (v2.7.1).
const realVersionOutput = `osv-scanner version: 2.7.1
osv-scalibr version: 0.5.3
commit: 02f96a40691c2d155fdda799af436e111231e365
built at: 2026-11-09T03:39:40Z
`

func TestNormalizeVersionReadsRealOutput(t *testing.T) {
	if got := NormalizeVersion(realVersionOutput); got != OSVScannerVersion {
		t.Errorf("NormalizeVersion(real output) = %q, want %q", got, OSVScannerVersion)
	}
}

func TestCheckVersionAcceptsThePin(t *testing.T) {
	if err := CheckVersion(realVersionOutput); err != nil {
		t.Errorf("CheckVersion(real output) = %v, want nil", err)
	}
}

func TestCheckVersionRejectsAnother(t *testing.T) {
	other := strings.Replace(realVersionOutput, "osv-scanner version: 2.7.1", "osv-scanner version: 2.7.0", 1)
	for _, in := range []string{other, "", "garbage"} {
		err := CheckVersion(in)
		if err == nil {
			t.Fatalf("CheckVersion(%q) = nil, want an error", in)
		}
		for _, want := range []string{OSVScannerVersion, InstallURL} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("CheckVersion(%q) error %q lacks %q", in, err, want)
			}
		}
	}
}
