package version

import (
	"runtime/debug"
	"testing"
)

func TestVCSFrom(t *testing.T) {
	setting := func(kv ...string) *debug.BuildInfo {
		info := &debug.BuildInfo{}
		for i := 0; i+1 < len(kv); i += 2 {
			info.Settings = append(info.Settings, debug.BuildSetting{Key: kv[i], Value: kv[i+1]})
		}
		return info
	}
	for name, tc := range map[string]struct {
		info *debug.BuildInfo
		ok   bool
		want VCSInfo
	}{
		"revision and clean": {
			info: setting("vcs.revision", "abc", "vcs.modified", "false"),
			ok:   true,
			want: VCSInfo{Revision: "abc", Modified: false},
		},
		"revision and modified": {
			info: setting("vcs.revision", "abc", "vcs.modified", "true"),
			ok:   true,
			want: VCSInfo{Revision: "abc", Modified: true},
		},
		"no build info": {
			info: setting("vcs.revision", "abc", "vcs.modified", "false"),
			ok:   false,
			want: VCSInfo{},
		},
		"no vcs settings": {
			info: setting("-tags", "netgo"),
			ok:   true,
			want: VCSInfo{},
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got := vcsFrom(tc.info, tc.ok); got != tc.want {
				t.Errorf("vcsFrom() = %+v, want %+v", got, tc.want)
			}
		})
	}
}
