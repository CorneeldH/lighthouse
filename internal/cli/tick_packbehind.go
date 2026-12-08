package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/manifest"
	"github.com/CorneeldH/lighthouse/internal/pins"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/telemetry/collect"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// minorOf parses v (a leading `v` is allowed) and keeps only major.minor:
// patch is zero, prerelease and build are dropped.
func minorOf(v string) (pins.Version, error) {
	p, err := pins.ParseVersion(strings.TrimPrefix(v, "v"))
	if err != nil {
		return pins.Version{}, err
	}
	return pins.Version{Major: p.Major, Minor: p.Minor}, nil
}

// packBehind reports whether the installed pack (manifestVersion) is a minor or major
// behind the binary. A `dev` version on either side is never behind.
func packBehind(manifestVersion, binaryVersion string) (bool, error) {
	if manifestVersion == "dev" || binaryVersion == "dev" {
		return false, nil
	}
	m, err := minorOf(manifestVersion)
	if err != nil {
		return false, err
	}
	b, err := minorOf(binaryVersion)
	if err != nil {
		return false, err
	}
	return b.Compare(m) > 0, nil
}

const packBehindMarker = "<!-- lighthouse-pack-behind -->"

const packReleaseURL = "https://github.com/CorneeldH/lighthouse/releases/tag/"

func packFromMarker(v string) string {
	return "<!-- lighthouse-pack-from: " + withV(v) + " -->"
}

func packTargetMarker(v string) string {
	return "<!-- lighthouse-pack-target: " + withV(v) + " -->"
}

// packMarkerValue reads the value of the `from` or `target` machine line in body.
func packMarkerValue(body, name string) (string, bool) {
	prefix := "<!-- lighthouse-pack-" + name + ": "
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, prefix) && strings.HasSuffix(line, " -->") {
			return strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, prefix), " -->")), true
		}
	}
	return "", false
}

func packTitle(language, from, target string) string {
	if language == "nl" {
		return fmt.Sprintf("Pakket loopt achter: %s → %s", withV(from), withV(target))
	}
	return fmt.Sprintf("Pack is behind: %s → %s", withV(from), withV(target))
}

// packIssueText writes the title and body of the pack-behind issue. The criteria name no
// version, so a refreshed target does not break them.
func packIssueText(language, headingAC, from, target string) (title, body string) {
	from, target = withV(from), withV(target)
	title = packTitle(language, from, target)
	machine := packBehindMarker + "\n" + packFromMarker(from) + "\n" + packTargetMarker(target) + "\n"
	if language == "nl" {
		body = fmt.Sprintf("Het geïnstalleerde lighthouse-pakket in deze repo is %s, de binary is %s.\n\n"+
			"De skills komen uit de repo, niet uit de binary: fixes uit de nieuwere versies komen zo niet aan. "+
			"Zie de release notes van [%s](%s%s) en [%s](%s%s).\n\n"+
			"Vervolgstap: sleep dit issue naar `Controller` voor een run van `/lighthouse-upgrade`, of draai "+
			"`/lighthouse-upgrade` (of `lighthouse init --upgrade`) zelf. De controller-modus werkt alleen als "+
			"`.claude/skills/lighthouse-upgrade/SKILL.md` (Codex: `.agents/skills/lighthouse-upgrade/SKILL.md`) een "+
			"sectie `## Controller run` heeft; zonder die sectie draai je `/lighthouse-upgrade` of "+
			"`lighthouse init --upgrade` zelf in plaats van het issue naar `Controller` te slepen.\n\n"+
			"### %s\n\n"+
			"- [ ] `.lighthouse/manifest.toml` staat op een hogere minor dan de `from` in de machineregel\n"+
			"- [ ] de testgate is groen (of is niet ingesteld, en dat staat in de PR)\n"+
			"- [ ] `lighthouse check-instructions` is groen\n\n%s",
			from, target, from, packReleaseURL, from, target, packReleaseURL, target, headingAC, machine)
		return title, body
	}
	body = fmt.Sprintf("The installed lighthouse pack in this repo is %s, the binary is %s.\n\n"+
		"The skills come from the repo, not from the binary: fixes in the newer versions do not reach it this way. "+
		"See the release notes of [%s](%s%s) and [%s](%s%s).\n\n"+
		"Next step: drag this issue to `Controller` for a run of `/lighthouse-upgrade`, or run "+
		"`/lighthouse-upgrade` (or `lighthouse init --upgrade`) yourself. The controller mode works only when "+
		"`.claude/skills/lighthouse-upgrade/SKILL.md` (Codex: `.agents/skills/lighthouse-upgrade/SKILL.md`) has a "+
		"`## Controller run` section; without it, run `/lighthouse-upgrade` or "+
		"`lighthouse init --upgrade` yourself instead of dragging the issue to `Controller`.\n\n"+
		"### %s\n\n"+
		"- [ ] `.lighthouse/manifest.toml` is on a higher minor than the `from` in the machine line\n"+
		"- [ ] the test gate is green (or is not configured, and the PR says so)\n"+
		"- [ ] `lighthouse check-instructions` is green\n\n%s",
		from, target, from, packReleaseURL, from, target, packReleaseURL, target, headingAC, machine)
	return title, body
}

