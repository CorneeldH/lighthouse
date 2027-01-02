package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	testRepo   = "someone/repo"
	listPath   = "repos/someone/repo/rulesets?includes_parents=false&per_page=100"
	detailPath = "repos/someone/repo/rulesets/42"
)

// fakeReader answers a GET with the reply for that path and fails on every other call.
type fakeReader map[string]string

func (f fakeReader) Do(method, path string, _ []byte) ([]byte, error) {
	reply, ok := f[path]
	if method != "GET" || !ok {
		return nil, errors.New("HTTP 502 on " + method + " " + path)
	}
	return []byte(reply), nil
}

func toJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func testEnv(key string) string {
	if key == "GITHUB_REPOSITORY" {
		return testRepo
	}
	return ""
}

func runWith(gh ghClient, args ...string) (int, string) {
	var out bytes.Buffer
	code := run(args, testEnv, gh, &out, &out)
	return code, out.String()
}

const oneRuleset = `[{"id": 7, "name": "tags"}, {"id": 42, "name": "main"}]`

// A production change that fails this test: an unreadable answer reads as green or as "missing",
// a deviation exits 0, or the output hides that the bypass list was not compared.
func TestCheck(t *testing.T) {
	same := toJSON(t, wanted(t))
	hidden := wanted(t)
	delete(hidden, "bypass_actors")
	off := wanted(t)
	off["enforcement"] = "disabled"
	params(t, off, "pull_request")["required_approving_review_count"] = 1.0
	const notChecked = "bypass list not checked: GitHub shows it only to an admin"

	cases := []struct {
		name string
		gh   fakeReader
		code int
		want []string
		not  string
	}{
		{"equal", fakeReader{listPath: oneRuleset, detailPath: same}, 0, []string{"matches"}, "bypass list not checked"},
		{"equal, bypass invisible", fakeReader{listPath: oneRuleset, detailPath: toJSON(t, hidden)}, 0, []string{"matches", notChecked}, "COULD NOT"},
		{"deviates", fakeReader{listPath: oneRuleset, detailPath: toJSON(t, off)}, 1,
			[]string{"enforcement", "required_approving_review_count"}, "matches"},
		{"no ruleset with the name", fakeReader{listPath: `[{"id": 7, "name": "tags"}]`}, 1, []string{"missing"}, "matches"},
		{"two with the name", fakeReader{listPath: `[{"id": 7, "name": "main"}, {"id": 42, "name": "main"}]`, detailPath: same}, 1,
			[]string{"two rulesets"}, "matches"},
		{"the list fails", fakeReader{}, 2, []string{"COULD NOT CHECK", "502"}, "missing"},
		{"the detail fails", fakeReader{listPath: oneRuleset}, 2, []string{"COULD NOT CHECK", "502"}, "missing"},
		{"the list is no JSON", fakeReader{listPath: "<html>"}, 2, []string{"COULD NOT CHECK"}, "missing"},
		{"the list is null", fakeReader{listPath: "null"}, 2, []string{"COULD NOT CHECK"}, "missing"},
		{"the detail is no JSON", fakeReader{listPath: oneRuleset, detailPath: "<html>"}, 2, []string{"COULD NOT CHECK"}, "missing"},
		{"the detail is null", fakeReader{listPath: oneRuleset, detailPath: "null"}, 2, []string{"COULD NOT CHECK"}, "missing"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, out := runWith(c.gh, "check", "--file", realFile)
			if code != c.code {
				t.Errorf("exit %d, want %d; output %q", code, c.code, out)
			}
			for _, w := range c.want {
				if !strings.Contains(out, w) {
					t.Errorf("output %q lacks %q", out, w)
				}
			}
			if strings.Contains(out, c.not) {
				t.Errorf("output %q has %q", out, c.not)
			}
		})
	}
}

// A production change that fails this test: a ruleset file that is gone or broken reads as a
// verdict, or a wrong call runs the check.
func TestRunRefusesWhatItCannotUse(t *testing.T) {
	gh := fakeReader{listPath: oneRuleset, detailPath: toJSON(t, wanted(t))}
	dir := t.TempDir()
	write := func(name, text string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"no file", []string{"check", "--file", filepath.Join(dir, "gone.json")}, "COULD NOT CHECK"},
		{"no JSON", []string{"check", "--file", write("broken.json", "{")}, "COULD NOT CHECK"},
		{"no name", []string{"check", "--file", write("nameless.json", "{}")}, "COULD NOT CHECK"},
		{"unknown command", []string{"destroy"}, "usage:"},
		{"no command", nil, "usage:"},
		{"extra argument", []string{"check", "now"}, "usage:"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, out := runWith(gh, c.args...)
			if code != 2 || !strings.Contains(out, c.want) {
				t.Errorf("exit %d, output %q; want exit 2 with %q", code, out, c.want)
			}
		})
	}
}
