package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/datadir"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/review/compare"
	"github.com/CorneeldH/lighthouse/internal/store"
	telreport "github.com/CorneeldH/lighthouse/internal/telemetry/report"
)

func newCompareReviewersCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Annotations: agentNotes(annExample, todoExample, annExit, todoExit),
		Use:         "compare-reviewers",
		Short:       "Measure what the second reviewer adds to the first (comparison 1 of #573; lighthouse repo only)",
		Hidden:      true,
		Long: "Reads the paired Codex review records of the data directory and the recovery after merge\n" +
			"of their trajectories in lighthouse.db, and prints a markdown report: records kept and\n" +
			"dropped, findings per source, the 90% test with its Wilson interval, and a table per\n" +
			"feature class. A class with fewer than 10 trajectories per group gets `geen conclusie`.\n" +
			"Opens the database read-only (no migration, no file is created); it changes no record and no model, skill or harness.\n\n" +
			"With --json it prints one line of JSON with the same figures instead of the report.\n\n" +
			"Exit 0 measured | 1 read or database error | 2 wrong usage.",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				return usageErr(fmt.Errorf("%s: takes no arguments, got %d", cmd.CommandPath(), len(args)))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			doc, err := loadCompareReviewersDoc(cmd)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), doc)
			}
			printCompareReviewers(cmd.OutOrStdout(), doc)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the figures as one line of JSON")
	return cmd
}

// loadCompareReviewersDoc reads the records and the database and builds the one document that
// both the text report and --json print from.
func loadCompareReviewersDoc(cmd *cobra.Command) (compareReviewersDoc, error) {
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	root, err := datadir.Dir(os.Getenv)
	if err != nil {
		return compareReviewersDoc{}, err
	}
	kept, dropped, err := compare.Select(root, servedRepos(hostconfig.Path()))
	if err != nil {
		return compareReviewersDoc{}, err
	}
	dbPath, err := store.DefaultPath()
	if err != nil {
		return compareReviewersDoc{}, err
	}
	st, err := store.OpenReadOnly(ctx, dbPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return compareReviewersDoc{}, fmt.Errorf("no database at %s: run `lighthouse review-index` first: %w", dbPath, err)
		}
		return compareReviewersDoc{}, err
	}
	defer func() { _ = st.Close() }()
	ds, err := telreport.Load(ctx, st.DB, time.Now())
	if err != nil {
		return compareReviewersDoc{}, err
	}
	ts := make([]*telreport.Trajectory, len(ds.Trajectories))
	for i := range ds.Trajectories {
		ts[i] = &ds.Trajectories[i]
	}
	machines, err := telreport.NewReader(st.DB, time.Now).Machines(ctx)
	if err != nil {
		return compareReviewersDoc{}, err
	}
	return buildCompareReviewersDoc(kept, countMissingTrajectories(kept, ts), dropped, compare.Tally(kept), compare.ByClass(kept, ts), machines, ds.Missing), nil
}

func pct(x float64) string { return fmt.Sprintf("%.0f%%", x*100) }

// compareReviewersDoc is everything compare-reviewers shows, in the order of the report. The
// text report and --json both print from it, so they cannot drift apart. Missing is the list of
// absent telemetry tables, never nil.
type compareReviewersDoc struct {
	Selected            int                     `json:"selected"`
	Dropped             compareDroppedDoc       `json:"dropped"`
	MissingTrajectories int                     `json:"missing_trajectories"`
	Sources             []compareSourceDoc      `json:"sources"`
	CodexOnly           compareCaptureDoc       `json:"codex_only"`
	OpusOnly            compareCaptureDoc       `json:"opus_only"`
	Classes             []compareClassDoc       `json:"classes"`
	NotApplied          []compareNotAppliedDoc  `json:"not_applied"`
	Machines            []telreport.MachineSeen `json:"machines"`
	Missing             []string                `json:"missing"`
}

type compareDroppedDoc struct {
	Fallback       int `json:"fallback"`
	OtherMode      int `json:"other_mode"`
	NotPaired      int `json:"not_paired"`
	NoCodexVersion int `json:"no_codex_version"`
	NotFinished    int `json:"not_finished"`
	Unreadable     int `json:"unreadable"`
	Total          int `json:"total"`
}

