package main

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

func finding(target, id string) Finding {
	return Finding{Target: target, ID: id, Summary: "sum " + id, Packages: []string{"net/http"}, Found: "1.26.10", Fixed: "1.26.12"}
}

func stateOf(fs ...Finding) State { return State{Findings: fs, ReleaseTag: "v0.29.0"} }

func issue(n int, state string, s State) forge.Item {
	return forge.Item{Number: n, State: state, Body: render(s), Author: "bot"}
}

func TestDecide(t *testing.T) {
	a, b := finding("main", "GO-1"), finding("release", "GO-1")
	unchecked := State{Findings: []Finding{a}, Unchecked: []string{"release"}, ReleaseTag: "v0.29.0"}
	uncheckedClean := State{Unchecked: []string{"main"}}
	cases := []struct {
		name    string
		own     []forge.Item
		s       State
		kind    Kind
		number  int
		comment string
		reason  string
	}{
		{"1 unchecked with open issue", []forge.Item{issue(5, "open", stateOf())}, unchecked, None, 0, "", "could not run"},
		{"2 unchecked and clean keeps closed keys", []forge.Item{issue(6, "closed", stateOf(a))}, uncheckedClean, None, 0, "", "could not run"},
		{"unchecked with findings and no open creates", nil, unchecked, Create, 0, "", ""},
		{"unchecked with findings and declined", []forge.Item{issue(7, "closed", stateOf(a))}, unchecked, None, 0, "", "declined in #7"},
		{"open wins over closed", []forge.Item{issue(8, "open", stateOf(a)), issue(6, "closed", stateOf(b))}, stateOf(a), None, 0, "", "#8"},
		{"newest closed wins", []forge.Item{issue(9, "closed", stateOf(a)), issue(7, "closed", stateOf(b))}, stateOf(a), None, 0, "", "declined in #9"},
		{"3 clean closes open", []forge.Item{issue(5, "open", stateOf(a))}, stateOf(), Close, 5, "Beide scans zijn schoon.", ""},
		{"4 clean resets closed keys", []forge.Item{issue(6, "closed", stateOf(a))}, stateOf(), Update, 6, "", ""},
		{"4 clean with empty closed keys", []forge.Item{issue(6, "closed", stateOf())}, stateOf(), None, 0, "", ""},
		{"4 clean without issues", nil, stateOf(), None, 0, "", ""},
		{"5 open equal body", []forge.Item{issue(5, "open", stateOf(a))}, stateOf(a), None, 0, "", ""},
		{"6 open changed", []forge.Item{issue(5, "open", stateOf(a))}, stateOf(a, b), Update, 5, "Nieuw: GO-1 (v0.29.0)", ""},
		{"7 declined", []forge.Item{issue(7, "closed", stateOf(a))}, stateOf(a), None, 0, "", "declined in #7"},
		{"8 create", nil, stateOf(a), Create, 0, "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := decide(c.own, c.s)
			if got.Kind != c.kind || got.Number != c.number || got.Comment != c.comment {
				t.Fatalf("got %+v, want kind %v number %d comment %q", got, c.kind, c.number, c.comment)
			}
			if got.Reason == "" || !strings.Contains(got.Reason, c.reason) {
				t.Fatalf("Reason %q, want non-empty containing %q", got.Reason, c.reason)
			}
		})
	}
}

func TestDecideCreateFillsTitleAndBody(t *testing.T) {
	s := stateOf(finding("main", "GO-1"))
	got := decide(nil, s)
	if got.Title != "Bekende kwetsbaarheden in wat lighthouse uitbrengt" || got.Body != render(s) {
		t.Fatalf("got %+v", got)
	}
}

func TestDecideHumanClosedThenCleanThenReturnedCreates(t *testing.T) {
	x := finding("main", "GO-X")
	own := []forge.Item{issue(9, "closed", stateOf(x))}
	clean := decide(own, stateOf())
	if clean.Kind != Update || clean.Number != 9 || clean.Comment != "" || len(keysOf(clean.Body)) != 0 {
		t.Fatalf("clean run: %+v", clean)
	}
	own[0].Body = clean.Body
	if got := decide(own, stateOf(x)); got.Kind != Create {
		t.Fatalf("returned advisory: %+v", got)
	}
}

