package designmetrics

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/designmetrics"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

const (
	maxBody       = 60000
	ratchetPrefix = `<!-- lighthouse: {"ratchet_proposed":`
	ratchetSuffix = ` -->`
)

// ratchetLine is the machine line that says a ratchet was proposed for axis.
func ratchetLine(axis string) string {
	q, _ := json.Marshal(axis) // a string always encodes
	return ratchetPrefix + string(q) + "}" + ratchetSuffix
}

// ratchetAxes lists the axes of the ratchet lines in body.
func ratchetAxes(body string) []string {
	var out []string
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, ratchetPrefix) || !strings.HasSuffix(line, "}"+ratchetSuffix) {
			continue
		}
		var m struct {
			Axis string `json:"ratchet_proposed"`
		}
		raw := strings.TrimSuffix(strings.TrimPrefix(line, "<!-- lighthouse: "), ratchetSuffix)
		if json.Unmarshal([]byte(raw), &m) == nil && m.Axis != "" {
			out = append(out, m.Axis)
		}
	}
	return out
}

// newProposals returns the stable axes that no decision issue of this job, open or closed, has
// proposed a ratchet for yet.
func (r *round) newProposals(ctx context.Context) ([]string, error) {
	if len(r.verdict.Stable) == 0 {
		return nil, nil
	}
	var done []string
	for _, state := range []string{"open", "closed"} {
		issues, err := scheduled.FindDecisionIssue(ctx, r.env.Forge, Name, r.env.Repo.Labels.NeedsSession, state)
		if err != nil {
			return nil, fmt.Errorf("design-metrics: %w", err)
		}
		for _, is := range issues {
			done = append(done, ratchetAxes(is.Body)...)
		}
	}
	var out []string
	for _, axis := range r.verdict.Stable {
		if !slices.Contains(done, axis) {
			out = append(out, axis)
		}
	}
	return out, nil
}

// publish creates or updates the decision issue of this job.
func (r *round) publish(ctx context.Context, proposals []string) error {
	body := r.body(proposals)
	_, err := scheduled.PublishDecisionIssue(ctx, r.env.Forge, scheduled.Publish{
		Kind: Name, Title: "Ontwerpmetingen: opvallende verschuivingen", Label: r.env.Repo.Labels.NeedsSession,
		Warning: warning, Run: "run-" + r.env.RunID, Base: r.rr.Tree.SHA, Now: r.env.Now,
		Body: body, MaxBody: maxBody, CommentTitle: "Vorige ronde",
		Merge: func(live string) string { return keepRatchetLines(body, live) },
	})
	if err != nil {
		return fmt.Errorf("design-metrics: %w", err)
	}
	return nil
}

func warning(first string, scans int) string {
	return fmt.Sprintf("Dit issue wordt elke ronde ververst; eerste ronde %s, nu ronde %d. Beslis en sluit het issue.", first, scans)
}

// keepRatchetLines appends the ratchet lines of the live body that the new body lacks, so an
// update never forgets a proposal that was made.
func keepRatchetLines(body, live string) string {
	out := body
	for _, axis := range ratchetAxes(live) {
		if line := ratchetLine(axis); !strings.Contains(out, line) {
			out += "\n" + line + "\n"
		}
	}
	return out
}

// body is the content of the issue below its header.
func (r *round) body(proposals []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Ronde op `%s` (%s).\n", r.rr.Tree.Ref, r.rr.Tree.SHA)
	for _, f := range r.verdict.Notable {
		r.writeFinding(&b, f)
	}
	for _, axis := range proposals {
		fmt.Fprintf(&b, "\n## %s: stabiel\n\n%s\nDe as bleef %s binnen de drempel. Wat doen we? onderzoeken / aanvaarden als nieuwe stand / ratel maken.\n",
			axis, ratchetLine(axis), stableSpan(axis, r.cfg.StableRounds))
	}
	return b.String()
}

// stableSpan names what an axis stayed stable for: change amplification counts months, every
// other axis counts rounds.
func stableSpan(axis string, n int) string {
	if axis == (designmetrics.ChangeAmp{}).Name() {
		return fmt.Sprintf("%d maanden", n)
	}
	return fmt.Sprintf("%d ronden", n)
}

func (r *round) writeFinding(b *strings.Builder, f designmetrics.Finding) {
	title, d := f.Axis, findingDecimals(f.Axis)
	if f.Month != "" {
		title += " (" + f.Month + ")"
	}
	fmt.Fprintf(b, "\n## %s\n\n- Kopwaarde: %s\n- Basis: %s\n- Verschil: %s\n", title, num(f.Current, d), num(f.Base, d), signed(f.Current-f.Base, d))
	for _, res := range r.rr.Results {
		if res.Axis == f.Axis {
			for _, d := range res.Detail {
				fmt.Fprintf(b, "  - %s\n", d)
			}
		}
	}
	b.WriteString("\nWat doen we? onderzoeken / aanvaarden als nieuwe stand / ratel maken.\n")
}

// findingDecimals is the most decimals a finding of axis shows: a ratio below 1 needs three, or
// 0,041 would read 0,04.
func findingDecimals(axis string) int {
	if axis == (designmetrics.Duplication{}).Name() {
		return 3
	}
	return 2
}

// num formats v rounded to at most decimals decimals, trailing zeros dropped, with a decimal comma.
func num(v float64, decimals int) string {
	p := math.Pow(10, float64(decimals))
	s := strconv.FormatFloat(math.Round(v*p)/p, 'f', -1, 64)
	return strings.Replace(s, ".", ",", 1)
}

func signed(v float64, decimals int) string {
	if v > 0 {
		return "+" + num(v, decimals)
	}
	return num(v, decimals)
}
