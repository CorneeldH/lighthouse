package coconut

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/gitpath"
	"github.com/CorneeldH/lighthouse/internal/kpi"
	"github.com/CorneeldH/lighthouse/internal/levelreport"
	"github.com/CorneeldH/lighthouse/internal/worktreeroot"
)

const reasonNoTranscripts = "no transcript directory on this machine"

// Build reads the level report of root and the skill loads from the transcripts on this machine,
// and assesses them over the period from opts.Since (zero: from the install) to now. A machine
// without transcripts is no error: the skills are then unmeasured, with the reason.
func Build(root string, opts Options, now time.Time) (Report, error) {
	lr, err := levelreport.Build(root, opts.Since)
	if err != nil {
		return Report{}, err
	}
	in := Inputs{Level: lr}
	if lr.Installed {
		since := transcriptSince(opts.Since, lr.Since)
		if in.SkillLoads, in.SkillsUnmeasured, err = skillLoads(root, opts.TranscriptDir, since); err != nil {
			return Report{}, err
		}
		in.Sections = sectionSamples(opts, root, parseTime(lr.Since), now)
		from := historySince(opts.Since, lr.Since)
		in.Tests = testHistory(contextOf(opts), root, from)
		readSkillCost(contextOf(opts), root, from, &in)
		in.Recorded = recordedGates()
		h := gateRuns(contextOf(opts), root, from)
		in.GateRuns, in.EverRan, in.RunsRecordedSince, in.GateRunsUnmeasured = h.totals, h.ever, h.since, h.unmeasured
	}
	return Assess(in, opts.Since, now), nil
}

// sectionSamples reads the merged PRs of the period and has Codex judge a sample of each required
// section. Whatever cannot be done (no forge, no Codex, a forge without the report calls, an
// error) is a reason on every section, never a measured zero.
func sectionSamples(opts Options, root string, installed, now time.Time) map[string]SectionSample {
	if opts.Forge == nil {
		return sectionsUnmeasured(noForgeReason(opts.ForgeErr))
	}
	j, reason := newJudge(root)
	if j == nil {
		return sectionsUnmeasured(reason)
	}
	ctx := contextOf(opts)
	since := opts.Since
	if since.IsZero() {
		since = installed
	}
	// Only a quarter back: a search over a longer period fails above 1000 results.
	since = latest(since, now.AddDate(0, 0, -sampleWindowDays))
	prs, err := opts.Forge.MergedPRs(ctx, since, now)
	switch {
	case errors.Is(err, forge.ErrReportUnsupported):
		return sectionsUnmeasured(reasonNotOnForge)
	case err != nil:
		return sectionsUnmeasured("merged PRs not readable: " + err.Error())
	}
	return SampleSections(ctx, prs, j, func(ctx context.Context, pr int) ([]string, error) {
		return ChangelogFragments(ctx, opts.Forge, pr)
	})
}

// contextOf is the context of the run.
func contextOf(opts Options) context.Context {
	if opts.Ctx == nil {
		return context.Background()
	}
	return opts.Ctx
}

// noForgeReason is "no forge access", with the cause of the failed open when it is known.
func noForgeReason(err error) string {
	if err == nil {
		return reasonNoForge
	}
	return reasonNoForge + ": " + err.Error()
}

// historySince is the asked since, else the install: the gate runs before it are not counted.
func historySince(since time.Time, installed string) time.Time {
	if since.IsZero() {
		return parseTime(installed)
	}
	return since
}

// sampleWindowDays is how far back the section sample reads merged PRs: one quarter, the period
// of the scheduled job. The gate-history read is not bounded by it.
const sampleWindowDays = 92

