package cli

import (
	"strings"

	"github.com/CorneeldH/lighthouse/internal/pins"
)

// minorOf parses v (a leading `v` is allowed) and keeps only major.minor:
// patch is zero, prerelease and build are dropped.
func minorOf(v string) (pins.Version, error) {
	p, err := pins.ParseVersion(strings.TrimPrefix(v, "v"))
	if err != nil {
		return pins.Version{}, err
	}
	return pins.Version{Major: p.Major, Minor: p.Minor}, nil
}

// packBehind reports whether the installed pack (manifestVersion) is a minor or major
// behind the binary. A `dev` version on either side is never behind.
func packBehind(manifestVersion, binaryVersion string) (bool, error) {
	if manifestVersion == "dev" || binaryVersion == "dev" {
		return false, nil
	}
	m, err := minorOf(manifestVersion)
	if err != nil {
		return false, err
	}
	b, err := minorOf(binaryVersion)
	if err != nil {
		return false, err
	}
	return b.Compare(m) > 0, nil
}
