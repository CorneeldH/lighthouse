package meminfo

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPressureFullAvg60(t *testing.T) {
	cases := []struct {
		name    string
		content *string
		want    float64
		wantErr bool
	}{
		{"kernel shape", ptr("some avg10=0.00 avg60=1.50 avg300=0.80 total=1\nfull avg10=10.10 avg60=7.25 avg300=2.00 total=2\n"), 7.25, false},
		{"only some", ptr("some avg10=0.00 avg60=1.50 avg300=0.80 total=1\n"), 0, true},
		{"missing file", nil, 0, true},
		{"unparsable", ptr("full avg10=1.00 avg60=abc avg300=2.00 total=2\n"), 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "memory")
			if tc.content != nil {
				if err := os.WriteFile(path, []byte(*tc.content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			got, err := PressureFullAvg60(path)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func ptr(s string) *string { return &s }
