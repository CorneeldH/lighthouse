package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/stubbin"
)

// A production change that fails this test: the body of a write does not reach `gh api`, or the
// reason GitHub gives for a refusal (gh prints it on stdout) gets lost.
func TestGHCLI(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "log")
	stubbin.MakeScript(t, dir, "gh", `printf '%s\n' "$*" >> `+stubbin.Quote(log)+`
case "$*" in
  *--input*) cat >> `+stubbin.Quote(log)+`; echo '{"errors":["Actor paia-bot is not allowed"]}'; echo 'gh: Validation Failed (HTTP 422)' >&2; exit 1 ;;
esac
echo '[]'
`)
	stubbin.Prepend(t, dir)

	out, err := ghCLI{}.Do("GET", "repos/o/r/rulesets", nil)
	if err != nil || strings.TrimSpace(string(out)) != "[]" {
		t.Errorf("GET: %q, %v", out, err)
	}
	_, err = ghCLI{}.Do("POST", "repos/o/r/rulesets", []byte(`{"name":"main"}`))
	if err == nil {
		t.Fatal("a refused write must be an error")
	}
	for _, want := range []string{"HTTP 422", "Actor paia-bot is not allowed"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
	got, readErr := os.ReadFile(log)
	if readErr != nil {
		t.Fatal(readErr)
	}
	want := "api -X GET repos/o/r/rulesets\napi -X POST repos/o/r/rulesets --input -\n" + `{"name":"main"}`
	if string(got) != want {
		t.Errorf("gh calls:\n%s\nwant:\n%s", got, want)
	}
}
