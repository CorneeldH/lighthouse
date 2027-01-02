package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// fakeGitHub keeps rulesets and answers a read as GitHub does: with fields of its own, and with
// empty parameters in the pull_request rule.
type fakeGitHub struct {
	t          *testing.T
	stored     map[int64]object
	hideBypass bool
	readErr    error
	writeErr   error
	// ignoreWrite makes GitHub accept a write and keep another value than the one asked for.
	ignoreWrite bool
	writes      []string
	sent        object
}

const rulesetsPath = "repos/" + testRepo + "/rulesets"

func (f *fakeGitHub) Do(method, path string, body []byte) ([]byte, error) {
	if method == "GET" {
		return f.read(path)
	}
	return f.write(method, path, body)
}

func (f *fakeGitHub) read(path string) ([]byte, error) {
	if f.readErr != nil {
		return nil, f.readErr
	}
	list := []any{}
	for id, r := range f.stored {
		if path == fmt.Sprintf("%s/%d", rulesetsPath, id) {
			return []byte(toJSON(f.t, f.answer(id, r))), nil
		}
		list = append(list, object{"id": id, "name": r["name"]})
	}
	if path != listPath {
		return nil, errors.New("HTTP 404 on " + path)
	}
	return []byte(toJSON(f.t, list)), nil
}

// write takes a POST for a new ruleset and a PUT for the stored one; each ends up as number 42.
func (f *fakeGitHub) write(method, path string, body []byte) ([]byte, error) {
	f.writes = append(f.writes, method+" "+path)
	if f.writeErr != nil {
		return nil, f.writeErr
	}
	var r object
	if err := json.Unmarshal(body, &r); err != nil {
		f.t.Fatalf("%s %s got a body that is no JSON: %v", method, path, err)
	}
	f.sent = r
	if f.ignoreWrite {
		r = wanted(f.t)
		r["enforcement"] = "evaluate"
	}
	f.stored[42] = r
	return []byte(toJSON(f.t, f.answer(42, r))), nil
}

func (f *fakeGitHub) answer(id int64, stored object) object {
	var r object
	if err := json.Unmarshal([]byte(toJSON(f.t, stored)), &r); err != nil {
		f.t.Fatal(err)
	}
	r["id"], r["node_id"], r["_links"] = id, "RRS_x", object{"self": object{"href": "https://api.github.com/x"}}
	p := params(f.t, r, "pull_request")
	p["required_reviewers"] = []any{}
	p["dismissal_restriction"] = object{"enabled": false, "allowed_actors": []any{}}
	if f.hideBypass {
		delete(r, bypassField)
	}
	return r
}

// assertSentTheFile fails when a write carried anything else than the content of the file.
func (f *fakeGitHub) assertSentTheFile() {
	f.t.Helper()
	if f.sent != nil && !reflect.DeepEqual(f.sent, wanted(f.t)) {
		f.t.Errorf("sent %v, want the content of the file", f.sent)
	}
}

// A production change that fails this test: apply makes a second ruleset instead of changing the
// one that is there, writes without need or without seeing the bypass list, or calls a ruleset
// good that GitHub did not take over.
func TestApply(t *testing.T) {
	off := func() object { r := wanted(t); r["enforcement"] = "disabled"; return r }
	loose := func() object {
		r := wanted(t)
		r[rulesKey] = []any{r[rulesKey].([]any)[2]}
		return r
	}
	const post, put = "POST " + rulesetsPath, "PUT " + detailPath
	cases := []struct {
		name   string
		gh     fakeGitHub
		code   int
		writes []string
		want   []string
	}{
		{"no ruleset", fakeGitHub{stored: map[int64]object{}}, 0, []string{post}, []string{"created", "matches"}},
		{"another ruleset", fakeGitHub{stored: map[int64]object{42: loose()}}, 0, []string{put}, []string{"updated", "matches"}},
		{"switched off", fakeGitHub{stored: map[int64]object{42: off()}}, 0, []string{put}, []string{"updated", "matches"}},
		{"already right", fakeGitHub{stored: map[int64]object{42: wanted(t)}}, 0, nil, []string{"matches"}},
		{"two of the name", fakeGitHub{stored: map[int64]object{7: wanted(t), 42: wanted(t)}}, 1, nil, []string{"two rulesets"}},
		{"reading fails", fakeGitHub{stored: map[int64]object{}, readErr: errors.New("HTTP 502")}, 2, nil, []string{"COULD NOT CHECK", "502"}},
		{"bypass list invisible", fakeGitHub{stored: map[int64]object{42: off()}, hideBypass: true}, 1, nil, []string{"needs an admin token"}},
		{"GitHub refuses the bypass", fakeGitHub{stored: map[int64]object{}, writeErr: errors.New("HTTP 422: Actor must be part of the ruleset source")}, 1,
			[]string{post}, []string{"HTTP 422: Actor must be part of the ruleset source"}},
		{"GitHub keeps another value", fakeGitHub{stored: map[int64]object{42: off()}, ignoreWrite: true}, 1, []string{put}, []string{"enforcement", "evaluate"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			gh := c.gh
			gh.t = t
			code, out := runWith(&gh, "apply", "--file", realFile)
			if code != c.code {
				t.Errorf("exit %d, want %d; output %q", code, c.code, out)
			}
			if !reflect.DeepEqual(gh.writes, c.writes) {
				t.Errorf("writes = %q, want %q", gh.writes, c.writes)
			}
			containsAll(t, out, c.want)
			if matches := strings.Contains(out, "matches"); matches != (c.code == 0) {
				t.Errorf("output %q with exit %d: `matches` belongs to exit 0 only", out, c.code)
			}
			gh.assertSentTheFile()
		})
	}
}

// A production change that fails this test: a second apply writes again, because it reads the
// fields GitHub adds as a deviation.
func TestApplyTwiceWritesOnce(t *testing.T) {
	gh := &fakeGitHub{t: t, stored: map[int64]object{}}
	for i := range 2 {
		if code, out := runWith(gh, "apply", "--file", realFile); code != 0 {
			t.Fatalf("apply %d: exit %d, output %q", i+1, code, out)
		}
	}
	if len(gh.writes) != 1 || len(gh.stored) != 1 {
		t.Errorf("writes %q, %d rulesets; want one write and one ruleset", gh.writes, len(gh.stored))
	}
}
