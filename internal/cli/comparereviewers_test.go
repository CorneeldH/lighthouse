package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/store"
)

func runCompareReviewers(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	root := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.AddCommand(newCompareReviewersCommand())
	root.SetArgs(append([]string{"compare-reviewers"}, args...))
	code = execute(root, &errOut)
	return code, out.String(), errOut.String()
}

func writeCompareRecord(t *testing.T, root, chain, body string) {
	t.Helper()
	dir := filepath.Join(root, "plan-review", chain, "20260101T000000Z")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "record.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// seedCompareDB creates the migrated database at the default path with trajectories o/r#n
// (route per n from routeOf), then closes it.
func seedCompareDB(t *testing.T, n int, routeOf func(int) string) {
	t.Helper()
	path, err := store.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.OpenShared(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	for i := 1; i <= n; i++ {
		if _, err := st.DB.Exec(`INSERT INTO trajectories (repo, issue, created_at, route) VALUES ('o/r', ?, '2026-03-02T09:00:00Z', ?)`,
			i, routeOf(i)); err != nil {
			t.Fatal(err)
		}
	}
}

func compareEnv(t *testing.T) string {
	t.Helper()
	data := t.TempDir()
	t.Setenv("LIGHTHOUSE_DATA", data)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", filepath.Join(t.TempDir(), "state"))
	return data
}

func chainRecord(issue int, decision, extra string) string {
	return fmt.Sprintf(`{"chain_key":"issue-%d-x","review_mode":"codex","paired":true,`+
		`"reviewer":{"codex_version":"codex 1"},"trajectory":{"repo":"o/r","issue":%d},%s`+
		`"findings":[{"finding_id":"F1","decision":%q,"round":1,"source":"both",`+
		`"severity_by_source":{"codex":"MAJOR","fallback":"MAJOR"}}]}`, issue, issue, extra, decision)
}

func TestCompareReviewers_PrintsDroppedAndNoConclusion(t *testing.T) {
	data := compareEnv(t)
	// 10 trajectories on route big (adopted MAJOR for both), 3 on route small (rejected only)
	seedCompareDB(t, 13, func(i int) string {
		if i <= 10 {
			return "big"
		}
		return "small"
	})
	for i := 1; i <= 13; i++ {
		d := "accept"
		if i > 10 {
			d = "reject"
		}
		writeCompareRecord(t, data, fmt.Sprintf("c%d", i), chainRecord(i, d, ""))
	}
	writeCompareRecord(t, data, "fb", `{"review_mode":"fallback","paired":true}`)
	writeCompareRecord(t, data, "nover", `{"review_mode":"codex","paired":true,"reviewer":{"codex_version":null}}`)

	code, out, errOut := runCompareReviewers(t)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, errOut)
	}
	for _, want := range []string{
		"Geselecteerd: 13 records. Afgevallen: 2.",
		"| fallback (review_mode fallback) | 1 |",
		"| zonder reviewer.codex_version | 1 |",
		"Gekoppelde records zonder traject in de database (tellen voor bevindingen, niet voor herstel): 0.",
		"de rij `both` telt de ernst van Codex",
		"- Alleen Codex: 10 van 10 overgenomen BLOCKER/MAJOR (100%), Wilson 95%-interval 72% tot 100%: 90% niet uitgesloten, niet bevestigd.",
		"| route | big | 10 | 10 | 10 van 10 | niet gemeten | gemeten |",
		"| route | small | 3 | 3 | niet gedefinieerd | niet gemeten | geen conclusie |",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "| - | - |") {
		t.Errorf("the empty-class placeholder must not appear:\n%s", out)
	}
}

func TestCompareReviewers_NoFindingsIsNotDefined(t *testing.T) {
	compareEnv(t)
	seedCompareDB(t, 0, nil)
	code, out, errOut := runCompareReviewers(t)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, errOut)
	}
	want := "- Alleen Codex: niet gedefinieerd (geen overgenomen BLOCKER- of MAJOR-bevindingen)."
	if !strings.Contains(out, want) || strings.Contains(out, "NaN") {
		t.Errorf("want %q and no NaN:\n%s", want, out)
	}
}

