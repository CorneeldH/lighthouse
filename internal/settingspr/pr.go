package settingspr

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/CorneeldH/lighthouse/internal/flock"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

// noValue stands in the PR table for a key that is not set.
const noValue = "—"

// CreatePR opens the pull request of the settings round of repo: under the lock it fetches,
// takes the round (an open settings PR of another machine included), runs the pack proof on the
// new base, brings origin/<default> in, pushes and opens the PR. With an open PR on the round it
// pushes and returns that PR without opening another. A refusal leaves the round as it was.
func CreatePR(ctx context.Context, d Deps, repo Repo) (PRInfo, error) {
	d = d.withDefaults()
	if repo.Root == "" {
		return PRInfo{}, errorf(http.StatusConflict, "%s has no checkout on this machine", repo.Slug)
	}
	loc, err := locate(repo.Root)
	if err != nil {
		return PRInfo{}, err
	}
	lock, err := lockRepo(loc)
	if err != nil {
		return PRInfo{}, err
	}
	defer func() { _ = flock.Release(lock) }()
	heads, err := d.Forge.PullHeads(ctx)
	if err != nil {
		return PRInfo{}, errorf(http.StatusBadGateway, "forge: %v", err)
	}
	r, err := openRound(ctx, d, loc, heads, false)
	if err != nil {
		return PRInfo{}, err
	}
	info, err := r.openPR(ctx, d, repo)
	if err != nil {
		return PRInfo{}, errors.Join(err, r.restore())
	}
	d.Status.update(repo.Slug, func(c *Cached) { c.PR, c.CheckedAt = &info, d.Now() })
	return info, nil
}

// openPR proves, catches up and pushes the round, then opens its PR unless it has one.
func (r *round) openPR(ctx context.Context, d Deps, repo Repo) (PRInfo, error) {
	if err := r.prove(d, repo); err != nil {
		return PRInfo{}, err
	}
	changes, err := r.changes()
	if err != nil {
		return PRInfo{}, err
	}
	if len(changes) == 0 {
		return PRInfo{}, errorf(http.StatusConflict, "the settings round %s changes nothing that origin/%s does not have", r.branch, r.loc.defaultBranch)
	}
	if err := r.push(); err != nil {
		return PRInfo{}, err
	}
	// The pushed commits stay, whatever happens on the forge.
	if err := r.mark(); err != nil {
		return PRInfo{}, err
	}
	if r.open != nil {
		return PRInfo{Number: r.open.Number, State: r.open.State}, nil
	}
	body, err := r.prBody(changes)
	if err != nil {
		return PRInfo{}, err
	}
	pr, err := d.Forge.CreatePR(ctx, forge.NewPR{
		Title: prTitle(changes), Body: body, Head: r.branch, Base: r.loc.defaultBranch,
	})
	if err != nil {
		return PRInfo{}, errorf(http.StatusBadGateway, "forge: open the pull request of %s: %v", r.branch, err)
	}
	return PRInfo{Number: pr.Number, State: pr.State, URL: pr.URL}, nil
}

// prove marks the round, then runs the pack proof on it when it holds origin/<default>, or on
// the new base with the catch-up when the base moved.
func (r *round) prove(d Deps, repo Repo) error {
	if err := r.mark(); err != nil {
		return err
	}
	holds, err := r.holdsBase()
	switch {
	case err != nil:
		return err
	case holds:
		return packProof(d, repo, r)
	}
	return r.catchUp(d, repo)
}

// holdsBase reports whether the round already holds origin/<default>.
func (r *round) holdsBase() (bool, error) {
	base := "origin/" + r.loc.defaultBranch
	_, code, err := r.work.exec("merge-base", "--is-ancestor", base, "HEAD")
	switch {
	case err != nil:
		return false, err
	case code > 1:
		return false, fmt.Errorf("git merge-base --is-ancestor %s HEAD exited %d", base, code)
	}
	return code == 0, nil
}

// lastPerKey is the last change of every key, in the order the keys first changed.
func lastPerKey(changes []change) []change {
	var out []change
	for _, c := range changes {
		i := slices.IndexFunc(out, func(o change) bool { return o.key == c.key })
		if i < 0 {
			out = append(out, c)
		} else {
			out[i] = c
		}
	}
	return out
}

// prTitle is `chore(settings): <key> = <value>` for one key, `chore(settings): <n> settings`
// for more.
func prTitle(changes []change) string {
	last := lastPerKey(changes)
	if len(last) == 1 {
		return last[0].subject()
	}
	return fmt.Sprintf("chore(settings): %d settings", len(last))
}

// prBody is `No issue: <reason>` and the table key, old, new, in the language of the round.
// Old is the value on origin/<default>.
func (r *round) prBody(changes []change) (string, error) {
	base, err := r.tomlAt("origin/" + r.loc.defaultBranch)
	if err != nil {
		return "", err
	}
	round, err := r.tomlAt("HEAD")
	if err != nil {
		return "", err
	}
	language, _ := lookup(round, "project.language").(string)
	var b strings.Builder
	fmt.Fprintf(&b, "No issue: %s\n\n", protocol.Heading("settings_pr_reason", language))
	fmt.Fprintf(&b, "| %s | %s | %s |\n|---|---|---|\n",
		protocol.Heading("settings_pr_key", language), protocol.Heading("settings_pr_old", language), protocol.Heading("settings_pr_new", language))
	for _, c := range lastPerKey(changes) {
		old := noValue
		if v := lookup(base, c.key); v != nil {
			if lit, err := tomlLiteral("", v); err == nil {
				old = lit
			}
		}
		next := noValue
		if !c.unset {
			next = c.lit
		}
		fmt.Fprintf(&b, "| %s | %s | %s |\n", cell(c.key), cell(old), cell(next))
	}
	return b.String(), nil
}

// cell is text as code in a markdown table cell; the dash of a missing value stays plain.
func cell(text string) string {
	if text == noValue {
		return text
	}
	return "`" + strings.ReplaceAll(text, "|", `\|`) + "`"
}

// tomlAt is lighthouse.toml at rev, decoded.
func (r *round) tomlAt(rev string) (map[string]any, error) {
	text, err := r.work.do("show", rev+":lighthouse.toml")
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	if _, err := toml.Decode(text, &doc); err != nil {
		return nil, fmt.Errorf("lighthouse.toml at %s: %w", rev, err)
	}
	return doc, nil
}
