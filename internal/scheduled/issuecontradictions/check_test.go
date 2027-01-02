package issuecontradictions

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

// Classification: io (real git in a temp repo, the real forge client against the fake GitHub of
// forgetest). The regression surface is what Check accepts: the shape of a candidate, and a quote
// held against the issue as Check reads it again from the forge, never the corpus. Every Check
// also asserts that nothing was written to the forge.

const (
	testRun = "contradictions-20261228T0700"
	// fieldBody is the body field of an issue of the fake forge.
	fieldBody = "body"
)

// comment seeds one comment on issue n, and its count in the issue.
func (r *rig) comment(n int, body string) {
	r.srv.Issues[n]["comments"] = 1
	r.srv.Comments = map[int][]map[string]any{n: {{"id": 1, fieldBody: body, "user": map[string]any{"login": "x"}}}}
}

// workRepo is a git repo whose one commit carries the headings file Finish reads.
func workRepo(t *testing.T) string {
	t.Helper()
	dir := gitRepo(t)
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "pack", "core", "headings.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".lighthouse"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".lighthouse", "headings.toml"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "-c", "user.name=t", "-c", "user.email=t@e", "commit", "-q", "-m", "headings")
	return dir
}

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func q(n int, quote string) quoted { return quoted{Number: n, Quote: quote} }

func cand(typ string, issues ...quoted) candidate {
	return candidate{Type: typ, Issues: issues, Summary: "Beide kunnen niet tegelijk."} // lighthouse: allow-language
}

// writeResult writes the result file of candidates into dir.
func writeResult(t *testing.T, dir string, cs ...candidate) {
	t.Helper()
	b, err := json.Marshal(result{Candidates: append([]candidate{}, cs...)})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, resultPath), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// check runs Check of a bound job on dir and asserts it wrote nothing.
func check(t *testing.T, r *rig, dir string) error {
	t.Helper()
	err := bind(t).Check(context.Background(), stageEnv(r, dir, testRun), dir)
	if len(r.srv.Posts) != 0 {
		t.Errorf("Check wrote to the forge: %+v", r.srv.Posts)
	}
	return err
}

// wantCheckErr asserts Check fails with an error that holds want.
func wantCheckErr(t *testing.T, r *rig, dir, want string) {
	t.Helper()
	err := check(t, r, dir)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("Check = %v, want an error holding %q", err, want)
	}
}

// Classification: behaviour. Fails if Check accepts a result whose quotes are in the title, the
// body and a last comment of the forge issues as rejected, or writes to the forge.
func TestCheckAcceptsLiteralQuotes(t *testing.T) {
	r := newRig(t)
	r.comment(2, "nee, juist niet")
	dir := workRepo(t)
	writeResult(t, dir, cand(typeOpposite, q(1, "body een"), q(2, "juist niet")), cand(typeDuplicate, q(2, "twee"), q(1, "een")))
	if err := check(t, r, dir); err != nil {
		t.Fatalf("Check: %v", err)
	}
}

// Classification: behaviour. Fails if Check lets through a candidate without issue numbers, with
// one issue, a zero number, the same issue twice, an unknown type, or without a summary.
func TestCheckRejectsCandidateWithoutNumbers(t *testing.T) {
	pair := cand(typeOpposite, q(1, "een"), q(2, "twee"))
	for want, cs := range map[string][]candidate{
		"names 0 issues":   {cand(typeOpposite)},
		"names 1 issues":   {cand(typeOpposite, q(1, "een"))},
		"without a number": {cand(typeOpposite, q(0, "een"), q(1, "een"))},
		"names #1 twice":   {cand(typeOpposite, q(1, "een"), q(1, "body een"))},
		"is not one of":    {cand("conflict", q(1, "een"), q(2, "twee"))},
		"has no summary":   {{Type: typeOpposite, Issues: pair.Issues}},
		// The same issues and type, named in another order, are the same candidate.
		"duplicate key 1,2|opposite": {pair, cand(typeOpposite, q(2, "twee"), q(1, "een"))},
	} {
		t.Run(want, func(t *testing.T) {
			r := newRig(t)
			dir := workRepo(t)
			writeResult(t, dir, cs...)
			wantCheckErr(t, r, dir, want)
		})
	}
}

