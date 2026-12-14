package version

import "runtime/debug"

// VCSInfo is the version-control state the binary was built from, as the Go
// toolchain stamps it into the build info (vcs.revision and vcs.modified).
// The zero value means the build carried no such information.
type VCSInfo struct {
	Revision string
	Modified bool
}

// VCS returns the version-control state of the running binary.
func VCS() VCSInfo {
	return vcsFrom(debug.ReadBuildInfo())
}

// Released reports whether the binary carries a release tag rather than "dev".
func Released() bool {
	return String() != "dev"
}

func vcsFrom(info *debug.BuildInfo, ok bool) VCSInfo {
	if !ok {
		return VCSInfo{}
	}
	var v VCSInfo
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			v.Revision = s.Value
		case "vcs.modified":
			v.Modified = s.Value == "true"
		}
	}
	return v
}
