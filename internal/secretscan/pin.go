// Package secretscan holds the pre-push secret scan of pack/core: the gitleaks pin and what runs around it.
package secretscan

import (
	"fmt"
	"strings"
)

// GitleaksVersion is the one gitleaks release the scan accepts. The sha256 of the archive stays in ci.yml only;
// TestGitleaksPinMatchesCI keeps the two versions equal.
const GitleaksVersion = "8.30.1"

// NormalizeVersion trims whitespace and one leading "v" from the output of `gitleaks version`.
func NormalizeVersion(out string) string {
	return strings.TrimPrefix(strings.TrimSpace(out), "v")
}

// CheckVersion returns nil when out names the pinned version, otherwise an error that names the pin and where to
// install it.
func CheckVersion(out string) error {
	got := NormalizeVersion(out)
	if got == GitleaksVersion {
		return nil
	}
	return fmt.Errorf("gitleaks %q found, %s is pinned; install it from https://github.com/gitleaks/gitleaks#installing", got, GitleaksVersion)
}
