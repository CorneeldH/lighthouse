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

func (f *fakeGitHub) Do(method, path string, body []byte) ([]byte, error) {
	const base = "repos/" + testRepo + "/rulesets"
	if method == "GET" {
		if f.readErr != nil {
			return nil, f.readErr
		}
		if path == listPath {
			list := []any{}
			for id, r := range f.stored {
				list = append(list, object{"id": id, "name": r["name"]})
			}
			return []byte(toJSON(f.t, list)), nil
		}
		for id, r := range f.stored {
			if path == fmt.Sprintf("%s/%d", base, id) {
				return []byte(toJSON(f.t, f.answer(id, r))), nil
			}
		}
		return nil, errors.New("HTTP 404 on " + path)
	}
	f.writes = append(f.writes, method+" "+path)
	if f.writeErr != nil {
		return nil, f.writeErr
	}
	var r object
	if err := json.Unmarshal(body, &r); err != nil {
		f.t.Fatalf("%s %s got a body that is no JSON: %v", method, path, err)
	}
	f.sent = r
	id := int64(42)
	switch {
	case method == "POST" && path == base:
	case method == "PUT" && path == fmt.Sprintf("%s/%d", base, id) && f.stored[id] != nil:
	default:
		f.t.Fatalf("unexpected write %s %s", method, path)
	}
	if f.ignoreWrite {
		r = wanted(f.t)
		r["enforcement"] = "evaluate"
	}
	f.stored[id] = r
	return []byte(toJSON(f.t, f.answer(id, r))), nil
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
		delete(r, "bypass_actors")
	}
	return r
}

// A production change that fails this test: apply makes a second ruleset instead of changing the
// one that is there, writes without need or without seeing the bypass list, or calls a ruleset
// good that GitHub did not take over.
func TestApply(t *testing.T) {
	off := func() object { r := wanted(t); r["enforcement"] = "disabled"; return r }
	loose := func() object {
		r := wanted(t)
		r["rules"] = []any{r["rules"].([]any)[2]}
		return r
	}
	const post, put = "POST repos/" + testRepo + "/rulesets", "PUT " + detailPath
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
			for _, w := range c.want {
				if !strings.Contains(out, w) {
					t.Errorf("output %q lacks %q", out, w)
				}
			}
			if c.code != 0 && strings.Contains(out, "matches") {
				t.Errorf("output %q says matches with exit %d", out, c.code)
			}
			if gh.sent != nil && !reflect.DeepEqual(gh.sent, wanted(t)) {
				t.Errorf("sent %v, want the content of the file", gh.sent)
			}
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
