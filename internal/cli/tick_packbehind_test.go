package cli

import "testing"

func TestPackBehind(t *testing.T) {
	// A stub that always returns false, nil fails the true rows and the error row;
	// an always-true implementation fails the false rows.
	tests := []struct {
		manifest, binary string
		behind           bool
		wantErr          bool
	}{
		{"v0.9.0", "v0.22.0", true, false},
		{"v0.22.0", "v0.22.0", false, false},
		{"v0.22.0", "v0.22.3", false, false},
		{"v0.22.0", "v0.23.0-rc.1", true, false},
		{"dev", "v0.22.0", false, false},
		{"v0.22.0", "dev", false, false},
		{"v0.23.0", "v0.22.0", false, false},
		{"v0.9.0", "v1.0.0", true, false},
		{"nonsense", "v0.22.0", false, true},
	}
	for _, tc := range tests {
		t.Run(tc.manifest+"_"+tc.binary, func(t *testing.T) {
			got, err := packBehind(tc.manifest, tc.binary)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if got != tc.behind {
				t.Errorf("packBehind(%q, %q) = %v, want %v", tc.manifest, tc.binary, got, tc.behind)
			}
		})
	}
}