// latest is the later of a and b.
func latest(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// newJudge is the judge of a run; tests replace it.
var newJudge = NewCodexJudge

// transcriptSince is the YYYY-MM-DD the transcripts count from: the asked since, else the
// install; nil when neither is known.
func transcriptSince(since time.Time, installed string) *string {
	if since.IsZero() {
		since = parseTime(installed)
	}
	if since.IsZero() {
		return nil
	}
	day := since.UTC().Format(time.DateOnly)
	return &day
}

// skillLoads counts the skill loads in the transcript directories of root, or gives the reason
// they are not measured.
func skillLoads(root, explicitDir string, since *string) (map[string]int, string, error) {
	dirs, err := transcriptDirs(root, explicitDir)
	if err != nil {
		return nil, "", err
	}
	loads, err := kpi.SkillLoads(dirs, since)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, reasonNoTranscripts, nil
	}
	return loads, "", err
}

// transcriptDirs is explicitDir alone when set; else the default directory of the checkout and
// every project directory whose name starts with a prefix of this repo, so also the directories
// of worktrees that are removed by now.
func transcriptDirs(root, explicitDir string) ([]string, error) {
	if explicitDir != "" {
		return []string{explicitDir}, nil
	}
	def, err := kpi.TranscriptDirOf(root)
	if err != nil {
		return nil, err
	}
	prefixes, err := repoPrefixes(root)
	if err != nil {
		return nil, err
	}
	dirs, err := kpi.TranscriptDirsWithPrefix(prefixes)
	if err != nil {
		return nil, err
	}
	dirs = append(dirs, def)
	slices.Sort(dirs)
	return slices.Compact(dirs), nil
}

// repoPrefixes gathers the paths transcriptPrefixes needs from git, lighthouse.toml and $HOME.
func repoPrefixes(root string) ([]string, error) {
	main, err := worktreeroot.MainCheckout(root)
	if err != nil {
		main = root
	}
	main = realPath(main)
	wtValue, err := worktreeRootValue(root)
	if err != nil {
		return nil, err
	}
	out, err := exec.Command("git", "-C", root, "worktree", "list", "--porcelain").Output()
	if err != nil {
		return nil, fmt.Errorf("git worktree list in %s: %w", root, err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	wtRoot := realPath(worktreeroot.Resolve(main, wtValue))
	return transcriptPrefixes(main, wtRoot, realPath(home), linkedWorktrees(string(out))), nil
}

// worktreeRootValue is `worktree.root` from the lighthouse.toml of root; empty without the file.
func worktreeRootValue(root string) (string, error) {
	path := filepath.Join(root, "lighthouse.toml")
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	cfg, err := config.Load(path)
	if err != nil {
		return "", err
	}
	v, err := config.Lookup(cfg, "worktree.root")
	if err != nil {
		return "", err
	}
	s, _ := v.(string)
	return s, nil
}

// transcriptPrefixes are the paths whose project directories belong to this repo: the main
// checkout, the worktree root when it is or lies inside the main checkout (an absolute root
// outside it may be shared by several repos), and the parent of each linked worktree. A path that
// is, or lies above, the parent of the main checkout, or that is $HOME or lies above it, is left
// out: such a prefix would sweep in every repo beside this one. Sorted, without duplicates.
func transcriptPrefixes(main, wtRoot, home string, linked []string) []string {
	candidates := []string{main}
	if coversOrIs(main, wtRoot) {
		candidates = append(candidates, wtRoot)
	}
	for _, wt := range linked {
		candidates = append(candidates, filepath.Dir(wt))
	}
	mainParent := filepath.Dir(main)
	var out []string
	for _, p := range candidates {
		if p == "" || coversOrIs(p, mainParent) || coversOrIs(p, home) {
			continue
		}
		out = append(out, p)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// coversOrIs reports whether path is dir or lies above it.
func coversOrIs(path, dir string) bool {
	return path == dir || worktreeroot.Contains(path, dir)
}

// linkedWorktrees are the paths in `git worktree list --porcelain` output, without the first
// entry: that is the main checkout.
func linkedWorktrees(porcelain string) []string {
	var paths []string
	for _, ln := range strings.Split(porcelain, "\n") {
		if p, ok := strings.CutPrefix(ln, "worktree "); ok {
			paths = append(paths, gitpath.Native(p))
		}
	}
	if len(paths) == 0 {
		return nil
	}
	return paths[1:]
}

// realPath is path with its symlinks resolved, or path itself when that fails.
func realPath(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	return path
}