// packRefresh brings an existing issue body to a new target: the title and the text before
// the criteria heading are rewritten, the criteria section (heading up to the first machine
// line) stays literal and `from` stays. Without the heading, or without a `from` line, only the
// `target` line changes; without a `from` line the title is returned empty.
func packRefresh(language, headingAC, body, target string) (title, newBody string) {
	from, hasFrom := packMarkerValue(body, "from")
	if hasFrom {
		title = packTitle(language, from, target)
	}
	head := "### " + headingAC
	i := strings.Index(body, head)
	if !hasFrom || i < 0 || (i > 0 && body[i-1] != '\n') {
		lines := strings.Split(body, "\n")
		for k, line := range lines {
			if strings.HasPrefix(strings.TrimSpace(line), "<!-- lighthouse-pack-target: ") {
				lines[k] = packTargetMarker(target)
			}
		}
		return title, strings.Join(lines, "\n")
	}
	criteria := body[i:]
	if j := strings.Index(criteria, packBehindMarker); j >= 0 {
		criteria = criteria[:j]
	}
	_, fresh := packIssueText(language, headingAC, from, target)
	k := strings.Index(fresh, head)
	m := strings.Index(fresh, packBehindMarker)
	return title, fresh[:k] + criteria + fresh[m:]
}

// packCheckEvery is how often the tick compares the pack of each repo with the binary.
const packCheckEvery = time.Hour

// lastPackCheckFile is the file under <state>/telemetry that holds the moment of the last
// pack look, successful or not.
const lastPackCheckFile = "last-pack-check"

// packGitTimeout bounds each git call of originManifestVersion.
const packGitTimeout = time.Minute

// errFetchOrigin marks a failed `git fetch origin`: unlike a missing or unreadable manifest,
// it is a failure of the tick.
var errFetchOrigin = errors.New("git fetch origin failed")

// originManifestVersion is the version of .lighthouse/manifest.toml on origin/<defaultBranch>
// of the clone at dir, after a fetch of that branch; the worktree is never read. A failed fetch
// wraps errFetchOrigin; a missing manifest, invalid TOML or no version is another error.
func originManifestVersion(ctx context.Context, run workplace.Runner, dir, defaultBranch string) (string, error) {
	_, code, err := run(ctx, packGitTimeout, "git", "-C", dir, "fetch", "-q", "origin", defaultBranch)
	if err != nil {
		return "", fmt.Errorf("%w: %v", errFetchOrigin, err)
	}
	if code != 0 {
		return "", fmt.Errorf("%w: %s exited %d", errFetchOrigin, defaultBranch, code)
	}
	ref := "origin/" + defaultBranch + ":" + manifest.Path
	out, code, err := run(ctx, packGitTimeout, "git", "-C", dir, "show", ref)
	if err != nil {
		return "", fmt.Errorf("git show %s: %w", ref, err)
	}
	if code != 0 {
		return "", fmt.Errorf("no %s on origin/%s", manifest.Path, defaultBranch)
	}
	return manifest.ParseVersion([]byte(out))
}

// proposePackUpgrades keeps, in each repo whose pack on origin is a minor or more behind this
// binary, one open pack-behind issue (on the board at To do). It runs at most once an hour and
// writes the moment also after a failed look; a dev binary does nothing and logs nothing. A
// repo without a forge this tick or whose fetch fails is a failure; a repo whose manifest is
// missing, dev or unreadable is one log line. Each repo goes on after another one failed.
func proposePackUpgrades(ctx context.Context, env tickEnv, repos []repoconfig.Repo, ticked map[string]forge.Forge,
	errOut io.Writer) (failed bool) {
	binary := env.binaryVersion()
	if binary == "dev" {
		return false
	}
	stateDir, err := collect.StateDir(env.Getenv)
	if err != nil {
		_, _ = fmt.Fprintf(errOut, "lighthouse: pack upgrade: %s\n", oneLine(err))
		return true
	}
	now := env.now()
	if last := readTimeFile(stateDir, lastPackCheckFile); !last.IsZero() && now.Sub(last) < packCheckEvery {
		return false
	}
	defer func() {
		if !writePackCheck(stateDir, now, errOut) {
			failed = true
		}
	}()
	if _, err := minorOf(binary); err != nil {
		_, _ = fmt.Fprintf(errOut, "lighthouse: pack upgrade: binary version %s: %s\n", binary, oneLine(err))
		return true
	}
	for _, repo := range repos {
		if proposePackUpgrade(ctx, env, repo, ticked, binary, errOut) {
			failed = true
		}
	}
	return failed
}