type compareSourceDoc struct {
	Source   string `json:"source"`
	Findings int    `json:"findings"`
	Blocker  int    `json:"blocker"`
	Major    int    `json:"major"`
	Minor    int    `json:"minor"`
	Adopted  int    `json:"adopted"`
	Rejected int    `json:"rejected"`
	Open     int    `json:"open"`
}

// compareCaptureDoc is one 90% test. Share, Low and High are fractions (0.9 is 90%); all are 0
// and Verdict empty when Defined is false.
type compareCaptureDoc struct {
	Defined bool    `json:"defined"`
	Caught  int     `json:"caught"`
	Adopted int     `json:"adopted"`
	Share   float64 `json:"share"`
	Low     float64 `json:"low"`
	High    float64 `json:"high"`
	Verdict string  `json:"verdict"`
}

type compareClassDoc struct {
	Key              string `json:"key"`
	Value            string `json:"value"`
	Trajectories     int    `json:"trajectories"`
	Findings         int    `json:"findings"`
	CodexOnlyDefined bool   `json:"codex_only_defined"`
	CodexOnlyCaught  int    `json:"codex_only_caught"`
	CodexOnlyAdopted int    `json:"codex_only_adopted"`
	Measured         int    `json:"measured"`
	Recovered        int    `json:"recovered"`
	Open             int    `json:"open"`
	Conclusion       bool   `json:"conclusion"`
}

type compareNotAppliedDoc struct {
	Assignment string `json:"assignment"`
	Count      int    `json:"count"`
}

func buildCompareReviewersDoc(kept []compare.Record, missingTraj int, d compare.Dropped, res compare.Result, classes []compare.Class, machines []telreport.MachineSeen, missing []string) compareReviewersDoc {
	doc := compareReviewersDoc{
		Selected: len(kept),
		Dropped: compareDroppedDoc{
			Fallback: d.Fallback, OtherMode: d.OtherMode, NotPaired: d.NotPaired, NoCodexVersion: d.NoCodexVersion,
			NotFinished: d.NotFinished, Unreadable: d.Unreadable,
			Total: d.Fallback + d.OtherMode + d.NoCodexVersion + d.NotPaired + d.NotFinished + d.Unreadable,
		},
		MissingTrajectories: missingTraj,
		CodexOnly:           captureDoc(res.CodexOnlyBM),
		OpusOnly:            captureDoc(res.OpusOnlyBM),
		Classes:             classDocs(classes),
		NotApplied:          notAppliedDocs(kept),
		Machines:            append([]telreport.MachineSeen{}, machines...),
		Missing:             append([]string{}, missing...),
	}
	for _, s := range []string{"codex", "fallback", "both"} {
		c := res.Sources[s]
		doc.Sources = append(doc.Sources, compareSourceDoc{Source: s, Findings: c.N,
			Blocker: c.BySource["BLOCKER"], Major: c.BySource["MAJOR"], Minor: c.BySource["MINOR"],
			Adopted: c.Adopted, Rejected: c.Rejected, Open: c.LeftOpen})
	}
	return doc
}

func captureDoc(c compare.Capture) compareCaptureDoc {
	if !c.Defined {
		return compareCaptureDoc{}
	}
	verdict := "onder de 90%"
	if c.Low >= 0.9 {
		verdict = "90% gehaald"
	} else if c.High >= 0.9 {
		verdict = "90% niet uitgesloten, niet bevestigd"
	}
	return compareCaptureDoc{Defined: true, Caught: c.Caught, Adopted: c.Adopted,
		Share: float64(c.Caught) / float64(c.Adopted), Low: c.Low, High: c.High, Verdict: verdict}
}