// Classification: behaviour. Fails if Check lets through an issue of a candidate without a quote.
func TestCheckRejectsMissingQuote(t *testing.T) {
	r := newRig(t)
	dir := workRepo(t)
	writeResult(t, dir, cand(typeOpposite, q(1, "een"), q(2, " ")))
	wantCheckErr(t, r, dir, "#2 has no quote")
}

// Classification: security boundary. Fails if Check holds a quote against the corpus file (which
// the agent can edit, and which still has the old text here) instead of the issue as the forge
// has it now.
func TestCheckQuoteAgainstForgeNotCorpus(t *testing.T) {
	r := newRig(t)
	dir := workRepo(t)
	if err := os.WriteFile(filepath.Join(dir, ".git", "info", "exclude"), []byte(".lighthouse/run/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := stageEnv(r, dir, testRun)
	if err := bind(t).Stage(context.Background(), env, scheduled.Verdict{}); err != nil {
		t.Fatalf("Stage: %v", err)
	}
	r.srv.Issues[2][fieldBody] = "herschreven"
	corpus, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(corpusPath)))
	if err != nil || !strings.Contains(string(corpus), "body twee") {
		t.Fatalf("the staged corpus does not hold the old body: %v", err)
	}
	writeResult(t, dir, cand(typeOpposite, q(1, "body een"), q(2, "body twee")))
	wantCheckErr(t, r, dir, "the quote of #2 is not in")
}

// Classification: behaviour. Fails if Check holds a quote against the whole body instead of the
// body cut as the corpus cuts it: the agent never saw the text after the cut.
func TestCheckQuoteAfterCutFails(t *testing.T) {
	r := newRig(t)
	r.srv.Issues[2][fieldBody] = strings.Repeat("x", maxIssueBody) + " verborgen zin"
	dir := workRepo(t)
	writeResult(t, dir, cand(typeOpposite, q(1, "een"), q(2, "verborgen zin")))
	wantCheckErr(t, r, dir, "the quote of #2 is not in")
}

// Classification: behaviour. Fails if Check lets a candidate name a closed issue, an unknown one,
// or the decision issue of the job.
func TestCheckRejectsClosedUnknownAndDecisionIssue(t *testing.T) {
	for want, n := range map[string]int{"#3 is not open": 3, "read #4": 4, "#9 is the decision issue": 9} {
		t.Run(want, func(t *testing.T) {
			r := newRig(t)
			r.issue(3, "someone", "drie", "body drie")
			r.srv.Issues[3]["state"] = "closed"
			r.decision(9, "fp")
			dir := workRepo(t)
			writeResult(t, dir, cand(typeOpposite, q(1, "een"), q(n, "drie")))
			wantCheckErr(t, r, dir, want)
		})
	}
}

// Classification: behaviour. Fails if Check accepts another changed path next to the result, a
// result with keys outside the format, or an empty file.
func TestCheckRejectsBadResultFile(t *testing.T) {
	for want, body := range map[string]string{
		"unknown field":       `{"candidates": [], "marker": "x"}`,
		"no candidates list":  `{}`,
		"data after the JSON": `{"candidates": []} {}`,
	} {
		t.Run(want, func(t *testing.T) {
			r := newRig(t)
			dir := workRepo(t)
			if err := os.WriteFile(filepath.Join(dir, resultPath), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			wantCheckErr(t, r, dir, want)
		})
	}
	r := newRig(t)
	dir := workRepo(t)
	writeResult(t, dir)
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	wantCheckErr(t, r, dir, "want exactly one file")
}
