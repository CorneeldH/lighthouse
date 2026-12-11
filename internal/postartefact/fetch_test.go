package postartefact

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/forge/forgetest"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

// commentBody is the key of a comment body in the forge JSON.
const commentBody = "body"

// chainComment is one comment of a chain: version v of file with the given content, split in
// parts of at most limit characters, all by author. A part listed in drop is left out.
func chainComment(t *testing.T, author, kind, file string, v int, content string, limit int, drop ...int) []map[string]any {
	t.Helper()
	parts := protocol.SplitArtefact(content, limit)
	var out []map[string]any
	for i, part := range parts {
		if len(drop) > 0 && drop[0] == i+1 {
			continue
		}
		m := protocol.ArtefactMeta{Kind: kind, Version: v, Part: i + 1, Parts: len(parts), File: file,
			Hash: protocol.ArtefactHash([]byte(content))}
		body, err := protocol.RenderArtefactAt(m, part, "en", protocol.Source{Repo: "o/r"})
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, map[string]any{commentBody: body, "user": map[string]any{"login": author}})
	}
	return out
}

func forgeWith(t *testing.T, groups ...[]map[string]any) forge.Forge {
	t.Helper()
	srv := forgetest.New(t)
	var all []map[string]any
	for _, g := range groups {
		all = append(all, g...)
	}
	for i := range all {
		all[i]["id"] = i + 1
		all[i]["html_url"] = "u" + string(rune('a'+i))
	}
	srv.Comments = map[int][]map[string]any{1: all}
	f, err := forge.Open(forge.Config{Kind: "github", Repo: "o/r", Token: "t", BaseURL: srv.URL()})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func trustOnly(logins ...string) func(string) (bool, error) {
	return func(l string) (bool, error) {
		for _, x := range logins {
			if x == l {
				return true, nil
			}
		}
		return false, nil
	}
}

func TestChainsSkipsUntrustedHigherVersion(t *testing.T) {
	f := forgeWith(t,
		chainComment(t, "owner", "spec", "specs/s.md", 1, "# good\n", 60000),
		chainComment(t, "mallory", "spec", "specs/s.md", 99, "# evil\n", 60000))
	got, _, err := Chains(context.Background(), f, 1, "spec", trustOnly("owner"))
	if err != nil || len(got) != 1 {
		t.Fatalf("Chains = %+v, %v; want one chain", got, err)
	}
	c := got[0]
	if c.Version != 1 || string(c.Content) != "# good\n" || c.File != "specs/s.md" || c.Kind != "spec" {
		t.Errorf("chain = %+v; want version 1 of the trusted author", c)
	}
	if len(c.Skipped) != 1 || !strings.Contains(c.Skipped[0], "mallory") {
		t.Errorf("Skipped = %v; want it to name mallory", c.Skipped)
	}
}

func TestChainsLatestCompleteOnly(t *testing.T) {
	long := strings.Repeat("regel\n\n", 20)
	f := forgeWith(t,
		chainComment(t, "owner", "spec", "specs/s.md", 1, "# one\n", 60000),
		chainComment(t, "owner", "spec", "specs/s.md", 2, long, 50, 2))
	got, _, err := Chains(context.Background(), f, 1, "spec", trustOnly("owner"))
	if err != nil || len(got) != 1 || got[0].Version != 1 {
		t.Fatalf("Chains = %+v, %v; want version 1 (version 2 lacks a part)", got, err)
	}
}

func TestChainsJoinsPartsAndHashes(t *testing.T) {
	long := strings.Repeat("regel\n\n", 20)
	f := forgeWith(t, chainComment(t, "owner", "plan", "plans/p.md", 3, long, 50))
	got, _, err := Chains(context.Background(), f, 1, "plan", trustOnly("owner"))
	if err != nil || len(got) != 1 || string(got[0].Content) != long || got[0].Hash != protocol.ArtefactHash([]byte(long)) {
		t.Fatalf("Chains = %+v, %v; want the joined content", got, err)
	}
}

func TestChainsRejectsHashMismatch(t *testing.T) {
	bad := chainComment(t, "owner", "spec", "specs/s.md", 2, "# two\n", 60000)
	bad[0][commentBody] = strings.Replace(bad[0][commentBody].(string), "# two", "# TWO", 1)
	f := forgeWith(t, chainComment(t, "owner", "spec", "specs/s.md", 1, "# one\n", 60000), bad)
	got, _, err := Chains(context.Background(), f, 1, "spec", trustOnly("owner"))
	if err != nil || len(got) != 1 || got[0].Version != 1 {
		t.Fatalf("Chains = %+v, %v; want version 1: version 2 does not hash to its metadata", got, err)
	}
}

func TestFetchRoleFailureSkipsAuthor(t *testing.T) {
	f := forgeWith(t,
		chainComment(t, "owner", "spec", "specs/s.md", 1, "# good\n", 60000),
		chainComment(t, "nolook", "spec", "specs/s.md", 2, "# two\n", 60000))
	trust := func(l string) (bool, error) {
		if l == "nolook" {
			return false, errors.New("403 cannot read roles")
		}
		return true, nil
	}
	got, _, err := Chains(context.Background(), f, 1, "spec", trust)
	if err != nil || len(got) != 1 || got[0].Version != 1 {
		t.Fatalf("Chains = %+v, %v; want version 1", got, err)
	}
	if len(got[0].Skipped) != 1 || !strings.Contains(got[0].Skipped[0], "nolook") || !strings.Contains(got[0].Skipped[0], "403") {
		t.Errorf("Skipped = %v; want the author and the reason", got[0].Skipped)
	}
}

// fetchEnv is an Env on a real git repo (cwd) with specs and plans under work/, serving f.
func fetchEnv(t *testing.T, f forge.Forge, trust func(string) (bool, error)) (Env, string) {
	t.Helper()
	r := newArtefactRepo(t, false)
	t.Chdir(r.dir)
	env := r.env(noRun, "[project]\nlanguage = \"en\"\n[forge]\nrepo = \"o/r\"\n[paths]\nspecs = \"work/specs\"\nplans = \"work/plans\"\n",
		func(string) (forge.Forge, error) { return f, nil })
	env.Trust = trust
	return env, r.dir
}

func TestFetchWritesFileNamedFromMetadata(t *testing.T) {
	f := forgeWith(t, chainComment(t, "owner", "spec", "elsewhere/2026-01-01-issue-1-x-design.md", 1, "# x\n", 60000))
	env, dir := fetchEnv(t, f, trustOnly("owner"))
	if _, err := Fetch(context.Background(), env, 1, "spec", ""); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "work", "specs", "2026-01-01-issue-1-x-design.md"))
	if err != nil || string(data) != "# x\n" {
		t.Fatalf("file = %q, %v; want the content under paths.specs", data, err)
	}
	// The same content again is not an error.
	if _, err := Fetch(context.Background(), env, 1, "spec", "2026-01-01-issue-1-x-design.md"); err != nil {
		t.Errorf("second fetch: %v", err)
	}
}