func classDocs(classes []compare.Class) []compareClassDoc {
	docs := make([]compareClassDoc, 0, len(classes))
	for _, c := range classes {
		findings := 0
		for _, s := range c.Result.Sources {
			findings += s.N
		}
		cc := c.Result.CodexOnlyBM
		docs = append(docs, compareClassDoc{Key: c.Key, Value: c.Value, Trajectories: c.Trajectories, Findings: findings,
			CodexOnlyDefined: cc.Defined, CodexOnlyCaught: cc.Caught, CodexOnlyAdopted: cc.Adopted,
			Measured: c.Measured, Recovered: c.Recovered, Open: c.Open, Conclusion: c.Conclusion})
	}
	return docs
}

// notAppliedDocs counts the kept records whose assignment was not applied, by assignment name.
func notAppliedDocs(kept []compare.Record) []compareNotAppliedDoc {
	counts := map[string]int{}
	for _, r := range kept {
		if r.AssignmentApplied != nil && !*r.AssignmentApplied {
			name := r.Assignment
			if name == "" {
				name = "onbekend"
			}
			counts[name]++
		}
	}
	docs := make([]compareNotAppliedDoc, 0, len(counts))
	for n, c := range counts {
		docs = append(docs, compareNotAppliedDoc{Assignment: n, Count: c})
	}
	sort.Slice(docs, func(i, j int) bool { return docs[i].Assignment < docs[j].Assignment })
	return docs
}

func printCompareReviewers(w io.Writer, doc compareReviewersDoc) {
	if len(doc.Missing) > 0 {
		_, _ = fmt.Fprintf(w, "Let op: tabellen ontbreken in de database (%s); het herstel na merge is niet gemeten.\n\n", strings.Join(doc.Missing, ", "))
	}
	printComparison(w, doc)
	printMachines(w, doc.Machines)
}

func printCapture(w io.Writer, name string, c compareCaptureDoc) {
	if !c.Defined {
		_, _ = fmt.Fprintf(w, "- %s: niet gedefinieerd (geen overgenomen BLOCKER- of MAJOR-bevindingen).\n", name)
		return
	}
	_, _ = fmt.Fprintf(w, "- %s: %d van %d overgenomen BLOCKER/MAJOR (%s), Wilson 95%%-interval %s tot %s: %s.\n",
		name, c.Caught, c.Adopted, pct(c.Share), pct(c.Low), pct(c.High), c.Verdict)
}

func printComparison(w io.Writer, doc compareReviewersDoc) {
	d := doc.Dropped
	_, _ = fmt.Fprintf(w, "# Vergelijking 1: wat voegt de tweede reviewer toe\n\n")
	_, _ = fmt.Fprintf(w, "Geselecteerd: %d records. Afgevallen: %d.\n\n", doc.Selected, d.Total)
	_, _ = fmt.Fprintf(w, "Gekoppelde records zonder traject in de database (tellen voor bevindingen, niet voor herstel): %d.\n\n", doc.MissingTrajectories)
	_, _ = fmt.Fprintf(w, "| Reden van afvallen | Aantal |\n|---|---|\n")
	for _, r := range []struct {
		name string
		n    int
	}{
		{"fallback (review_mode fallback)", d.Fallback},
		{"andere review_mode", d.OtherMode},
		{"niet gepaard", d.NotPaired},
		{"zonder reviewer.codex_version", d.NoCodexVersion},
		{"nieuwste poging niet afgerond", d.NotFinished},
		{"onleesbaar", d.Unreadable},
	} {
		_, _ = fmt.Fprintf(w, "| %s | %d |\n", r.name, r.n)
	}

	_, _ = fmt.Fprintf(w, "\n## Bevindingen per bron\n\n")
	_, _ = fmt.Fprintf(w, "Ernst per bron zelf (ronde 1). `fallback` is Opus; de rij `both` telt de ernst van Codex.\n\n")
	_, _ = fmt.Fprintf(w, "| Bron | Bevindingen | BLOCKER | MAJOR | MINOR | Overgenomen | Afgewezen | Open |\n|---|---|---|---|---|---|---|---|\n")
	for _, c := range doc.Sources {
		_, _ = fmt.Fprintf(w, "| %s | %d | %d | %d | %d | %d | %d | %d |\n", c.Source, c.Findings,
			c.Blocker, c.Major, c.Minor, c.Adopted, c.Rejected, c.Open)
	}

	_, _ = fmt.Fprintf(w, "\n## Toets: alleen Codex vangt minstens 90%%\n\n")
	_, _ = fmt.Fprintf(w, "Noemer: overgenomen bevindingen die BLOCKER of MAJOR zijn voor minstens een reviewer.\n\n")
	printCapture(w, "Alleen Codex", doc.CodexOnly)
	printCapture(w, "Alleen Opus", doc.OpusOnly)

	printClasses(w, doc.Classes)
	printNotApplied(w, d.Fallback, doc.NotApplied)
}

