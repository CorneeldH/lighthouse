package complexity

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/gate"
	"github.com/CorneeldH/lighthouse/internal/importcheck"
	"github.com/CorneeldH/lighthouse/internal/manifest"
)

// Options is what Run, Show and Tighten need. An empty Langs means the languages of the packs
// in .lighthouse/manifest.toml; a language without an entry in Measure gets the real measurement.
type Options struct {
	Root    string
	Langs   []Lang // lighthouse: allow-language
	Measure map[Lang]func(root string, env Env) ([]Score, []UncheckedError, error)
	// RequireTight makes Run red when a measured counter dropped below its baseline, so the
	// baseline is lowered in the same PR (lighthouse complexity tighten).
	RequireTight bool
}

const (
	exitGreen = 0
	exitRed   = 1
	// maxHard is the number of hard findings shown before the rest is summarised.
	maxHard = 20
	// uncheckedPrefix starts every line on stderr about something that could not be checked.
	uncheckedPrefix = "complexity: COULD NOT CHECK — "
)

var counterAxes = []Axis{Cyclomatic, Cognitive, RepeatedStrings}

// missingRepeatedHint is the hint for a baseline section without the repeated_strings key.
const missingRepeatedHint = "no baseline for %s.repeated_strings: run lighthouse init --upgrade, then lighthouse complexity tighten"

func counterKey(a Axis) string {
	switch a {
	case Cyclomatic:
		return keyCyclomatic
	case RepeatedStrings:
		return keyRepeated
	}
	return keyCognitive
}

func (c Counts) get(a Axis) int {
	switch a {
	case Cyclomatic:
		return c.CyclomaticOver10
	case RepeatedStrings:
		return c.RepeatedStrings
	}
	return c.CognitiveOver15
}

// has says whether the baseline holds a value for a; only repeated_strings is optional.
func (c Counts) has(a Axis) bool {
	return a != RepeatedStrings || c.HasRepeatedStrings
}

func (c *Counts) set(a Axis, n int) {
	switch a {
	case Cyclomatic:
		c.CyclomaticOver10 = n
	case RepeatedStrings:
		c.RepeatedStrings = n
		c.HasRepeatedStrings = true
	default:
		c.CognitiveOver15 = n
	}
}

func hardLimit(a Axis) int {
	if a == Cyclomatic {
		return HardCyclomatic
	}
	return HardCognitive
}

// session is one measurement of the active languages of a repository.
type session struct {
	root      string
	env       Env
	langs     []Lang // lighthouse: allow-language
	scores    []Score
	unchecked []UncheckedError
}

// open resolves the root and the languages and measures them. When ok is false, code is the
// final exit code and the reason is already on stderr.
func open(o Options, env Env) (s session, code int, ok bool) {
	env = env.withDefaults("")
	root, err := filepath.Abs(o.Root)
	if err == nil {
		root, err = filepath.EvalSymlinks(root)
	}
	if err != nil {
		return s, couldNotCheck(env, err), false
	}
	env = env.withDefaults(root)
	env.deadline = time.Now().Add(execTimeout)
	langs, err := activeLangs(root, o.Langs) // lighthouse: allow-language
	if errors.Is(err, fs.ErrNotExist) {
		_, _ = fmt.Fprintln(env.Stderr, "complexity: no "+manifest.Path+": no language to check")
		return s, exitGreen, false
	}
	if err != nil {
		return s, couldNotCheck(env, err), false
	}
	s = session{root: root, env: env, langs: langs}
	for _, l := range langs {
		measure := o.Measure[l]
		if measure == nil {
			measure = defaultMeasure[l]
		}
		scores, unchecked, err := measure(root, env)
		if err != nil {
			unchecked = append(unchecked, UncheckedError{Lang: l, Reason: err.Error()})
		}
		s.scores = append(s.scores, scores...)
		s.unchecked = append(s.unchecked, unchecked...)
	}
	return s, exitGreen, true
}

// couldNotCheck writes the reason to stderr, keeps it in the sink and returns exit 3.
func couldNotCheck(env Env, err error) int {
	_, _ = fmt.Fprintln(env.Stderr, uncheckedPrefix+err.Error())
	env.Sink.addUnchecked(err.Error())
	return gate.Unchecked
}

