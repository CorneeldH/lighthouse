// Package vulnscan holds the vulnerable-dependency scan: the osv-scanner pin and what runs around it.
package vulnscan

import (
	"fmt"
	"strings"
)

// OSVScannerVersion is the one osv-scanner release the scan accepts, the one place of the pin. Chosen
// 2026-12-08 as release v2.7.1. License: Apache-2.0, read in the LICENSE of that tag
// (https://raw.githubusercontent.com/google/osv-scanner/v2.7.1/LICENSE); Apache-2.0 is compatible with the
// license of lighthouse, since lighthouse only runs the binary and does not link it.
const OSVScannerVersion = "2.7.1"

// InstallURL is where the user installs osv-scanner.
const InstallURL = "https://google.github.io/osv-scanner/installation/"

const versionPrefix = "osv-scanner version:"

// NormalizeVersion returns the version from the output of `osv-scanner --version`: the text after
// "osv-scanner version:" on its first line, without whitespace or a leading "v". Output without that line is
// trimmed and returned as is.
func NormalizeVersion(out string) string {
	for _, line := range strings.Split(out, "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), versionPrefix); ok {
			return strings.TrimPrefix(strings.TrimSpace(rest), "v")
		}
	}
	return strings.TrimPrefix(strings.TrimSpace(out), "v")
}

// CheckVersion returns nil when out names the pinned version, otherwise an error that names the pin and where
// to install it.
func CheckVersion(out string) error {
	got := NormalizeVersion(out)
	if got == OSVScannerVersion {
		return nil
	}
	return fmt.Errorf("osv-scanner %q found, %s is pinned; install it from %s", got, OSVScannerVersion, InstallURL)
}