func TestCompareReviewers_NamesNotAppliedAssignment(t *testing.T) {
	data := compareEnv(t)
	seedCompareDB(t, 1, func(int) string { return "r" })
	writeCompareRecord(t, data, "c1", chainRecord(1, "accept", `"assignment":"x","assignment_applied":false,`))
	_, out, _ := runCompareReviewers(t)
	want := "- Niet-toegepaste indeling `x` (assignment_applied: false): 1."
	if !strings.Contains(out, want) {
		t.Errorf("output lacks %q:\n%s", want, out)
	}
}

func TestCompareReviewers_MissingDatabaseIsExit1AndCreatesNothing(t *testing.T) {
	compareEnv(t)
	path, err := store.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	code, _, errOut := runCompareReviewers(t)
	if code != 1 || !strings.Contains(errOut, "no database at") {
		t.Errorf("want exit 1 with a clear message, got %d: %s", code, errOut)
	}
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Errorf("the state directory must not be created, stat err: %v", err)
	}
}

func TestCompareReviewers_RejectsArguments(t *testing.T) {
	if code, _, _ := runCompareReviewers(t, "x"); code != 2 {
		t.Errorf("want exit 2, got %d", code)
	}
}

func TestCompareReviewers_RecoveryMeasuredVersusNot(t *testing.T) {
	data := compareEnv(t)
	seedCompareDB(t, 2, func(i int) string { return fmt.Sprintf("r%d", i) })
	path, _ := store.DefaultPath()
	st, err := store.OpenShared(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := st.DB.QueryRow(`SELECT id FROM trajectories WHERE issue = 1`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`INSERT INTO recoveries (source, source_id, recorded_at, trajectory_id, pr, merged_at, window_end, status) VALUES ('t', 'x1', '2026-03-03T09:00:00Z', ?, 5, '2026-03-03T09:00:00Z', '2026-03-10T09:00:00Z', 'recovered')`, id); err != nil {
		t.Fatal(err)
	}
	_ = st.Close()
	for i := 1; i <= 3; i++ { // issue 3 is not in the database
		writeCompareRecord(t, data, fmt.Sprintf("c%d", i), chainRecord(i, "accept", ""))
	}
	_, out, _ := runCompareReviewers(t)
	for _, want := range []string{"| route | r1 | 1 | 1 | 1 van 1 | 1 van 1 gemeten: 1 hersteld, 0 open | geen conclusie |",
		"| route | r2 | 1 | 1 | 1 van 1 | niet gemeten | geen conclusie |",
		"records zonder traject in de database (tellen voor bevindingen, niet voor herstel): 1."} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

// TestCompareReviewers_NamesMachines: on the hub the counts include the rows of the work
// machines, so the report names each machine and when it last sent, and says so when there are none.
func TestCompareReviewers_NamesMachines(t *testing.T) {
	compareEnv(t)
	seedCompareDB(t, 0, func(int) string { return "" })
	_, out, _ := runCompareReviewers(t)
	if !strings.Contains(out, "## Machines\n\n- geen: alleen de rijen van deze machine.\n") {
		t.Errorf("output without machines lacks the empty block:\n%s", out)
	}
	path, err := store.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.OpenShared(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`INSERT INTO hub_machines (machine, last_sent) VALUES ('laptop', '2026-12-18T09:12:00Z'), ('desk', '2026-12-17T08:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	_ = st.Close()
	code, out, errOut := runCompareReviewers(t)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, errOut)
	}
	want := "## Machines\n\nDe tellingen hierboven omvatten de rijen van deze machines.\n\n" +
		"- desk: laatst gestuurd 2026-12-17 08:00\n- laptop: laatst gestuurd 2026-12-18 09:12\n"
	if !strings.Contains(out, want) {
		t.Errorf("output lacks the machines block %q:\n%s", want, out)
	}
}

const compareJSONFixtureGolden = `{"selected":13,"dropped":{"fallback":1,"other_mode":0,"not_paired":0,"no_codex_version":1,"not_finished":0,"unreadable":0,"total":2},` +
	`"missing_trajectories":0,` +
	`"sources":[{"source":"codex","findings":0,"blocker":0,"major":0,"minor":0,"adopted":0,"rejected":0,"open":0},` +
	`{"source":"fallback","findings":0,"blocker":0,"major":0,"minor":0,"adopted":0,"rejected":0,"open":0},` +
	`{"source":"both","findings":13,"blocker":0,"major":13,"minor":0,"adopted":10,"rejected":3,"open":0}],` +
	`"codex_only":{"defined":true,"caught":10,"adopted":10,"share":1,"low":0.7224671969739421,"high":0.9999999999999999,"verdict":"90% niet uitgesloten, niet bevestigd"},` +
	`"opus_only":{"defined":true,"caught":10,"adopted":10,"share":1,"low":0.7224671969739421,"high":0.9999999999999999,"verdict":"90% niet uitgesloten, niet bevestigd"},` +
	`"classes":[{"key":"gebied","value":"onbekend","trajectories":13,"findings":13,"codex_only_defined":true,"codex_only_caught":10,"codex_only_adopted":10,"measured":0,"recovered":0,"open":0,"conclusion":false},` +
	`{"key":"plangrootte","value":"onbekend","trajectories":13,"findings":13,"codex_only_defined":true,"codex_only_caught":10,"codex_only_adopted":10,"measured":0,"recovered":0,"open":0,"conclusion":false},` +
	`{"key":"repo","value":"o/r","trajectories":13,"findings":13,"codex_only_defined":true,"codex_only_caught":10,"codex_only_adopted":10,"measured":0,"recovered":0,"open":0,"conclusion":true},` +
	`{"key":"route","value":"big","trajectories":10,"findings":10,"codex_only_defined":true,"codex_only_caught":10,"codex_only_adopted":10,"measured":0,"recovered":0,"open":0,"conclusion":true},` +
	`{"key":"route","value":"small","trajectories":3,"findings":3,"codex_only_defined":false,"codex_only_caught":0,"codex_only_adopted":0,"measured":0,"recovered":0,"open":0,"conclusion":false}],` +
	`"not_applied":[{"assignment":"x","count":1}],` +
	`"machines":[{"machine":"desk","last_sent":"2026-12-17T08:00:00Z"},{"machine":"laptop","last_sent":"2026-12-18T09:12:00Z"}],` +
	`"missing":[]}` + "\n"

func TestCompareReviewersJSON(t *testing.T) {
	data := compareEnv(t)
	seedCompareDB(t, 13, func(i int) string {
		if i <= 10 {
			return "big"
		}
		return "small"
	})
	for i := 1; i <= 13; i++ {
		d, extra := "accept", ""
		if i > 10 {
			d = "reject"
		}
		if i == 13 {
			extra = `"assignment":"x","assignment_applied":false,`
		}
		writeCompareRecord(t, data, fmt.Sprintf("c%d", i), chainRecord(i, d, extra))
	}
	writeCompareRecord(t, data, "fb", `{"review_mode":"fallback","paired":true}`)
	writeCompareRecord(t, data, "nover", `{"review_mode":"codex","paired":true,"reviewer":{"codex_version":null}}`)
	path, _ := store.DefaultPath()
	st, err := store.OpenShared(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`INSERT INTO hub_machines (machine, last_sent) VALUES ('laptop', '2026-12-18T09:12:00Z'), ('desk', '2026-12-17T08:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	_ = st.Close()

	code, out, errOut := runCompareReviewers(t, "--json")
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, errOut)
	}
	if out != compareJSONFixtureGolden {
		t.Errorf("JSON differs from the golden:\ngot  %q\nwant %q", out, compareJSONFixtureGolden)
	}
}

func TestCompareReviewersJSON_MissingTablesIsOneLine(t *testing.T) {
	compareEnv(t)
	path, err := store.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	seedCompareDB(t, 0, nil)
	st, err := store.OpenShared(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`DROP TABLE recoveries`); err != nil {
		t.Fatal(err)
	}
	_ = st.Close()
	code, out, errOut := runCompareReviewers(t, "--json")
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, errOut)
	}
	if strings.Count(out, "\n") != 1 || !strings.HasPrefix(out, "{") || strings.Contains(out, "Let op") {
		t.Fatalf("stdout must be one JSON line:\n%s", out)
	}
	var doc struct {
		Missing []string `json:"missing"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Missing) == 0 {
		t.Errorf("missing must name the absent tables:\n%s", out)
	}
	_, text, _ := runCompareReviewers(t)
	if !strings.HasPrefix(text, "Let op: tabellen ontbreken") {
		t.Errorf("text mode keeps the warning line first:\n%s", text)
	}
}