func TestDecideReturnedAdvisoryOpensNewIssue(t *testing.T) {
	x := finding("main", "GO-X")
	own := []forge.Item{issue(3, "open", stateOf(x))}
	closeAct := decide(own, stateOf())
	if closeAct.Kind != Close {
		t.Fatalf("close: %+v", closeAct)
	}
	own[0].State, own[0].Body = "closed", closeAct.Body
	if got := decide(own, stateOf(x)); got.Kind != Create {
		t.Fatalf("returned: %+v", got)
	}
}

func TestDecideDeclinedPlusNewAdvisoryCreates(t *testing.T) {
	a, b := finding("main", "GO-A"), finding("main", "GO-B")
	if got := decide([]forge.Item{issue(4, "closed", stateOf(a))}, stateOf(a, b)); got.Kind != Create {
		t.Fatalf("got %+v", got)
	}
}

func TestDecideUpdateCommentsOnlyNewKeys(t *testing.T) {
	a, b := finding("main", "GO-A"), finding("main", "GO-B")
	got := decide([]forge.Item{issue(4, "open", stateOf(a))}, stateOf(a, b))
	if got.Kind != Update || !strings.Contains(got.Comment, "GO-B") || strings.Contains(got.Comment, "GO-A") {
		t.Fatalf("got %+v", got)
	}
}

func TestDecideUpdateWithoutNewKeysHasNoComment(t *testing.T) {
	a := finding("main", "GO-A")
	changed := a
	changed.Fixed = "1.26.13"
	got := decide([]forge.Item{issue(4, "open", stateOf(a))}, stateOf(changed))
	if got.Kind != Update || got.Comment != "" {
		t.Fatalf("got %+v", got)
	}
}

func TestOwnIssuesIgnoresOthersAndPRs(t *testing.T) {
	found := []forge.Item{
		{Number: 1, Author: "paia-bot[bot]"},
		{Number: 2, Author: "someone"},
		{Number: 3, Author: "paia-bot[bot]", IsPR: true},
		{Number: 4, Author: "paia-bot[bot]"},
	}
	got := ownIssues(found, "Paia-Bot[bot]")
	var nums []int
	for _, it := range got {
		nums = append(nums, it.Number)
	}
	if !reflect.DeepEqual(nums, []int{4, 1}) {
		t.Fatalf("got %v, want newest first [4 1]", nums)
	}
}

func TestRenderEscapesPipeAndRoundTripsKeys(t *testing.T) {
	var fs []Finding
	for _, id := range []string{"GO-5", "GO-4", "GO-3", "GO-2", "GO-1"} {
		fs = append(fs, finding("release", id))
	}
	fs = append(fs, finding("main", "GO-9"))
	fs[0].Summary = "a | b"
	s := State{Findings: fs, ReleaseTag: "v0.29.0"}
	body := render(s)
	if !strings.Contains(body, "a \\| b") {
		t.Fatalf("pipe not escaped:\n%s", body)
	}
	want := map[string]bool{}
	var keys []string
	for _, f := range fs {
		want[f.Key()] = true
		keys = append(keys, f.Key())
	}
	if got := keysOf(body); !reflect.DeepEqual(got, want) {
		t.Fatalf("keys %v, want %v", got, want)
	}
	sort.Strings(keys)
	if !strings.Contains(body, "<!-- lighthouse-vulnwatch-keys: "+strings.Join(keys, " ")+" -->") {
		t.Fatalf("keys line not sorted:\n%s", body)
	}
}

func TestRenderLayout(t *testing.T) {
	s := State{Findings: []Finding{finding("release", "GO-1")}, Unchecked: []string{"main"}, ReleaseTag: "v0.29.0"}
	body := render(s)
	for _, want := range []string{
		marker,
		"[GO-1](https://pkg.go.dev/vuln/GO-1)",
		"| Advisory | Samenvatting | Pakket | Waar | Gevonden | Opgelost in |",
		"| v0.29.0 |",
		"Niet gecontroleerd in deze run: main.",
		"### Acceptatiecriteria",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %q:\n%s", want, body)
		}
	}
	if !strings.HasPrefix(body, marker+"\n") {
		t.Errorf("marker must come first:\n%s", body)
	}
}
