package roborev

import (
	"reflect"
	"testing"
)

func TestSensitivePaths(t *testing.T) {
	row := func(path string) string { return "1\t2\t" + path + "\x00" }
	cases := []struct {
		name    string
		numstat string
		globs   []string
		want    []string
	}{
		{"glob hit", row("internal/auth/x.go"), []string{"internal/auth/**"}, []string{"internal/auth/x.go"}},
		{"non-ascii path", row("spec/café.md"), []string{"spec/*"}, []string{"spec/café.md"}},
		{"empty globs", row("internal/auth/x.go"), nil, nil},
		{"no hit", row("main.go"), []string{"internal/auth/**"}, nil},
		{"order kept", row("b/x.go") + row("a/y.go") + row("c/z.go"), []string{"a/**", "b/**"}, []string{"b/x.go", "a/y.go"}},
		{"duplicate once", row("a/x.go") + row("a/x.go"), []string{"a/**"}, []string{"a/x.go"}},
		{"binary hit", "-\t-\tinternal/token/k.bin\x00", []string{"internal/token/**"}, []string{"internal/token/k.bin"}},
		{"root match of **/x", row("secrets.env"), []string{"**/secrets.env"}, []string{"secrets.env"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := SensitivePaths(tc.numstat, tc.globs); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("SensitivePaths = %#v, want %#v", got, tc.want)
			}
		})
	}
}