func printClasses(w io.Writer, classes []compareClassDoc) {
	_, _ = fmt.Fprintf(w, "\n## Per kenmerkklasse\n\n")
	_, _ = fmt.Fprintf(w, "| Kenmerk | Klasse | Trajecten | Bevindingen | Alleen Codex vangt | Herstel na merge | Conclusie |\n|---|---|---|---|---|---|---|\n")
	for _, c := range classes {
		catch := "niet gedefinieerd"
		if c.CodexOnlyDefined {
			catch = fmt.Sprintf("%d van %d", c.CodexOnlyCaught, c.CodexOnlyAdopted)
		}
		concl := "geen conclusie"
		if c.Conclusion {
			concl = "gemeten"
		}
		recov := "niet gemeten"
		if c.Measured > 0 {
			recov = fmt.Sprintf("%d van %d gemeten: %d hersteld, %d open", c.Measured, c.Trajectories, c.Recovered, c.Open)
		}
		_, _ = fmt.Fprintf(w, "| %s | %s | %d | %d | %s | %s | %s |\n",
			c.Key, c.Value, c.Trajectories, c.Findings, catch, recov, concl)
	}
	if len(classes) == 0 {
		_, _ = fmt.Fprintf(w, "| - | - | 0 | 0 | niet gedefinieerd | niet gemeten | geen conclusie |\n")
	}
}

func printNotApplied(w io.Writer, fallbacks int, notApplied []compareNotAppliedDoc) {
	_, _ = fmt.Fprintf(w, "\n## Fallbacks en niet-toegepaste indelingen\n\n")
	_, _ = fmt.Fprintf(w, "- Fallbacks (afgevallen): %d.\n", fallbacks)
	if len(notApplied) == 0 {
		_, _ = fmt.Fprintf(w, "- Niet-toegepaste indelingen (assignment_applied: false): 0.\n")
		return
	}
	for _, n := range notApplied {
		_, _ = fmt.Fprintf(w, "- Niet-toegepaste indeling `%s` (assignment_applied: false): %d.\n", n.Assignment, n.Count)
	}
}

// printMachines is the machines block every telemetry answer carries: on the hub the counts above
// include the rows of these work machines.
func printMachines(w io.Writer, machines []telreport.MachineSeen) {
	_, _ = fmt.Fprintf(w, "\n## Machines\n\n")
	if len(machines) == 0 {
		_, _ = fmt.Fprintf(w, "- geen: alleen de rijen van deze machine.\n")
		return
	}
	_, _ = fmt.Fprintf(w, "De tellingen hierboven omvatten de rijen van deze machines.\n\n")
	for _, m := range machines {
		seen := "nog nooit gestuurd"
		if m.LastSent != nil {
			seen = "laatst gestuurd " + m.LastSent.UTC().Format(lastSentLayout)
		}
		_, _ = fmt.Fprintf(w, "- %s: %s\n", m.Machine, seen)
	}
}

// countMissingTrajectories counts the linked records whose trajectory is not in the database.
func countMissingTrajectories(kept []compare.Record, ts []*telreport.Trajectory) int {
	have := map[string]bool{}
	for _, t := range ts {
		have[fmt.Sprintf("%s#%d", t.Repo, t.Issue)] = true
	}
	n := 0
	for _, r := range kept {
		if r.Linked && !have[fmt.Sprintf("%s#%d", r.Repo, r.Issue)] {
			n++
		}
	}
	return n
}
