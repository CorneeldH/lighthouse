package usage

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestFailureDescribe(t *testing.T) {
	loc := amsterdam(t)
	for _, c := range []struct{ name, since, want string }{
		{"same day", "2026-09-05T10:05:00Z", "since 12:05: x"},
		{"previous day", "2026-09-04T14:05:00Z", "since vr 16:05: x"},
		{"unparseable", "garbage", "x"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := Failure{Since: c.since, Error: "x"}.Describe(meterNow, loc)
			if got != c.want {
				t.Errorf("Describe = %q, want %q", got, c.want)
			}
		})
	}
}

func TestWriteFailureTrimsError(t *testing.T) {
	for _, c := range []struct {
		name string
		err  error
		want string
	}{
		{"first line", errors.New("line one\nline two"), "line one"},
		{"truncated", errors.New(strings.Repeat("a", 400)), strings.Repeat("a", 300)},
	} {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "f.json")
			if err := writeFailure(path, meterNow, c.err); err != nil {
				t.Fatal(err)
			}
			f, ok := ReadFailure(path)
			if !ok || f.Error != c.want {
				t.Errorf("ReadFailure = %q, %v; want %q", f.Error, ok, c.want)
			}
		})
	}
}

func TestReadFailureAbsentOrBroken(t *testing.T) {
	dir := t.TempDir()
	broken := filepath.Join(dir, "broken.json")
	writeFile(t, broken, "{nope")
	empty := filepath.Join(dir, "empty.json")
	writeFile(t, empty, `{"error":""}`)
	for name, path := range map[string]string{
		"absent": filepath.Join(dir, "absent.json"), "broken": broken, "empty error": empty,
	} {
		t.Run(name, func(t *testing.T) {
			if f, ok := ReadFailure(path); ok {
				t.Errorf("ReadFailure = %+v, true; want false", f)
			}
		})
	}
}