// packLangs maps a pack to the language it measures.
var packLangs = map[string]Lang{"go": LangGo, "node": LangNode, "expo": LangNode} // lighthouse: allow-language

// manifestLangs reads the languages of the packs in the manifest as internal/importcheck does:
// go is go, node and expo are node, other packs are ignored. A missing manifest gives an error
// for which errors.Is(err, fs.ErrNotExist) holds.
func manifestLangs(root string) ([]Lang, error) { // lighthouse: allow-language
	m, err := manifest.Read(root)
	if err != nil {
		return nil, err
	}
	var out []Lang
	for _, pk := range m.Packages {
		if l, ok := packLangs[pk]; ok {
			out = append(out, l)
		}
	}
	return out, nil
}

// activeLangs returns explicit, or the languages of the manifest when it is empty,
// deduplicated and in the order go, node.
func activeLangs(root string, explicit []Lang) ([]Lang, error) { // lighthouse: allow-language
	langs := explicit // lighthouse: allow-language
	if len(langs) == 0 {
		var err error
		if langs, err = manifestLangs(root); err != nil {
			return nil, err
		}
	}
	want := map[Lang]bool{}
	for _, l := range langs {
		if l != LangGo && l != LangNode {
			return nil, fmt.Errorf("unknown language %q", l)
		}
		want[l] = true
	}
	var out []Lang
	for _, l := range baselineLangs {
		if want[l] {
			out = append(out, l)
		}
	}
	return out, nil
}

var defaultMeasure = map[Lang]func(root string, env Env) ([]Score, []UncheckedError, error){
	LangGo:   measureGoRepo,
	LangNode: measureNodeRepo,
}

// measureGoRepo measures the Go files git tracks in root, and the new files git does not
// ignore: an agent that wrote a file without `git add` is measured too.
func measureGoRepo(root string, env Env) ([]Score, []UncheckedError, error) {
	tracked, err := gitFiles(root, env)
	if err != nil {
		return nil, nil, err
	}
	present, err := existingFiles(root, GoFiles(tracked))
	if err != nil {
		return nil, nil, err
	}
	scores, err := MeasureGo(root, present)
	return scores, nil, err
}

