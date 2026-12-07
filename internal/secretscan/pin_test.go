package secretscan

import (
	"strings"
	"testing"
)

func TestNormalizeVersion(t *testing.T) {
	for _, in := range []string{"8.30.1\n", "v8.30.1", " 8.30.1 "} {
		if got := NormalizeVersion(in); got != "8.30.1" {
			t.Errorf("NormalizeVersion(%q) = %q, want 8.30.1", in, got)
		}
	}
}

func TestCheckVersion(t *testing.T) {
	if err := CheckVersion("8.30.1"); err != nil {
		t.Errorf("CheckVersion(8.30.1) = %v, want nil", err)
	}
	for _, in := range []string{"8.30.0", ""} {
		err := CheckVersion(in)
		if err == nil {
			t.Fatalf("CheckVersion(%q) = nil, want an error", in)
		}
		for _, want := range []string{"8.30.1", "https://github.com/gitleaks/gitleaks#installing"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("CheckVersion(%q) error %q lacks %q", in, err, want)
			}
		}
	}
}
