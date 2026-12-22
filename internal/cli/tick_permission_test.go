package cli

import (
	"testing"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
)

// A profile with bypass gives bypassPermissions; a profile without one and an unknown one give auto.
func TestPermissionModeOf(t *testing.T) {
	cfg := hostconfig.Dispatch{Profiles: map[string]hostconfig.Profile{
		"software": {PermissionMode: hostconfig.PermissionBypass},
		"writing":  {},
	}}
	mode := permissionModeOf(cfg)
	for profile, want := range map[string]string{
		"software": hostconfig.PermissionBypass, "writing": "", "unknown": "",
	} {
		if got := mode(profile); got != want {
			t.Errorf("permissionModeOf(%q) = %q, want %q", profile, got, want)
		}
	}
}
