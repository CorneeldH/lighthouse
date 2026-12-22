package manifest

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type gitCall struct {
	out  string
	code int
	err  error
}

// fakeRunner answers `git fetch` and `git show` from the two canned calls and records the arguments.
func fakeRunner(fetch, show gitCall, seen *[]string) func(context.Context, time.Duration, string, ...string) (string, int, error) {
	return func(_ context.Context, _ time.Duration, _ string, args ...string) (string, int, error) {
		*seen = append(*seen, strings.Join(args, " "))
		c := show
		if args[2] == "fetch" {
			c = fetch
		}
		return c.out, c.code, c.err
	}
}

func TestOriginVersionFetchFailureWrapsErr(t *testing.T) {
	// Fails when a failed fetch is not marked ErrFetchOrigin, or when a failed show is.
	cases := map[string]gitCall{
		"runner error": {err: errors.New("boom")},
		"exit code":    {code: 128},
	}
	for name, fetch := range cases {
		t.Run(name, func(t *testing.T) {
			var seen []string
			_, err := OriginVersion(context.Background(), fakeRunner(fetch, gitCall{}, &seen), "/r", "main")
			if !errors.Is(err, ErrFetchOrigin) {
				t.Fatalf("err = %v, want ErrFetchOrigin", err)
			}
		})
	}
	var seen []string
	_, err := OriginVersion(context.Background(), fakeRunner(gitCall{}, gitCall{code: 128}, &seen), "/r", "main")
	if err == nil || errors.Is(err, ErrFetchOrigin) {
		t.Fatalf("missing manifest err = %v, want a non-fetch error", err)
	}
}

func TestOriginVersionReadsManifest(t *testing.T) {
	// Fails when the version is not read from origin/<branch>:<Path> after a fetch of that branch.
	var seen []string
	body := "version = \"1.4.0\"\n"
	got, err := OriginVersion(context.Background(), fakeRunner(gitCall{}, gitCall{out: body}, &seen), "/r", "trunk")
	if err != nil {
		t.Fatal(err)
	}
	if got != "1.4.0" {
		t.Errorf("version = %q, want 1.4.0", got)
	}
	want := []string{"-C /r fetch -q origin trunk", "-C /r show origin/trunk:" + Path}
	if strings.Join(seen, "|") != strings.Join(want, "|") {
		t.Errorf("git calls = %q, want %q", seen, want)
	}
}