// gitFiles lists the files git tracks in dir and the new ones it does not ignore, relative to dir
// and slash-separated.
func gitFiles(dir string, env Env) ([]string, error) {
	stdout, stderr, code, err := env.exec(dir, []string{"git", "ls-files", "-z", "--cached", "--others", "--exclude-standard"}, nil)
	if err == nil && code != 0 {
		err = fmt.Errorf("exit %d: %s", code, firstLine(stderr))
	}
	if err != nil {
		return nil, fmt.Errorf("git ls-files: %w", err)
	}
	var files []string
	for _, f := range strings.Split(string(stdout), "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}
	return files, nil
}

// existingFiles drops the files that are gone from disk, such as a tracked file deleted without
// staging. Any other stat error is returned, so it never becomes a silent green.
func existingFiles(root string, files []string) ([]string, error) {
	var out []string
	for _, f := range files {
		_, err := os.Lstat(filepath.Join(root, f))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}

// measureNodeRepo measures every Node root of the repository; one root that cannot be measured
// does not stop the others.
func measureNodeRepo(root string, env Env) ([]Score, []UncheckedError, error) {
	projects, err := importcheck.Discover(root, "node")
	if err != nil {
		return nil, nil, err
	}
	var scores []Score
	var unchecked []UncheckedError
	for _, p := range projects {
		if !env.deadline.IsZero() && !time.Now().Before(env.deadline) {
			unchecked = append(unchecked, UncheckedError{Lang: LangNode, Reason: fmt.Sprintf(
				"%s: not measured: the time budget of %v ran out on the roots before it", p.Dir, execTimeout)})
			continue
		}
		s, u, err := MeasureNode(p.Dir, env)
		if err != nil {
			u = append(u, UncheckedError{Lang: LangNode, Reason: fmt.Sprintf("%s: %v", p.Dir, err)})
		}
		scores = append(scores, s...)
		unchecked = append(unchecked, u...)
	}
	return scores, unchecked, nil
}

// notMeasured says whether axis of lang has an UncheckedError, for the axis or the whole language.
func (s session) notMeasured(l Lang, a Axis) bool { // lighthouse: allow-language
	for _, u := range s.unchecked {
		if u.Lang == l && (u.Axis == "" || u.Axis == a) {
			return true
		}
	}
	return false
}

// reportUnchecked writes one stderr line per UncheckedError and says whether there was one.
func (s session) reportUnchecked() bool {
	for _, u := range s.unchecked {
		axes := "all axes"
		if u.Axis != "" {
			axes = string(u.Axis) + " axis"
		}
		reason := fmt.Sprintf("%s %s: %s", u.Lang, axes, u.Reason)
		_, _ = fmt.Fprintln(s.env.Stderr, uncheckedPrefix+reason)
		s.env.Sink.addUnchecked(reason)
	}
	return len(s.unchecked) > 0
}

func axisRank(a Axis) int {
	switch a {
	case Cyclomatic:
		return 0
	case Cognitive:
		return 1
	}
	return 2
}

// hardScores returns the scores strictly above the hard limit of their axis, sorted by
// language, file, line, axis and function name. Only cyclomatic and cognitive have a hard limit.
func hardScores(scores []Score) []Score {
	var out []Score
	for _, sc := range scores {
		if (sc.Axis == Cyclomatic || sc.Axis == Cognitive) && sc.Score > hardLimit(sc.Axis) {
			out = append(out, sc)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Lang != b.Lang {
			return a.Lang < b.Lang
		}
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if a.Axis != b.Axis {
			return axisRank(a.Axis) < axisRank(b.Axis)
		}
		return a.Func < b.Func
	})
	return out
}

// printHard writes at most maxHard findings and a line for the rest.
func printHard(w io.Writer, hard []Score) {
	for i, sc := range hard {
		if i == maxHard {
			_, _ = fmt.Fprintf(w, "… and %d more\n", len(hard)-maxHard)
			return
		}
		_, _ = fmt.Fprintf(w, "%s:%d: hard-%s %s — %s %d > %d\n", sc.File, sc.Line, sc.Axis, sc.Func, sc.Axis, sc.Score, hardLimit(sc.Axis))
	}
}

func baselineLine(b Baseline, l Lang, a Axis) int { // lighthouse: allow-language
	if n, ok := b.Lines[string(l)+"."+counterKey(a)]; ok {
		return n
	}
	return 1
}

// showLine is the line of show for one axis of lang.
func (s session) showLine(l Lang, a Axis, measured, base Counts, hasBase bool) string { // lighthouse: allow-language
	switch {
	case s.notMeasured(l, a):
		return fmt.Sprintf("%s %s not measurable", l, counterKey(a))
	case hasBase && base.has(a):
		return fmt.Sprintf("%s %s = %d (baseline %d)", l, counterKey(a), measured.get(a), base.get(a))
	case hasBase:
		return fmt.Sprintf("%s %s = %d (no baseline)", l, counterKey(a), measured.get(a))
	}
	return fmt.Sprintf("%s %s = %d", l, counterKey(a), measured.get(a))
}

// hintMissingRepeated says that the section of lang lacks repeated_strings, unless that axis
// is not measured: COULD NOT CHECK speaks for it then.
func (s session) hintMissingRepeated(l Lang, base Counts) { // lighthouse: allow-language
	if !base.HasRepeatedStrings && !s.notMeasured(l, RepeatedStrings) {
		s.hint(missingRepeatedHint, l)
	}
}

// repeatedLines are the repeated strings of lang that fill the counter: per finding the file,
// the first line, the quoted value and the number of occurrences.
func (s session) repeatedLines(l Lang) []string { // lighthouse: allow-language
	var found []Score
	for _, sc := range s.scores {
		if sc.Lang == l && sc.Axis == RepeatedStrings {
			found = append(found, sc)
		}
	}
	sort.SliceStable(found, func(i, j int) bool {
		a, b := found[i], found[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Func < b.Func
	})
	lines := make([]string, 0, len(found))
	for _, sc := range found {
		lines = append(lines, fmt.Sprintf("%s:%d: %s %s — %d occurrences", sc.File, sc.Line, sc.Axis, sc.Func, sc.Score))
	}
	return lines
}

// printLines writes at most maxHard lines and a line for the rest.
func printLines(w io.Writer, lines []string) {
	for i, line := range lines {
		if i == maxHard {
			_, _ = fmt.Fprintf(w, "… and %d more\n", len(lines)-maxHard)
			return
		}
		_, _ = fmt.Fprintln(w, line)
	}
}

// rise writes the counter-rise line of axis a of lang, followed by the repeated strings behind
// a rise of repeated_strings, and keeps it in the sink.
func (s session) rise(b Baseline, l Lang, a Axis, measured, base Counts) { // lighthouse: allow-language
	f := counterFinding(b, l, a, measured, base)
	_, _ = fmt.Fprintf(s.env.Stdout, "%s:%d: counter-rise %s — %s %d > %d\n", BaselineFile, f.Line, f.Counter, a, f.Measured, f.Baseline)
	if a == RepeatedStrings {
		f.Repeated = s.repeatedLines(l)
		printLines(s.env.Stdout, f.Repeated)
	}
	s.env.Sink.addRise(f)
}

// counterRises writes a counter-rise line for every measured axis above its baseline and says
// whether there was one. A language without a section, and an axis without a baseline value, is
// skipped. A rise of repeated_strings is followed by the repeated strings behind it.
func (s session) counterRises(b Baseline) bool {
	rose := false
	for _, l := range s.langs {
		base, ok := b.Sections[l]
		if !ok {
			continue
		}
		measured := CountOver(s.scores, l)
		for _, a := range counterAxes {
			if !base.has(a) || s.notMeasured(l, a) || measured.get(a) <= base.get(a) {
				continue
			}
			rose = true
			s.rise(b, l, a, measured, base)
		}
	}
	return rose
}

// counterHints writes a line per language without a baseline section and per measured axis
// that dropped below its baseline. It says whether an axis dropped; a missing section does not count.
func (s session) counterHints(b Baseline) bool {
	dropped := false
	for _, l := range s.langs {
		base, ok := b.Sections[l]
		if !ok {
			s.hint("no baseline for %s: run lighthouse complexity tighten --init", l)
			continue
		}
		measured := CountOver(s.scores, l)
		s.hintMissingRepeated(l, base)
		for _, a := range counterAxes {
			if base.has(a) && !s.notMeasured(l, a) && measured.get(a) < base.get(a) {
				dropped = true
				s.drop(b, l, a, measured, base)
			}
		}
	}
	return dropped
}

// drop writes the hint for axis a of lang that dropped below its baseline and keeps it in the sink.
func (s session) drop(b Baseline, l Lang, a Axis, measured, base Counts) { // lighthouse: allow-language
	s.hint("%s.%s dropped from %d to %d: run lighthouse complexity tighten", l, counterKey(a), base.get(a), measured.get(a))
	s.env.Sink.addDrop(counterFinding(b, l, a, measured, base))
}

// Run is the check: the hard limit always, the counter against the baseline where there is one.
func Run(o Options, env Env) int {
	s, code, ok := open(o, env)
	if !ok {
		return code
	}
	hard := hardScores(s.scores)
	printHard(s.env.Stdout, hard)
	s.env.Sink.addHard(hard)
	unchecked := s.reportUnchecked()
	red := len(hard) > 0
	b, _, err := LoadBaseline(s.root)
	if err != nil {
		couldNotCheck(s.env, err)
		unchecked = true
	} else {
		red = s.counterRises(b) || red
		dropped := s.counterHints(b)
		red = red || (o.RequireTight && dropped)
	}
	switch {
	case red:
		return exitRed
	case unchecked:
		return gate.Unchecked
	}
	return exitGreen
}

// Show prints the counts per language and axis and the functions above the hard limit, without
// judging them.
func Show(o Options, env Env) int {
	s, code, ok := open(o, env)
	if !ok {
		return code
	}
	b, _, err := LoadBaseline(s.root)
	for _, l := range s.langs {
		measured := CountOver(s.scores, l)
		base, hasBase := b.Sections[l]
		for _, a := range counterAxes {
			_, _ = fmt.Fprintln(s.env.Stdout, s.showLine(l, a, measured, base, hasBase))
			s.env.Sink.addCounter(s.counterRow(l, a, measured, base, hasBase))
		}
		if hasBase {
			s.hintMissingRepeated(l, base)
		}
	}
	hard := hardScores(s.scores)
	printHard(s.env.Stdout, hard)
	s.env.Sink.addHard(hard)
	unchecked := s.reportUnchecked()
	if err != nil {
		return couldNotCheck(s.env, err)
	}
	if unchecked {
		return gate.Unchecked
	}
	return exitGreen
}

// Tighten lowers the baseline to the measurement and never raises it. With init it writes the
// measurement of every active language, whatever the baseline held. It writes nothing while
// any active language is not fully measurable.
func Tighten(o Options, env Env, init bool) int {
	s, code, ok := open(o, env)
	if !ok {
		return code
	}
	if s.reportUnchecked() {
		_, _ = fmt.Fprintln(s.env.Stderr, uncheckedPrefix+BaselineFile+" left as it is")
		return gate.Unchecked
	}
	b, found, err := LoadBaseline(s.root)
	if init {
		return s.initBaseline(b, err)
	}
	if err != nil {
		return couldNotCheck(s.env, err)
	}
	if !found {
		return couldNotCheck(s.env, fmt.Errorf("no %s: run lighthouse complexity tighten --init", BaselineFile))
	}
	if s.missingSections(b) {
		return gate.Unchecked
	}
	return s.lowerBaseline(b)
}

// initBaseline writes the measured counts of the active languages over b, keeping the sections
// of the other languages; a baseline that did not load (loadErr) is replaced as a whole.
func (s session) initBaseline(b Baseline, loadErr error) int {
	sections := map[Lang]Counts{}
	if loadErr != nil {
		_, _ = fmt.Fprintf(s.env.Stdout, "%s did not load (%v): replaced\n", BaselineFile, loadErr)
	} else {
		for l, c := range b.Sections {
			sections[l] = c
		}
	}
	for _, l := range s.langs {
		sections[l] = CountOver(s.scores, l)
	}
	if err := WriteBaseline(s.root, Baseline{Sections: sections}); err != nil {
		return couldNotCheck(s.env, err)
	}
	_, _ = fmt.Fprintf(s.env.Stdout, "wrote %s\n", BaselineFile)
	return exitGreen
}

// missingSections writes a stderr line per active language without a section in b and says
// whether there was one.
func (s session) missingSections(b Baseline) bool {
	missing := false
	for _, l := range s.langs {
		if _, ok := b.Sections[l]; !ok {
			_, _ = fmt.Fprintf(s.env.Stderr, "%sno baseline for %s: run lighthouse complexity tighten --init\n", uncheckedPrefix, l)
			missing = true
		}
	}
	return missing
}

// lowerAxis writes a missing value of axis a or lowers an existing one into base, never raises
// it, and says whether base changed.
func (s session) lowerAxis(l Lang, a Axis, base *Counts, measured Counts) bool { // lighthouse: allow-language
	switch {
	case !base.has(a):
		_, _ = fmt.Fprintf(s.env.Stdout, "%s.%s set to %d\n", l, counterKey(a), measured.get(a))
	case measured.get(a) < base.get(a):
		_, _ = fmt.Fprintf(s.env.Stdout, "%s.%s lowered from %d to %d\n", l, counterKey(a), base.get(a), measured.get(a))
	default:
		return false
	}
	base.set(a, measured.get(a))
	return true
}

// lowerBaseline checks every active language before it writes anything: a rise is red, and
// only then the lowered values are written. Every active language has a section in b.
func (s session) lowerBaseline(b Baseline) int {
	if s.counterRises(b) {
		return exitRed
	}
	lowered := false
	for _, l := range s.langs {
		base, measured := b.Sections[l], CountOver(s.scores, l)
		for _, a := range counterAxes {
			lowered = s.lowerAxis(l, a, &base, measured) || lowered
		}
		b.Sections[l] = base
	}
	if !lowered {
		return exitGreen
	}
	if err := WriteBaseline(s.root, b); err != nil {
		return couldNotCheck(s.env, err)
	}
	return exitGreen
}
