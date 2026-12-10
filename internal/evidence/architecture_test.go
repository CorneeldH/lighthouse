package evidence

import "testing"

func lhArch(args ...string) []string {
	return append([]string{"lighthouse", "architecture", "affected"}, args...)
}

func TestCheckLighthouseArchitectureAffected(t *testing.T) {
	for _, args := range [][]string{
		lhArch(),
		lhArch("--commit", "abc123"),
		lhArch("--commit=abc123"),
		lhArch("--except", "cli"),
		lhArch("--except", "cli", "--except", "evidence"),
		lhArch("--commit", "abc123", "--except", "cli", "--except", "evidence"),
	} {
		if got := Check(args, "tests"); got != "" {
			t.Errorf("Check(%q) = %q, want allowed", args, got)
		}
	}
}

func TestCheckLighthouseArchitectureAffectedDenies(t *testing.T) {
	got := Check(lhArch("--bogus"), "tests")
	if got != "option `--bogus` is not in the allowlist" {
		t.Errorf("--bogus: got %q", got)
	}
	for _, args := range [][]string{
		lhArch("extra"),
		lhArch("--commit"),
		lhArch("--except"),
		lhArch("--"),
		{"lighthouse", "architecture"},
		{"lighthouse", "architecture", "check"},
		{"lighthouse", "architecture", "affected", "-C", "x"},
	} {
		if got := Check(args, "tests"); got == "" {
			t.Errorf("Check(%q) allowed", args)
		}
	}
}