func TestFetchTwoChainsNeedsFile(t *testing.T) {
	f := forgeWith(t,
		chainComment(t, "owner", "plan", "plans/a.md", 1, "# a\n", 60000),
		chainComment(t, "owner", "plan", "plans/b.md", 1, "# b\n", 60000))
	env, dir := fetchEnv(t, f, trustOnly("owner"))
	_, err := Fetch(context.Background(), env, 1, "plan", "")
	if err == nil || !strings.HasPrefix(err.Error(), "artefact:") || !strings.Contains(err.Error(), "a.md") || !strings.Contains(err.Error(), "b.md") {
		t.Fatalf("err = %v; want an artefact: error naming both files", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "work", "plans")); err == nil {
		t.Error("something was written without --file")
	}
	if _, err := Fetch(context.Background(), env, 1, "plan", "b.md"); err != nil {
		t.Errorf("fetch with --file: %v", err)
	}
}

func TestFetchDoesNotOverwriteDifferentHash(t *testing.T) {
	f := forgeWith(t, chainComment(t, "owner", "spec", "specs/s.md", 1, "# chain\n", 60000))
	env, dir := fetchEnv(t, f, trustOnly("owner"))
	path := filepath.Join(dir, "work", "specs", "s.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("# local edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Fetch(context.Background(), env, 1, "spec", "")
	if err == nil || !strings.HasPrefix(err.Error(), "artefact:") {
		t.Fatalf("err = %v; want an artefact: error", err)
	}
	if data, _ := os.ReadFile(path); string(data) != "# local edit\n" {
		t.Errorf("file = %q; want it untouched", data)
	}
}

func TestFetchWithoutTrustFailsClosed(t *testing.T) {
	f := forgeWith(t, chainComment(t, "owner", "spec", "specs/s.md", 1, "# x\n", 60000))
	env, _ := fetchEnv(t, f, nil)
	if _, err := Fetch(context.Background(), env, 1, "spec", ""); err == nil {
		t.Fatal("Fetch without a trust function succeeded")
	}
}

// Classification: behaviour. Fails when a chain of only untrusted comments is dropped without its
// author being named: the spec wants every skipped version named in the output.
func TestFetchUntrustedOnlyChainNamesAuthor(t *testing.T) {
	f := forgeWith(t, chainComment(t, "mallory", "spec", "specs/s.md", 1, "# evil\n", 60000))
	got, dropped, err := Chains(context.Background(), f, 1, "spec", trustOnly("owner"))
	if err != nil || len(got) != 0 || len(dropped) != 1 || !strings.Contains(dropped[0], `"mallory"`) {
		t.Fatalf("Chains = %+v, %v, %v; want no chain and mallory in dropped", got, dropped, err)
	}
	env, _ := fetchEnv(t, f, trustOnly("owner"))
	_, ferr := Fetch(context.Background(), env, 1, "spec", "")
	if ferr == nil || !strings.Contains(ferr.Error(), "no complete trusted spec chain") ||
		!strings.Contains(ferr.Error(), "artefact: comments of \"mallory\" skipped (not trusted)") {
		t.Fatalf("err = %v; want the missing chain and mallory named", ferr)
	}
	if strings.Contains(ferr.Error(), "evil") {
		t.Errorf("err = %v; untrusted text reached the output", ferr)
	}
}

// Classification: behaviour. Fails when a successful fetch stops naming the author of another chain
// of the kind that had no trusted version.
func TestFetchSuccessNamesDroppedChainAuthor(t *testing.T) {
	f := forgeWith(t,
		chainComment(t, "owner", "spec", "specs/a.md", 1, "# a\n", 60000),
		chainComment(t, "mallory", "spec", "specs/b.md", 1, "# evil\n", 60000))
	env, _ := fetchEnv(t, f, trustOnly("owner"))
	out, err := Fetch(context.Background(), env, 1, "spec", "a.md")
	if err != nil || !strings.Contains(out, "written") || !strings.Contains(out, `comments of "mallory" skipped`) {
		t.Fatalf("out = %q, %v; want the write and mallory named", out, err)
	}
}
