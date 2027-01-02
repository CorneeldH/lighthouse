package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

const realFile = "../../.github/rulesets/main.json"

type object = map[string]any

// The fields of a ruleset that the tests edit.
const (
	rulesKey   = "rules"
	typeKey    = "type"
	checksRule = "required_status_checks"
)

// actionsCheck is one required check, tied to the app GitHub Actions.
func actionsCheck(context string) object {
	return object{"context": context, "integration_id": 15368.0}
}

// containsAll fails for each part that out lacks.
func containsAll(t *testing.T, out string, parts []string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(out, p) {
			t.Errorf("%q lacks %q", out, p)
		}
	}
}

// wanted is the ruleset file of this repository, decoded fresh so a case can edit its copy.
func wanted(t *testing.T) object {
	t.Helper()
	data, err := os.ReadFile(realFile)
	if err != nil {
		t.Fatal(err)
	}
	var v object
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// params returns the parameters of the rule of this type.
func params(t *testing.T, ruleset object, ruleType string) object {
	t.Helper()
	for _, r := range ruleset[rulesKey].([]any) {
		if r.(object)[typeKey] == ruleType {
			return r.(object)["parameters"].(object)
		}
	}
	t.Fatalf("no rule %q", ruleType)
	return nil
}

func reverse(list []any) []any {
	out := make([]any, 0, len(list))
	for i := len(list) - 1; i >= 0; i-- {
		out = append(out, list[i])
	}
	return out
}

// A production change that fails this test: diff calls a field that GitHub adds or an order that
// GitHub picks a deviation, so the weekly check is red for nothing.
func TestDiffEqual(t *testing.T) {
	cases := []struct {
		name string
		edit func(t *testing.T, got object)
	}{
		{"the same, plus what GitHub adds", func(_ *testing.T, got object) {
			got["id"] = 42.0
			got["node_id"] = "RRS_x"
			got["_links"] = object{"self": object{"href": "https://api.github.com/x"}}
			got["source"] = "CorneeldH/lighthouse"
			got["created_at"] = "2027-01-02T10:00:00Z"
			got["current_user_can_bypass"] = "never"
		}},
		{"another order", func(t *testing.T, got object) {
			got[rulesKey] = reverse(got[rulesKey].([]any))
			checks := params(t, got, checksRule)
			checks[checksRule] = reverse(checks[checksRule].([]any))
			got[bypassField] = reverse(got[bypassField].([]any))
		}},
		{"extra empty parameters", func(t *testing.T, got object) {
			p := params(t, got, "pull_request")
			p["a"], p["b"], p["c"], p["d"], p["e"], p["f"] = false, 0.0, "", nil, []any{}, object{}
		}},
		{"the parameters GitHub answers with", func(t *testing.T, got object) {
			p := params(t, got, "pull_request")
			p["required_reviewers"] = []any{}
			p["dismissal_restriction"] = object{"enabled": false, "allowed_actors": []any{}}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := wanted(t)
			c.edit(t, got)
			if lines := diff(wanted(t), got); len(lines) != 0 {
				t.Errorf("diff = %q, want none", lines)
			}
		})
	}
}

// A production change that fails this test: a weakened or changed ruleset reads as equal, or the
// line no longer names what differs.
func TestDiffDeviates(t *testing.T) {
	dropRule := func(got object, ruleType string) {
		var rules []any
		for _, r := range got[rulesKey].([]any) {
			if r.(object)[typeKey] != ruleType {
				rules = append(rules, r)
			}
		}
		got[rulesKey] = rules
	}
	cases := []struct {
		name string
		edit func(t *testing.T, got object)
		want []string
	}{
		{"dismissal restriction on", func(t *testing.T, got object) {
			params(t, got, "pull_request")["dismissal_restriction"] = object{"enabled": true, "allowed_actors": []any{}}
		}, []string{"dismissal_restriction"}},
		{"a wanted true is false", func(t *testing.T, got object) {
			params(t, got, "pull_request")["require_extra_approval_for_unattributed_changes"] = false
		}, []string{"require_extra_approval_for_unattributed_changes"}},
		{"an extra parameter that is true", func(t *testing.T, got object) {
			params(t, got, "pull_request")["some_new_demand"] = true
		}, []string{"some_new_demand"}},
		{"switched off", func(_ *testing.T, got object) { got["enforcement"] = "disabled" },
			[]string{"enforcement", "active", "disabled"}},
		{"another branch", func(_ *testing.T, got object) {
			got["conditions"] = object{"ref_name": object{"include": []any{"refs/heads/main"}, "exclude": []any{"refs/heads/main"}}}
		}, []string{"conditions.ref_name.exclude", "refs/heads/main"}},
		{"a check is gone", func(t *testing.T, got object) {
			p := params(t, got, checksRule)
			p[checksRule] = []any{
				actionsCheck("ci-ok"),
				actionsCheck("dependency-review"),
			}
		}, []string{"cla"}},
		{"a check from any app", func(t *testing.T, got object) {
			p := params(t, got, checksRule)
			p[checksRule] = []any{
				object{"context": "ci-ok"},
				actionsCheck("cla"),
				actionsCheck("dependency-review"),
			}
		}, []string{"ci-ok", "integration_id", "15368"}},
		{"an extra rule", func(_ *testing.T, got object) {
			got[rulesKey] = append(got[rulesKey].([]any), object{typeKey: "required_linear_history"})
		}, []string{"required_linear_history"}},
		{"a second rule of a known type", func(_ *testing.T, got object) {
			got[rulesKey] = append(got[rulesKey].([]any), object{typeKey: "deletion"})
		}, []string{"deletion"}},
		{"deletion is gone", func(_ *testing.T, got object) { dropRule(got, "deletion") }, []string{"deletion"}},
		{"a review is required", func(t *testing.T, got object) {
			params(t, got, "pull_request")["required_approving_review_count"] = 1.0
		}, []string{"required_approving_review_count"}},
		{"an extra bypass", func(_ *testing.T, got object) {
			got[bypassField] = append(got[bypassField].([]any),
				object{"actor_id": 5.0, "actor_type": "RepositoryRole", "bypass_mode": "always"})
		}, []string{"RepositoryRole"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := wanted(t)
			c.edit(t, got)
			lines := diff(wanted(t), got)
			if len(lines) != 1 {
				t.Fatalf("diff = %q, want one line", lines)
			}
			containsAll(t, lines[0], c.want)
		})
	}
}

// A production change that fails this test: a reader who may not see the bypass list gets a
// deviation on it, so the weekly check is always red.
func TestDiffSkipsAnInvisibleBypassList(t *testing.T) {
	got := wanted(t)
	delete(got, bypassField)
	if lines := diff(wanted(t), got); len(lines) != 0 {
		t.Errorf("diff = %q, want none", lines)
	}
}
