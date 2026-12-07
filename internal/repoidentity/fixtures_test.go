//go:build !windows

package repoidentity

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/fixturesetup"
	"github.com/CorneeldH/lighthouse/internal/stubbin"
)

type fixtureCase struct {
	Name    string           `json:"name"`
	Kind    string           `json:"kind"`
	Setup   []map[string]any `json:"setup"`
	URL     string           `json:"url"`
	Project string           `json:"project"`
	Root    string           `json:"root"`
	Expect  json.RawMessage  `json:"expect"`
}

func loadFixtureCases(t *testing.T) []fixtureCase {
	t.Helper()
	raw, err := os.ReadFile("../../tests/pack/fixtures/repo_identity/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []fixtureCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("no cases")
	}
	return cases
}

func runRemoteKeyCase(t *testing.T, c fixtureCase) {
	t.Helper()
	var want *string
	if err := json.Unmarshal(c.Expect, &want); err != nil {
		t.Fatal(err)
	}
	got, ok := RemoteKey(c.URL)
	if want == nil {
		if ok {
			t.Fatalf("RemoteKey(%q) = %q, want none", c.URL, got)
		}
		return
	}
	if !ok || got != *want {
		t.Fatalf("RemoteKey(%q) = %q, %v; want %q", c.URL, got, ok, *want)
	}
}

// expectsRaises reports whether the expect of a same_origin case is the word "raises".
func expectsRaises(expect json.RawMessage) bool {
	var word string
	return json.Unmarshal(expect, &word) == nil && word == "raises"
}

// parseSameOriginWant reads the [same, reason] pair of a same_origin case.
func parseSameOriginWant(t *testing.T, expect json.RawMessage) (same bool, reason string) {
	t.Helper()
	var pair []any
	if err := json.Unmarshal(expect, &pair); err != nil || len(pair) != 2 {
		t.Fatalf("bad expect %s", expect)
	}
	same, _ = pair[0].(bool)
	reason, _ = pair[1].(string)
	return same, reason
}

func runSameOriginCase(t *testing.T, c fixtureCase) {
	t.Helper()
	root := t.TempDir()
	fixturesetup.Build(t, root, c.Setup)
	same, reason, err := SameOrigin(context.Background(),
		fixturesetup.Fill(t, c.Project, root), fixturesetup.Fill(t, c.Root, root))
	if expectsRaises(c.Expect) {
		var oe *OriginError
		if !errors.As(err, &oe) {
			t.Fatalf("err = %v, want *OriginError", err)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	wantSame, wantReason := parseSameOriginWant(t, c.Expect)
	if same != wantSame || reason != wantReason {
		t.Fatalf("SameOrigin = %v, %q; want %v, %q", same, reason, wantSame, wantReason)
	}
}

func runFixtureCase(t *testing.T, c fixtureCase) {
	t.Helper()
	switch c.Kind {
	case "remote_key":
		runRemoteKeyCase(t, c)
	case "same_origin":
		runSameOriginCase(t, c)
	default:
		t.Fatalf("unknown kind %q", c.Kind)
	}
}

func TestFixtures(t *testing.T) {
	for _, c := range loadFixtureCases(t) {
		t.Run(c.Name, func(t *testing.T) { runFixtureCase(t, c) })
	}
}

func TestOriginUnsetAndSet(t *testing.T) {
	root := t.TempDir()
	fixturesetup.Build(t, root, []map[string]any{{"repo": "r", "branch": "main"}})
	dir := root + "/r"
	if url, set, err := Origin(context.Background(), dir); err != nil || set || url != "" {
		t.Fatalf("Origin = %q, %v, %v; want unset", url, set, err)
	}
	fixturesetup.Git(t, dir, "remote", "add", "origin", "git@h:o/r.git")
	if url, set, err := Origin(context.Background(), dir); err != nil || !set || url != "git@h:o/r.git" {
		t.Fatalf("Origin = %q, %v, %v", url, set, err)
	}
}

func TestOriginNotARepoIsAnError(t *testing.T) {
	_, _, err := Origin(context.Background(), t.TempDir()+"/missing")
	var oe *OriginError
	if !errors.As(err, &oe) {
		t.Fatalf("err = %v, want *OriginError", err)
	}
}

func TestOriginTimeoutText(t *testing.T) {
	// A git that outlives the deadline is killed by the context: that must read as a timeout,
	// not as "git failed (rc -1)".
	stubbin.RequirePOSIX(t, "exec of a long sleep")
	bin := t.TempDir()
	stubbin.MakeScript(t, bin, "git", "exec sleep 30\n")
	stubbin.Prepend(t, bin)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	_, _, err := Origin(ctx, "/some/root")
	var oe *OriginError
	if !errors.As(err, &oe) || oe.Error() != "git timeout reading the origin of /some/root" {
		t.Fatalf("err = %v, want the timeout text", err)
	}
}