// writePackCheck records now as the moment of the last pack look; false when that failed, after
// one log line.
func writePackCheck(stateDir string, now time.Time, errOut io.Writer) bool {
	err := workplace.WriteFileAtomic(filepath.Join(stateDir, "telemetry", lastPackCheckFile),
		[]byte(now.UTC().Format(time.RFC3339Nano)+"\n"))
	if err != nil {
		_, _ = fmt.Fprintf(errOut, "lighthouse: pack upgrade: %s: %s\n", lastPackCheckFile, oneLine(err))
	}
	return err == nil
}

// proposePackUpgrade is proposePackUpgrades for one repo; failed reports a failure.
func proposePackUpgrade(ctx context.Context, env tickEnv, repo repoconfig.Repo, ticked map[string]forge.Forge,
	binary string, errOut io.Writer) (failed bool) {
	logf := func(format string, args ...any) {
		_, _ = fmt.Fprintf(errOut, "lighthouse: pack upgrade: %s: %s\n", repo.Slug, oneLine(fmt.Errorf(format, args...)))
	}
	f, ok := ticked[repo.Slug]
	if !ok {
		_, _ = fmt.Fprintf(errOut, "lighthouse: pack upgrade: %s has no forge this tick\n", repo.Slug)
		return true
	}
	packVersion, err := originManifestVersion(ctx, env.runner(), repo.Dir, repo.DefaultBranch)
	if err != nil {
		logf("%w", err)
		return errors.Is(err, errFetchOrigin)
	}
	if packVersion == "dev" {
		logf("manifest version is dev: skipped")
		return false
	}
	behind, err := packBehind(packVersion, binary)
	if err != nil {
		logf("manifest version %s: %w", packVersion, err)
		return false
	}
	if !behind {
		return false
	}
	found, err := f.FindByMarker(ctx, packBehindMarker)
	if err != nil {
		logf("%w", err)
		return true
	}
	heading := protocol.Heading("acceptance_criteria", repo.Language)
	top, closed := splitPackIssues(found)
	if top != nil {
		return refreshPackIssue(ctx, f, top, repo, heading, binary, logf)
	}
	for _, it := range closed {
		if packDeclined(it.Body, packVersion, binary) {
			return false
		}
	}
	return createPackIssue(ctx, f, repo, heading, packVersion, binary, logf)
}

// splitPackIssues returns the newest open issue among found, and the closed ones; a PR is skipped.
func splitPackIssues(found []forge.Item) (top *forge.Item, closed []forge.Item) {
	for i, it := range found {
		switch {
		case it.IsPR:
		case it.State == "open":
			if top == nil || it.Number > top.Number {
				top = &found[i]
			}
		default:
			closed = append(closed, it)
		}
	}
	return top, closed
}

// refreshPackIssue rewrites the open issue top when its target is below binary; failed reports a failure.
func refreshPackIssue(ctx context.Context, f forge.Forge, top *forge.Item, repo repoconfig.Repo, heading, binary string,
	logf func(string, ...any)) (failed bool) {
	if !packTargetBelow(top.Body, binary) {
		return false
	}
	title, body := packRefresh(repo.Language, heading, top.Body, binary)
	edit := forge.IssueEdit{Body: &body}
	if title != "" {
		edit.Title = &title
	}
	if _, err := f.EditIssue(ctx, top.Number, edit); err != nil {
		logf("#%d: %w", top.Number, err)
		return true
	}
	return false
}

// createPackIssue opens the rolling issue and puts it on the board; failed reports a failure.
func createPackIssue(ctx context.Context, f forge.Forge, repo repoconfig.Repo, heading, packVersion, binary string,
	logf func(string, ...any)) (failed bool) {
	title, body := packIssueText(repo.Language, heading, packVersion, binary)
	issue, err := f.CreateIssue(ctx, forge.NewIssue{Title: title, Body: body})
	if err != nil {
		logf("%w", err)
		return true
	}
	item, err := f.AddToBoard(ctx, issue.Number)
	if err == nil {
		err = f.SetStatus(ctx, item, "To do")
	}
	if err != nil {
		logf("#%d stays off the board: %w", issue.Number, err)
		return true
	}
	return false
}

// packTargetBelow reports whether the target line of body is on a lower minor than binary. A
// missing or unreadable target is not below: the step does not rewrite an issue it cannot read.
func packTargetBelow(body, binary string) bool {
	target, ok := packMarkerValue(body, "target")
	if !ok {
		return false
	}
	below, err := packBehind(target, binary)
	return err == nil && below
}

// packDeclined reports whether a closed issue with body holds a new one back: the pack is not
// past its from minor and the binary not past its target minor. Without a readable from and
// target it holds nothing back.
func packDeclined(body, packVersion, binary string) bool {
	from, okFrom := packMarkerValue(body, "from")
	target, okTarget := packMarkerValue(body, "target")
	if !okFrom || !okTarget {
		return false
	}
	fm, errFrom := minorOf(from)
	tm, errTarget := minorOf(target)
	pm, errPack := minorOf(packVersion)
	bm, errBinary := minorOf(binary)
	if err := errors.Join(errFrom, errTarget, errPack, errBinary); err != nil {
		return false
	}
	return pm.Compare(fm) <= 0 && bm.Compare(tm) <= 0
}
