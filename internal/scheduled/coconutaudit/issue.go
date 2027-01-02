package coconutaudit

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/coconut"
	"github.com/CorneeldH/lighthouse/internal/designmetrics"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

const (
	maxBody         = 60000
	candidatePrefix = `<!-- lighthouse: {"candidate_proposed":`
	candidateSuffix = ` -->`
	question        = "Wat doen we? uitzetten op light / opheffen / houden."
)

// candidateLine is the machine line that says name was proposed as a candidate.
func candidateLine(name string) string {
	q, _ := json.Marshal(name) // a string always encodes
	return candidatePrefix + string(q) + "}" + candidateSuffix
}

// candidateNames lists the names of the candidate lines in body.
func candidateNames(body string) []string {
	var out []string
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, candidatePrefix) || !strings.HasSuffix(line, "}"+candidateSuffix) {
			continue
		}
		var m struct {
			Name string `json:"candidate_proposed"`
		}
		raw := strings.TrimSuffix(strings.TrimPrefix(line, "<!-- lighthouse: "), candidateSuffix)
		if json.Unmarshal([]byte(raw), &m) == nil && m.Name != "" {
			out = append(out, m.Name)
		}
	}
	return out
}

// newCandidates returns the candidates of rep that no decision issue of this job, open or
// closed, has proposed yet.
func newCandidates(ctx context.Context, env scheduled.Env, rep coconut.Report) ([]coconut.Part, error) {
	var done []string
	for _, state := range []string{"open", "closed"} {
		issues, err := scheduled.FindDecisionIssue(ctx, env.Forge, Name, env.Repo.Labels.NeedsSession, state)
		if err != nil {
			return nil, fmt.Errorf("coconut-audit: %w", err)
		}
		for _, is := range issues {
			done = append(done, candidateNames(is.Body)...)
		}
	}
	var out []coconut.Part
	for _, p := range candidates(rep) {
		if p = unproposed(p, done); p.Proposal != "" || len(p.Candidates) > 0 {
			out = append(out, p)
		}
	}
	return out, nil
}

// unproposed strips from p what the done names already proposed: its proposal, and each flagged
// PR under its own section:<name>#<pr> name.
func unproposed(p coconut.Part, done []string) coconut.Part {
	if slices.Contains(done, p.Name) {
		p.Proposal = ""
	}
	var prs []coconut.Candidate
	for _, c := range p.Candidates {
		if !slices.Contains(done, sectionKey(p.Name, c.PR)) {
			prs = append(prs, c)
		}
	}
	p.Candidates = prs
	return p
}

// publish creates or updates the decision issue of this job.
func publish(ctx context.Context, env scheduled.Env, rep coconut.Report, parts []coconut.Part) error {
	tree, err := designmetrics.ResolveTree(ctx, designmetrics.NewGit(env.Run, env.Repo.Dir), env.Repo.DefaultBranch)
	if err != nil {
		return fmt.Errorf("coconut-audit: %w", err)
	}
	body := render(rep, parts)
	_, err = scheduled.PublishDecisionIssue(ctx, env.Forge, scheduled.Publish{
		Kind: Name, Title: "Kokosnootaudit: kandidaten om te snoeien", Label: env.Repo.Labels.NeedsSession,
		Warning: warning, Run: "run-" + env.RunID, Base: tree.SHA, Now: env.Now,
		Body: body, MaxBody: maxBody, CommentTitle: "Vorige ronde",
		Merge: func(live string) string { return keepCandidateLines(body, live) },
	})
	if err != nil {
		return fmt.Errorf("coconut-audit: %w", err)
	}
	return nil
}

func warning(first string, scans int) string {
	return fmt.Sprintf("Dit issue wordt elke ronde ververst; eerste ronde %s, nu ronde %d. Beslis en sluit het issue.", first, scans)
}

// keepCandidateLines appends the candidate lines of the live body that the new body lacks, so an
// update never forgets a proposal that was made.
func keepCandidateLines(body, live string) string {
	out := body
	for _, name := range candidateNames(live) {
		if line := candidateLine(name); !strings.Contains(out, line) {
			out += "\n" + line + "\n"
		}
	}
	return out
}

// render is the content of the issue below its header.
func render(rep coconut.Report, parts []coconut.Part) string {
	var b strings.Builder
	fmt.Fprintf(&b, "De kokosnootaudit stelt alleen voor; een mens beslist.\n\nPeriode: sinds %s, geteld sinds %s (%d gemeten dagen).\n",
		rep.Since, rep.CountedSince, rep.MeasuredDays)
	for _, p := range parts {
		fmt.Fprintf(&b, "\n## %s\n\n- Soort: %s\n- Stand: %s\n- Draaide: %s\n- Ving: %s\n- Voorkomt: %s\n",
			p.Name, p.Kind, p.Stand, measure(p.Ran), measure(p.Caught), p.Prevents)
		if p.Proposal != "" {
			fmt.Fprintf(&b, "\n%s\n", candidateLine(p.Name))
		}
		writeSample(&b, p)
		fmt.Fprintf(&b, "\n%s\n", question)
	}
	return b.String()
}

// writeSample lists the PRs a sample flagged for p, each with the judge's reason and its own
// machine line. It is evidence for a human, never a proposal to turn p off.
func writeSample(b *strings.Builder, p coconut.Part) {
	if len(p.Candidates) == 0 {
		return
	}
	b.WriteString("\nDe steekproef markeerde deze PR's als alleen vorm:\n\n")
	for _, c := range p.Candidates {
		fmt.Fprintf(b, "- #%d: %s\n%s\n", c.PR, safeReason(c.Reason), candidateLine(sectionKey(p.Name, c.PR)))
	}
	if p.Note != "" {
		fmt.Fprintf(b, "\nLet op: %s\n", p.Note)
	}
}

// safeReason is a judge reason (text shaped by PR content) for the issue body: one line, cut,
// with no live @mention and no markup that could open a machine line.
func safeReason(s string) string {
	s = coconut.CleanReason(s)
	s = strings.ReplaceAll(s, "<", "&lt;")
	return strings.ReplaceAll(s, "@", "@\u200b")
}

// measure is the text of a measure: its value, or why it is unmeasured.
func measure(m coconut.Measure) string {
	switch {
	case m.Value != nil:
		return fmt.Sprint(*m.Value)
	case m.Unmeasured != "":
		return "niet gemeten (" + m.Unmeasured + ")"
	}
	return "niet gemeten"
}

// sectionKey is the candidate_proposed name of one flagged PR of a section.
func sectionKey(name string, pr int) string { return fmt.Sprintf("section:%s#%d", name, pr) }
