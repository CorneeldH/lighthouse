package triage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

var outcomeLabels = repoconfig.Labels{
	BlockedIssue: "3-blocked-issue", BlockedExternal: "3-blocked-external",
	NeedsSession: "3-needs-session", NeedsAction: "3-needs-action",
	AreaPrefix: "area:",
}

var outcomeTarget = Target{Language: "nl", Repo: "o/r", Worktree: "/r", DefaultBranch: "main", WaitForNight: true}

func outcomeFacts(labels ...string) Facts {
	return Facts{Number: 7, AuthorTrusted: true, Labels: append([]string{"area:x"}, labels...)}
}

func judged(gate int, sub, line string) *Judgment {
	return &Judgment{RouteLine: line, Gate: gate, Sub: sub, Redundancy: "none", Headless: true}
}

func TestChooseRows(t *testing.T) {
	g0 := &Gate0{Blockers: []int{5}, Label: "3-blocked-external"}
	g0Line := "#7 Poort 0: stop — #5, 3-blocked-external"
	dup := judged(4, "b", "#7 Poort 4b: writing-plans — x")
	dup.Redundancy, dup.RedundancyIssue, dup.RedundancyEvidence = "duplicate", 3, "zelfde titel"
	dup0 := judged(0, "", g0Line)
	dup0.Redundancy, dup0.RedundancyIssue, dup0.RedundancyEvidence = "duplicate", 3, "zelfde titel"
	design := judged(4, "c", "#7 Poort 4c: brainstorming — x")
	design.Questions = []Question{{Text: "Hoe?", Options: []string{"een", "twee"}, Recommended: 1}}
	interactive := judged(4, "b", "#7 Poort 4b: x — y")
	interactive.Headless, interactive.HeadlessReason = false, "kiest een smaak"
	untrusted := outcomeFacts()
	untrusted.AuthorTrusted = false

	tests := []struct {
		name   string
		f      Facts
		devs   []Deviation
		g0     *Gate0
		j      *Judgment
		row    Row
		marker protocol.TriageMarker
	}{
		{"invariant wins over 4b", outcomeFacts(), []Deviation{{Kind: "missing", Prefix: "area:"}}, nil, judged(4, "b", "#7 Poort 4b: x — y"),
			RowInvariant, protocol.TriageMarker{Gate: "invariant", Stop: true}},
		{"invariant without judgment", outcomeFacts(), []Deviation{{Kind: "missing", Prefix: "area:"}}, nil, nil,
			RowInvariant, protocol.TriageMarker{Gate: "invariant", Stop: true}},
		{"duplicate at 4b", outcomeFacts(), nil, nil, dup, RowRedundant, protocol.TriageMarker{Gate: "4b"}},
		{"duplicate at gate 0 has no stop", outcomeFacts(), nil, g0, dup0, RowRedundant, protocol.TriageMarker{Gate: "0"}},
		{"gate 0", outcomeFacts(), nil, g0, judged(0, "", g0Line), RowStop,
			protocol.TriageMarker{Gate: "0", Blockers: []int{5}, Label: "3-blocked-external", Stop: true}},
		{"gate 1", outcomeFacts(), nil, nil, judged(1, "", "#7 Poort 1: stop — x"), RowStop, protocol.TriageMarker{Gate: "1"}},
		{"4c with needs-session", outcomeFacts("3-needs-session"), nil, nil, design, RowDesign,
			protocol.TriageMarker{Gate: "4c", Label: "3-needs-session", Stop: true}},
		{"4c without label", outcomeFacts(), nil, nil, design, RowDesign, protocol.TriageMarker{Gate: "4c"}},
		{"headless no", outcomeFacts(), nil, nil, interactive, RowInteractive, protocol.TriageMarker{Gate: "4b"}},
		{"untrusted author", untrusted, nil, nil, judged(4, "b", "#7 Poort 4b: x — y"), RowUntrusted, protocol.TriageMarker{Gate: "4b"}},
		{"needs-action is not forwarded", outcomeFacts("3-needs-action"), nil, nil, judged(4, "b", "#7 Poort 4b: x — y"),
			RowInteractive, protocol.TriageMarker{Gate: "4b"}},
		{"gate 2", outcomeFacts(), nil, nil, judged(2, "", "#7 Poort 2: x — y"), RowForward, protocol.TriageMarker{Gate: "2"}},
		{"4a", outcomeFacts(), nil, nil, judged(4, "a", "#7 Poort 4a: x — y"), RowForward, protocol.TriageMarker{Gate: "4a"}},
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			got := Choose(c.f, c.devs, c.g0, c.j, outcomeLabels, outcomeTarget)
			if got.Row != c.row {
				t.Errorf("Row = %d, want %d", got.Row, c.row)
			}
			if !reflect.DeepEqual(got.Marker, c.marker) {
				t.Errorf("Marker = %+v, want %+v", got.Marker, c.marker)
			}
			first, _, _ := strings.Cut(got.Comment, "\n")
			if first != protocol.RenderTriageMarker(c.marker) {
				t.Errorf("first line = %q", first)
			}
			if parsed, ok := protocol.ParseTriageMarker(got.Comment); !ok || !reflect.DeepEqual(parsed, c.marker) {
				t.Errorf("parsed marker = %+v, %v; want %+v", parsed, ok, c.marker)
			}
		})
	}
}

// allRows returns one outcome per row.
func allRows() map[string]Outcome {
	g0 := &Gate0{Blockers: []int{114}, Label: "3-blocked-issue"}
	design := judged(4, "c", "#7 Poort 4c: brainstorming — x")
	design.Questions = []Question{
		{Text: "Hoe?\n```evil", Options: []string{"een", "twee"}, Recommended: 1},
		{Text: "Waar?", Options: []string{"hier"}, Recommended: 0},
	}
	dup := judged(4, "b", "#7 Poort 4b: x — y")
	dup.Redundancy, dup.RedundancyIssue, dup.RedundancyEvidence = "duplicate", 3, "zelfde <!-- titel </sub>"
	done := judged(4, "b", "#7 Poort 4b: x — y")
	done.Redundancy, done.RedundancyEvidence = "done", "PR #9"
	inter := judged(4, "b", "#7 Poort 4b: x — y")
	inter.Headless, inter.HeadlessReason = false, "kiest een smaak ~~~"
	untrusted := outcomeFacts()
	untrusted.AuthorTrusted = false
	inv := []Deviation{
		{Kind: "missing", Prefix: "area:"},
		{Kind: "many", Prefix: "loc:", Found: []string{"loc:a", "loc:b"}},
		{Kind: "blocking", Found: []string{"3-needs-action", "3-blocked-issue"}},
	}
	blocked := outcomeFacts("3-blocked-issue")
	blocked.Blockers = []forge.Blocker{{Issue: 114, State: "OPEN"}}
	night := outcomeTarget
	now := outcomeTarget
	now.WaitForNight = false
	return map[string]Outcome{
		"invariant":   Choose(outcomeFacts(), inv, nil, nil, outcomeLabels, outcomeTarget),
		"duplicate":   Choose(outcomeFacts(), nil, nil, dup, outcomeLabels, outcomeTarget),
		"done":        Choose(outcomeFacts(), nil, nil, done, outcomeLabels, outcomeTarget),
		"stop0":       Choose(outcomeFacts(), nil, g0, judged(0, "", "#7 Poort 0: stop — #114, 3-blocked-issue"), outcomeLabels, outcomeTarget),
		"stop1":       Choose(outcomeFacts(), nil, nil, judged(1, "", "#7 Poort 1: stop — x"), outcomeLabels, outcomeTarget),
		"design":      Choose(outcomeFacts("3-needs-session"), nil, nil, design, outcomeLabels, outcomeTarget),
		"blocked":     Choose(blocked, nil, nil, judged(4, "b", "#7 Poort 4b: x — y blocker #114 open"), outcomeLabels, outcomeTarget),
		"interactive": Choose(outcomeFacts(), nil, nil, inter, outcomeLabels, outcomeTarget),
		"untrusted":   Choose(untrusted, nil, nil, judged(4, "b", "#7 Poort 4b: x — y"), outcomeLabels, outcomeTarget),
		"forward":     Choose(outcomeFacts(), nil, nil, judged(4, "b", "#7 Poort 4b: x — y"), outcomeLabels, night),
		"forwardnow":  Choose(outcomeFacts(), nil, nil, judged(4, "b", "#7 Poort 4b: x — y"), outcomeLabels, now),
	}
}

// Production change that turns it red: dropping the open-blocker case from judgedRow turns each blocked row into RowForward, RowInteractive or RowUntrusted.
func TestJudgedRow(t *testing.T) {
	g0 := &Gate0{Blockers: []int{5}, Label: "3-blocked-external"}
	open5 := []forge.Blocker{{Issue: 5, State: "OPEN"}}
	with := func(j *Judgment, mut func(*Judgment)) *Judgment { mut(j); return j }
	tests := []struct {
		name     string
		j        *Judgment
		g0       *Gate0
		trusted  bool
		blockers []forge.Blocker
		want     Row
	}{
		{"duplicate", with(judged(4, "b", "x"), func(j *Judgment) { j.Redundancy = "duplicate" }), nil, true, nil, RowRedundant},
		{"done", with(judged(4, "b", "x"), func(j *Judgment) { j.Redundancy = "done" }), nil, true, nil, RowRedundant},
		{"gate 0 judgment", judged(0, "", "x"), nil, true, nil, RowStop},
		{"gate 1", judged(1, "", "x"), nil, true, nil, RowStop},
		{"gate 4c", judged(4, "c", "x"), nil, true, nil, RowDesign},
		{"not headless", with(judged(4, "b", "x"), func(j *Judgment) { j.Headless = false }), nil, true, nil, RowInteractive},
		{"untrusted author", judged(4, "b", "x"), nil, false, nil, RowUntrusted},
		{"forward", judged(4, "b", "x"), nil, true, nil, RowForward},
		{"done beats 4c", with(judged(4, "c", "x"), func(j *Judgment) { j.Redundancy = "done" }), nil, true, nil, RowRedundant},
		{"gate 1 beats not headless", with(judged(1, "", "x"), func(j *Judgment) { j.Headless = false }), nil, true, nil, RowStop},
		{"4c beats not headless", with(judged(4, "c", "x"), func(j *Judgment) { j.Headless = false }), nil, true, nil, RowDesign},
		{"not headless beats untrusted", with(judged(4, "b", "x"), func(j *Judgment) { j.Headless = false }), nil, false, nil, RowInteractive},
		{"gate 0 with redundancy none", judged(4, "b", "x"), g0, true, nil, RowStop},
		{"gate 0 with done keeps redundant", with(judged(4, "b", "x"), func(j *Judgment) { j.Redundancy = "done" }), g0, true, nil, RowRedundant},
		{"gate 0 beats 4c", judged(4, "c", "x"), g0, true, nil, RowStop},
		{"blocked 4b", judged(4, "b", "x"), nil, true, open5, RowBlocked},
		{"blocked 4a", judged(4, "a", "x"), nil, true, open5, RowBlocked},
		{"blocked 2", judged(2, "", "x"), nil, true, open5, RowBlocked},
		{"blocked 4c stays design", judged(4, "c", "x"), nil, true, open5, RowDesign},
		{"blocked gate 1 stays stop", judged(1, "", "x"), nil, true, open5, RowStop},
		{"blocked done stays redundant", with(judged(4, "b", "x"), func(j *Judgment) { j.Redundancy = "done" }), nil, true, open5, RowRedundant},
		{"blocked beats not headless", with(judged(4, "b", "x"), func(j *Judgment) { j.Headless = false }), nil, true, open5, RowBlocked},
		{"blocked beats untrusted", judged(4, "b", "x"), nil, false, open5, RowBlocked},
		{"closed blocker forwards", judged(4, "b", "x"), nil, true, []forge.Blocker{{Issue: 5, State: "CLOSED"}}, RowForward},
		{"lapsed blocker forwards", judged(4, "b", "x"), nil, true, []forge.Blocker{{Issue: 5, State: "OPEN", MergedPR: true}}, RowForward},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := outcomeFacts()
			f.AuthorTrusted, f.Blockers = tt.trusted, tt.blockers
			if got := judgedRow(tt.j, tt.g0, f, outcomeLabels); got != tt.want {
				t.Errorf("judgedRow = %d, want %d", got, tt.want)
			}
		})
	}
}

// The fix line of a forwarded issue: re-triage sets the status back first, or the next tick
// starts the issue on Controller; without wait_for_night there is no handoff to delete.
func TestForwardFixLine(t *testing.T) {
	for _, tc := range []struct {
		name     string
		language string
		night    bool
		want     string
	}{
		{"night nl", "nl", true, "<sub>Corrigeren: niet naar de dispatcher: zet de status terug naar To do en verwijder de 🤖 Handoff. " +
			"Opnieuw triëren: zet eerst de status terug naar To do, verwijder dan deze comment en de 🤖 Handoff. " +
			"Zelf oppakken: zet eerst de status terug naar To do, start dan /lighthouse-start-issue.</sub>"},
		{"now nl", "nl", false, "<sub>Corrigeren: niet naar de dispatcher: zet de status terug naar To do. " +
			"Opnieuw triëren: zet eerst de status terug naar To do, verwijder dan deze comment. " +
			"Zelf oppakken: zet eerst de status terug naar To do, start dan /lighthouse-start-issue.</sub>"},
		{"night en", "en", true, "<sub>To correct: not to the dispatcher: set the status back to To do and delete the 🤖 Handoff. " +
			"Triage again: first set the status back to To do, then delete this comment and the 🤖 Handoff. " +
			"Pick it up yourself: first set the status back to To do, then start /lighthouse-start-issue.</sub>"},
		{"now en", "en", false, "<sub>To correct: not to the dispatcher: set the status back to To do. " +
			"Triage again: first set the status back to To do, then delete this comment. " +
			"Pick it up yourself: first set the status back to To do, then start /lighthouse-start-issue.</sub>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target := Target{Language: tc.language, Worktree: "/r", DefaultBranch: "main", WaitForNight: tc.night}
			o := Choose(outcomeFacts(), nil, nil, judged(4, "b", "#7 Poort 4b: x — y"), outcomeLabels, target)
			lines := strings.Split(o.Comment, "\n")
			if last := lines[len(lines)-1]; last != tc.want {
				t.Errorf("fix line = %q\nwant       %q", last, tc.want)
			}
		})
	}
}

func TestCommentShape(t *testing.T) {
	for name, o := range allRows() {
		t.Run(name, func(t *testing.T) { checkCommentShapeRow(t, name, o) })
	}
	checkCommentShapeDesign(t)
	checkCommentShapeStop(t)
	checkCommentShapeInvariant(t)
	checkCommentShapeFreeText(t)
}

// checkCommentShapeRow checks the shape every row's comment shares: the head line, no forbidden
// lines, the fix line and a single <sub> and marker.
func checkCommentShapeRow(t *testing.T, name string, o Outcome) {
	t.Helper()
	fixForwarded := protocol.Heading("triage_fix_forwarded", "nl")
	fixForwardedNow := protocol.Heading("triage_fix_forwarded_now", "nl")
	fixOther := protocol.Heading("triage_fix_other", "nl")
	lines := strings.Split(o.Comment, "\n")
	if !strings.HasPrefix(lines[1], "**Triage** · #7 ") {
		t.Errorf("line 2 = %q", lines[1])
	}
	for _, l := range lines {
		if strings.HasPrefix(l, "```") || strings.HasPrefix(l, "🤖") {
			t.Errorf("forbidden line %q", l)
		}
	}
	fix := fixOther
	switch {
	case name == "forwardnow":
		fix = fixForwardedNow
	case o.Row == RowForward:
		fix = fixForwarded
	}
	if last := lines[len(lines)-1]; last != "<sub>"+fix+"</sub>" {
		t.Errorf("last line = %q", last)
	}
	if strings.Count(o.Comment, "<sub>") != 1 || strings.Count(o.Comment, "<!--") != 1 {
		t.Errorf("model text leaked <sub> or <!--:\n%s", o.Comment)
	}
}

func checkCommentShapeDesign(t *testing.T) {
	t.Helper()
	design := allRows()["design"].Comment
	for _, want := range []string{
		"**Ontwerpvragen**",
		"1. Hoe? '''evil",
		"   a) een",
		"   b) twee *(aanbevolen)*",
		"2. Waar?",
		"   a) hier *(aanbevolen)*",
	} {
		if !strings.Contains(design, want) {
			t.Errorf("design comment lacks %q:\n%s", want, design)
		}
	}
	if n := strings.Count(design, "*(aanbevolen)*"); n != 2 {
		t.Errorf("recommended count = %d, want one per question", n)
	}
}

func checkCommentShapeStop(t *testing.T) {
	t.Helper()
	stop0 := allRows()["stop0"]
	for _, want := range []string{"#114", "3-blocked-issue", protocol.Heading("triage_stop_expires", "nl"), protocol.Heading("triage_stop_note", "nl")} {
		if !strings.Contains(stop0.Comment, want) {
			t.Errorf("stop0 lacks %q:\n%s", want, stop0.Comment)
		}
	}
	if c := allRows()["stop1"].Comment; strings.Contains(c, protocol.Heading("triage_stop_expires", "nl")) {
		t.Errorf("gate 1 has no stop to expire:\n%s", c)
	}
}

func checkCommentShapeInvariant(t *testing.T) {
	t.Helper()
	inv := allRows()["invariant"].Comment
	for _, want := range []string{"geen label met prefix `area:`", "meer dan één label met prefix `loc:`: loc:a, loc:b", "meer dan één blokkadelabel: 3-needs-action, 3-blocked-issue", "Er is niets aangepast"} {
		if !strings.Contains(inv, want) {
			t.Errorf("invariant lacks %q:\n%s", want, inv)
		}
	}
}

func checkCommentShapeFreeText(t *testing.T) {
	t.Helper()
	if c := allRows()["duplicate"].Comment; !strings.Contains(c, "Mogelijk dubbel van #3: zelfde &lt;!-- titel &lt;/sub>") {
		t.Errorf("duplicate:\n%s", c)
	}
	if c := allRows()["done"].Comment; !strings.Contains(c, "Mogelijk al af: PR #\u200d9") {
		t.Errorf("done:\n%s", c)
	}
	if c := allRows()["interactive"].Comment; !strings.Contains(c, "Dit moet interactief: kiest een smaak '''") {
		t.Errorf("interactive:\n%s", c)
	}
}

// A mention or issue reference in free model text gets a zero-width joiner after its @ or #, so
// GitHub notifies no one and links nothing; the references Go writes itself stay clickable.
func TestModelTextMakesNoReference(t *testing.T) {
	forward := judged(4, "b", "#7 Poort 4b: writing-plans — zoals @alice in acme/x#12 en #3")
	dup := judged(4, "b", "#7 Poort 4b: x — y")
	dup.Redundancy, dup.RedundancyIssue, dup.RedundancyEvidence = "duplicate", 3, "@bob schreef #4"
	inter := judged(4, "b", "#7 Poort 4b: x — y")
	inter.Headless, inter.HeadlessReason = false, "vraag @carol"
	design := judged(4, "c", "#7 Poort 4c: brainstorming — x")
	design.Questions = []Question{{Text: "Volgt het #8?", Options: []string{"zoals @dave", "nee"}, Recommended: 1}}
	g0 := &Gate0{Blockers: []int{5}, Label: "3-blocked-external"}

	tests := []struct {
		name string
		got  Outcome
		want []string
	}{
		{"route line", Choose(outcomeFacts(), nil, nil, forward, outcomeLabels, outcomeTarget),
			[]string{"**Triage** · #7 Poort 4b: writing-plans — zoals @\u200dalice in acme/x#\u200d12 en #\u200d3"}},
		{"redundancy evidence", Choose(outcomeFacts(), nil, nil, dup, outcomeLabels, outcomeTarget),
			[]string{"Mogelijk dubbel van #3: @\u200dbob schreef #\u200d4"}},
		{"headless reason", Choose(outcomeFacts(), nil, nil, inter, outcomeLabels, outcomeTarget),
			[]string{"Dit moet interactief: vraag @\u200dcarol"}},
		{"design questions", Choose(outcomeFacts(), nil, nil, design, outcomeLabels, outcomeTarget),
			[]string{"1. Volgt het #\u200d8?", "   a) zoals @\u200ddave"}},
		{"gate 0 blockers", Choose(outcomeFacts(), nil, g0, judged(0, "", "#7 Poort 0: stop — #5, 3-blocked-external"), outcomeLabels, outcomeTarget),
			[]string{"**Triage** · #7 Poort 0: stop — #5, 3-blocked-external"}},
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			for _, want := range c.want {
				if !strings.Contains(c.got.Comment, want) {
					t.Errorf("comment lacks %q:\n%s", want, c.got.Comment)
				}
			}
		})
	}
}

func TestCommentNotProtocol(t *testing.T) {
	for name, o := range allRows() {
		t.Run(name, func(t *testing.T) {
			if _, ok := protocol.ParseHeader(o.Comment); ok {
				t.Error("ParseHeader accepts the comment")
			}
			if protocol.IsAnswer(o.Comment) {
				t.Error("IsAnswer accepts the comment")
			}
		})
	}
}

func TestHandoffForward(t *testing.T) {
	want := "🤖 Handoff\nissue: #7\nworktree: /r\nbranch: main\nnext: /lighthouse-start-issue 7\nwhen: night"
	if got := RenderHandoff(7, "/r", "main", true); got != want {
		t.Errorf("RenderHandoff = %q, want %q", got, want)
	}
	if got, wantNow := RenderHandoff(7, "/r", "main", false), strings.TrimSuffix(want, "\nwhen: night"); got != wantNow {
		t.Errorf("RenderHandoff without night = %q, want %q", got, wantNow)
	}
	rows := allRows()
	if rows["forward"].Handoff != want {
		t.Errorf("night handoff = %q", rows["forward"].Handoff)
	}
	if !strings.Contains(rows["forward"].Comment, protocol.Heading("triage_forwarded_night", "nl")) {
		t.Error("night comment lacks triage_forwarded_night")
	}
	if rows["forwardnow"].Handoff != "" {
		t.Errorf("handoff without wait_for_night = %q", rows["forwardnow"].Handoff)
	}
	if !strings.Contains(rows["forwardnow"].Comment, protocol.Heading("triage_forwarded_now", "nl")) {
		t.Error("now comment lacks triage_forwarded_now")
	}
	for name, o := range rows {
		if name != "forward" && o.Handoff != "" {
			t.Errorf("%s carries a handoff", name)
		}
	}
}

// TestHandoffStartsInNight: the handoff, as the only comment of a trusted author on a
// Controller item, defers before the night window and starts inside it.
func TestHandoffStartsInNight(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "dispatch", "testdata", "decide", "handoff-start-issue-from-main.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fx struct {
		Input dispatch.Input `json:"input"`
	}
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatal(err)
	}
	body := allRows()["forward"].Handoff
	h, ok := protocol.ParseHeader(body)
	if !ok {
		t.Fatal("ParseHeader rejects the handoff")
	}
	ho, err := protocol.ParseHandoff(h)
	if err != nil || ho.When != "night" || ho.Next != "/lighthouse-start-issue 7" {
		t.Fatalf("ParseHandoff = %+v, %v", ho, err)
	}
	in := fx.Input
	in.Night = "21:00-08:00"
	in.Repos[0].Snapshot.Items[0].Comments[0].Body = body

	in.Now = time.Date(2026, 10, 31, 20, 0, 0, 0, time.UTC)
	got := dispatch.Decide(in)
	if len(got) != 1 || got[0].Kind != dispatch.KindDefer || got[0].Reason != "night" {
		t.Fatalf("at 20:00 got %+v, want one defer for night", got)
	}
	in.Now = time.Date(2026, 10, 31, 22, 0, 0, 0, time.UTC)
	got = dispatch.Decide(in)
	if len(got) != 1 || got[0].Kind != dispatch.KindStart || got[0].Command != "/lighthouse-start-issue 7" ||
		!strings.HasPrefix(got[0].Branch, "issue-7-") {
		t.Fatalf("at 22:00 got %+v, want one start of issue 7", got)
	}
}

// Production change that turns it red: judgedRow without the needs_* check returns RowForward
// (or RowUntrusted) for an issue that carries a needs_* label.
func TestJudgedRowNeedsLabel(t *testing.T) {
	g0 := &Gate0{Blockers: []int{5}, Label: "3-blocked-external"}
	tests := []struct {
		name    string
		j       *Judgment
		g0      *Gate0
		labels  []string
		trusted bool
		want    Row
	}{
		{"4b with needs_action", judged(4, "b", "x"), nil, []string{"3-needs-action"}, true, RowInteractive},
		{"4a with needs_session", judged(4, "a", "x"), nil, []string{"3-needs-session"}, true, RowInteractive},
		{"gate 2 with needs_session", judged(2, "", "x"), nil, []string{"3-needs-session"}, true, RowInteractive},
		{"untrusted with needs label is still interactive", judged(4, "b", "x"), nil, []string{"3-needs-action"}, false, RowInteractive},
		{"4c keeps design", judged(4, "c", "x"), nil, []string{"3-needs-session"}, true, RowDesign},
		{"gate 1 keeps stop", judged(1, "", "x"), nil, []string{"3-needs-action"}, true, RowStop},
		{"gate 0 keeps stop", judged(4, "b", "x"), g0, []string{"3-needs-action"}, true, RowStop},
		{"blocked_external is no needs label", judged(4, "b", "x"), nil, []string{"3-blocked-external"}, true, RowForward},
		{"other label forwards", judged(4, "b", "x"), nil, []string{"area:x"}, true, RowForward},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := outcomeFacts()
			f.AuthorTrusted, f.Labels = tt.trusted, tt.labels
			if got := judgedRow(tt.j, tt.g0, f, outcomeLabels); got != tt.want {
				t.Errorf("judgedRow = %d, want %d", got, tt.want)
			}
		})
	}
}

// Production change that turns it red: Choose without the needs_* branch posts the forwarded text.
func TestChooseNeedsLabelNamesLabel(t *testing.T) {
	o := Choose(outcomeFacts("3-needs-action"), nil, nil, judged(4, "b", "#7 Poort 4b: x — y"), outcomeLabels, outcomeTarget)
	if o.Row != RowInteractive || o.Handoff != "" {
		t.Fatalf("Row = %d, Handoff = %q, want RowInteractive without handoff", o.Row, o.Handoff)
	}
	if !strings.Contains(o.Comment, "3-needs-action") {
		t.Errorf("comment does not name the label:\n%s", o.Comment)
	}
}

// Production change that turns it red: Choose without Outcome.Label leaves it "".
func TestChooseDesignSetsNeedsSessionLabel(t *testing.T) {
	design := judged(4, "c", "#7 Poort 4c: x — y")
	for _, tc := range []struct {
		name   string
		labels []string
		want   string
	}{
		{"none present", nil, "needs_session"},
		{"already present", []string{"3-needs-session"}, "needs_session"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Choose(outcomeFacts(tc.labels...), nil, nil, design, outcomeLabels, outcomeTarget).Label; got != tc.want {
				t.Errorf("Label = %q, want %q", got, tc.want)
			}
		})
	}
	if got := Choose(outcomeFacts(), nil, nil, judged(4, "b", "#7 Poort 4b: x — y"), outcomeLabels, outcomeTarget).Label; got != "" {
		t.Errorf("Label of a forward = %q, want empty", got)
	}
}

// A needs_session issue with blocked_issue and an open blocker is no gate 0 stop: FixedGate0 finds
// none, so Choose gives RowDesign (route 4c) and the comment carries the blocker line. Making
// FixedGate0 stop on the block turns it red (RowStop).
func TestChooseNeedsSessionWithBlockerIsDesign(t *testing.T) {
	f := outcomeFacts("3-needs-session", "3-blocked-issue")
	f.Blockers = []forge.Blocker{{Issue: 5, State: "OPEN"}}
	if g0, stop := FixedGate0(f, outcomeLabels); stop {
		t.Fatalf("FixedGate0 = %+v, want no stop", g0)
	}
	j := judged(4, "c", "#7 Poort 4c: brainstorming — blocker #5 open")
	j.Questions = []Question{{Text: "Hoe?", Options: []string{"een", "twee"}, Recommended: 1}}
	o := Choose(f, nil, nil, j, outcomeLabels, outcomeTarget)
	// modelText puts a zero-width joiner inside a reference; drop it to read the line.
	if o.Row != RowDesign || !strings.Contains(strings.ReplaceAll(o.Comment, "\u200d", ""), "blocker #5 open") {
		t.Errorf("Row = %d, comment:\n%s\nwant RowDesign naming blocker #5", o.Row, o.Comment)
	}
	want := protocol.TriageMarker{Gate: "4c", Blockers: []int{5}, Label: "3-needs-session", Stop: true}
	if !reflect.DeepEqual(o.Marker, want) {
		t.Errorf("Marker = %+v, want %+v", o.Marker, want)
	}
}

// Production change that turns it red: dropping the RowBlocked case from chooseRow (or its
// Blockers/Stop in the marker) gives a forward with handoff, or a marker without the blockers.
func TestChooseBlockedMarker(t *testing.T) {
	f := outcomeFacts("3-blocked-issue")
	f.Blockers = []forge.Blocker{{Issue: 5, State: "OPEN"}, {Issue: 6, State: "CLOSED"}, {Issue: 8, State: "OPEN"}}
	target := outcomeTarget
	target.WaitForNight = true
	for _, tt := range []struct {
		gate int
		sub  string
		want string
	}{{4, "a", "4a"}, {4, "b", "4b"}, {2, "", "2"}} {
		t.Run(tt.want, func(t *testing.T) {
			j := judged(tt.gate, tt.sub, "#7 Poort "+tt.want+": x — y — blocker #5, #8 open")
			o := Choose(f, nil, nil, j, outcomeLabels, target)
			want := protocol.TriageMarker{Gate: tt.want, Blockers: []int{5, 8}, Stop: true}
			if o.Row != RowBlocked || !reflect.DeepEqual(o.Marker, want) || o.Handoff != "" || o.Label != "" {
				t.Fatalf("Row = %d, Marker = %+v, Handoff = %q, Label = %q; want RowBlocked, %+v, no handoff, no label", o.Row, o.Marker, o.Handoff, o.Label, want)
			}
			first := strings.SplitN(o.Comment, "\n", 2)[0]
			wantLine := `<!-- lighthouse: {"kind":"triage","version":1,"gate":"` + tt.want + `","blockers":[5,8],"label":null} -->`
			if first != wantLine {
				t.Errorf("marker line = %s, want %s", first, wantLine)
			}
			text := strings.ReplaceAll(o.Comment, "\u200d", "")
			if !strings.Contains(text, "blocker #5, #8 open") || !strings.Contains(text, protocol.Heading("triage_blocked_note", "nl")) {
				t.Errorf("comment lacks the route or the blocked note:\n%s", o.Comment)
			}
		})
	}
}

// Production change that turns it red: dropping the Blockers/Stop addition in the RowDesign case
// leaves the marker of a blocked 4c without its blockers, dropping the needs_session label from it
// lets the marker lapse when the blocker closes (a second 4c comment), and putting the blocked
// label in it breaks the marker's stop.
func TestChooseBlockedDesign(t *testing.T) {
	f := outcomeFacts("3-blocked-issue")
	f.Blockers = []forge.Blocker{{Issue: 5, State: "OPEN"}}
	j := judged(4, "c", "#7 Poort 4c: brainstorming — x")
	j.Questions = []Question{{Text: "Hoe nu?", Options: []string{"een", "twee"}, Recommended: 1}}
	o := Choose(f, nil, nil, j, outcomeLabels, outcomeTarget)
	want := protocol.TriageMarker{Gate: "4c", Blockers: []int{5}, Label: "3-needs-session", Stop: true}
	if o.Row != RowDesign || o.Label != "needs_session" || !reflect.DeepEqual(o.Marker, want) || !strings.Contains(o.Comment, "Hoe nu?") {
		t.Errorf("Row = %d, Label = %q, Marker = %+v, comment:\n%s\nwant RowDesign, needs_session, %+v, the question", o.Row, o.Label, o.Marker, o.Comment, want)
	}
}

// blockedFacts is an issue of priority weight 3 that carries the blocked label and the blockers.
func blockedFacts(blockers ...forge.Blocker) Facts {
	f := outcomeFacts("3-blocked-issue")
	f.PrioWeight = 3
	f.Blockers = blockers
	return f
}

func TestChooseBlockedForward(t *testing.T) {
	controller := forge.Blocker{Repo: "o/r", Issue: 114, State: "OPEN", Status: "Controller"}
	todo := forge.Blocker{Repo: "o/r", Issue: 114, State: "OPEN", Status: "To do"}
	b4 := judged(4, "b", "#7 Poort 4b: x — y")
	needs := blockedFacts(controller)
	needs.Labels = append(needs.Labels, "3-needs-action")
	untrusted := blockedFacts(controller)
	untrusted.AuthorTrusted = false
	zero := blockedFacts(controller)
	zero.PrioWeight = 0
	interactive := judged(4, "b", "#7 Poort 4b: x — y")
	interactive.Headless = false
	done := judged(4, "b", "#7 Poort 4b: x — y")
	done.Redundancy = "done"
	withRun := outcomeTarget
	withRun.OpenRunIssues = map[int]bool{114: true}

	tests := []struct {
		name string
		f    Facts
		j    *Judgment
		t    Target
		row  Row
	}{
		{"controller blocker, 4b", blockedFacts(controller), b4, outcomeTarget, RowForward},
		{"controller blocker, gate 2", blockedFacts(controller), judged(2, "", "#7 Poort 2: x — y"), outcomeTarget, RowForward},
		{"controller blocker, 4a", blockedFacts(controller), judged(4, "a", "#7 Poort 4a: x — y"), outcomeTarget, RowForward},
		{"open run of the blocker", blockedFacts(todo), b4, withRun, RowForward},
		{"to do without run", blockedFacts(todo), b4, outcomeTarget, RowBlocked},
		{"in progress", blockedFacts(forge.Blocker{Repo: "o/r", Issue: 114, State: "OPEN", Status: "In progress"}), b4, outcomeTarget, RowBlocked},
		{"priority weight 0", zero, b4, outcomeTarget, RowBlocked},
		{"two open blockers", blockedFacts(controller, forge.Blocker{Repo: "o/r", Issue: 115, State: "OPEN", Status: "Controller"}), b4, outcomeTarget, RowBlocked},
		{"one open, one closed", blockedFacts(controller, forge.Blocker{Repo: "o/r", Issue: 115, State: "CLOSED"}), b4, outcomeTarget, RowForward},
		{"needs label", needs, b4, outcomeTarget, RowBlocked},
		{"untrusted author", untrusted, b4, outcomeTarget, RowBlocked},
		{"headless no", blockedFacts(controller), interactive, outcomeTarget, RowBlocked},
		{"gate 3", blockedFacts(controller), judged(3, "", "#7 Poort 3: x — y"), outcomeTarget, RowBlocked},
		{"gate 4c", blockedFacts(controller), judged(4, "c", "#7 Poort 4c: x — y"), outcomeTarget, RowDesign},
		{"redundant", blockedFacts(controller), done, outcomeTarget, RowRedundant},
		{"number clash across repos", blockedFacts(forge.Blocker{Repo: "o/other", Issue: 114, State: "OPEN"}), b4, withRun, RowBlocked},
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			got := Choose(c.f, nil, nil, c.j, outcomeLabels, c.t)
			if got.Row != c.row {
				t.Fatalf("Row = %d, want %d", got.Row, c.row)
			}
			if c.row == RowForward {
				if !strings.Contains(got.Handoff, "next: /lighthouse-start-issue 7") {
					t.Errorf("Handoff = %q", got.Handoff)
				}
				if got.Label != "" {
					t.Errorf("Label = %q", got.Label)
				}
				if !strings.Contains(got.Comment, protocol.Heading("triage_forwarded_blocked", "nl")) {
					t.Error("comment lacks triage_forwarded_blocked")
				}
			} else if c.row == RowBlocked && (got.Handoff != "" || got.Label != "") {
				t.Errorf("blocked row has Handoff %q, Label %q", got.Handoff, got.Label)
			}
		})
	}
}

func TestChooseBlockedForwardHandoffNight(t *testing.T) {
	f := blockedFacts(forge.Blocker{Repo: "o/r", Issue: 114, State: "OPEN", Status: "Controller"})
	j := judged(4, "b", "#7 Poort 4b: x — y")
	for _, night := range []bool{true, false} {
		tg := outcomeTarget
		tg.WaitForNight = night
		got := Choose(f, nil, nil, j, outcomeLabels, tg)
		if got.Row != RowForward || got.Handoff == "" {
			t.Fatalf("night=%v: Row %d, Handoff %q", night, got.Row, got.Handoff)
		}
		if has := strings.Contains(got.Handoff, "when: night"); has != night {
			t.Errorf("night=%v: handoff has when: night = %v", night, has)
		}
		if !strings.Contains(got.Comment, protocol.Heading("triage_fix_forwarded", "nl")) {
			t.Errorf("night=%v: comment lacks triage_fix_forwarded", night)
		}
		if strings.Contains(got.Comment, protocol.Heading("triage_fix_forwarded_now", "nl")) {
			t.Errorf("night=%v: comment has triage_fix_forwarded_now", night)
		}
		if strings.Contains(got.Comment, protocol.Heading("triage_forwarded_night", "nl")) {
			t.Errorf("night=%v: comment has the night window sentence", night)
		}
	}
}

// Classification: contract. Fails when the lapsed blocker (open, with a merged PR) still counts
// in the marker of a blocked issue, so the marker names #5 although only #8 still blocks.
func TestChooseBlockedMarkerSkipsLapsedBlocker(t *testing.T) {
	f := outcomeFacts("3-blocked-issue")
	f.Blockers = []forge.Blocker{{Issue: 5, State: "OPEN", MergedPR: true}, {Issue: 8, State: "OPEN"}}
	o := Choose(f, nil, nil, judged(4, "b", "#7 Poort 4b: x — y"), outcomeLabels, outcomeTarget)
	want := protocol.TriageMarker{Gate: "4b", Blockers: []int{8}, Stop: true}
	if o.Row != RowBlocked || !reflect.DeepEqual(o.Marker, want) {
		t.Errorf("Row = %d, Marker = %+v; want RowBlocked, %+v", o.Row, o.Marker, want)
	}
}

// Classification: contract. Fails when a blocker that lapsed (open, with a merged PR) still
// counts as the sole active one for the forward past a blocker, or as a second one.
func TestChooseBlockedForwardLapsedBlocker(t *testing.T) {
	controller := forge.Blocker{Repo: "o/r", Issue: 114, State: "OPEN", Status: "Controller"}
	lapsed := forge.Blocker{Repo: "o/r", Issue: 115, State: "OPEN", MergedPR: true}
	got := Choose(blockedFacts(controller, lapsed), nil, nil, judged(4, "b", "#7 Poort 4b: x — y"), outcomeLabels, outcomeTarget)
	if got.Row != RowForward {
		t.Errorf("Row = %d, want RowForward", got.Row)
	}
}

// Classification: logic. Fails when a lone Controller blocker that is parked still counts as an
// active one, when a parked blocker in another repo is treated as parked of this repo, or when a
// Controller blocker without the label loses the #1004 exception.
func TestSoleActiveParkedControllerBlocker(t *testing.T) {
	controller := forge.Blocker{Repo: "o/r", Issue: 114, State: "OPEN", Status: "Controller"}
	elsewhere := forge.Blocker{Repo: "o/other", Issue: 114, State: "OPEN", Status: "Controller"}
	parked := outcomeTarget
	parked.Parked = map[int]bool{114: true}
	for _, tc := range []struct {
		name string
		t    Target
		b    forge.Blocker
		want bool
	}{
		{"TestSoleActiveRejectsParkedControllerBlocker", parked, controller, false},
		{"TestSoleActiveStillAcceptsControllerBlockerWithoutLabel", outcomeTarget, controller, true},
		{"parked number of another repo", parked, elsewhere, true},
	} {
		if got := tc.t.SoleActive(tc.b); got != tc.want {
			t.Errorf("%s: SoleActive = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// estimated returns a judgment with a size for the dev and agent clocks and an unknown lead clock.
func estimated(leadReason string) *Judgment {
	j := judged(4, "b", "#7 Poort 4b: x — y")
	j.Estimate = Estimate{
		{Clock: ClockDev, Size: SizeM, Reason: "r1"},
		{Clock: ClockAgent, Size: SizeS, Reason: "r2"},
		{Clock: ClockLead, Size: SizeUnknown, Reason: leadReason},
	}
	return j
}

func TestCommentShowsEstimate(t *testing.T) {
	for _, tc := range []struct{ name, language, want string }{
		{"nl", "nl", "**Schatting** · ontwikkelaar: M · agent: S · doorloop: onbekend (geen data) — bron: triage opus v1"},
		{"en", "en", "**Estimate** · developer: M · agent: S · lead time: unknown (geen data) — source: triage opus v1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := Choose(outcomeFacts(), nil, nil, estimated("geen data"), outcomeLabels, Target{Language: tc.language, Worktree: "/r", DefaultBranch: "main"})
			if !slices.Contains(strings.Split(o.Comment, "\n"), tc.want) {
				t.Errorf("comment lacks line %q:\n%s", tc.want, o.Comment)
			}
		})
	}
}

func TestCommentEstimateInvalidReasonIsTranslated(t *testing.T) {
	for _, tc := range []struct{ language, want string }{
		{"nl", "doorloop: onbekend (ongeldige schatting van het model)"},
		{"en", "lead time: unknown (invalid estimate from the model)"},
	} {
		o := Choose(outcomeFacts(), nil, nil, estimated(invalidEstimateReason), outcomeLabels, Target{Language: tc.language, Worktree: "/r", DefaultBranch: "main"})
		if !strings.Contains(o.Comment, tc.want) {
			t.Errorf("%s: comment lacks %q:\n%s", tc.language, tc.want, o.Comment)
		}
	}
}

func TestCommentEstimateReasonIsModelText(t *testing.T) {
	o := Choose(outcomeFacts(), nil, nil, estimated("zie #5 @bob"), outcomeLabels, Target{Language: "nl", Worktree: "/r", DefaultBranch: "main"})
	if !strings.Contains(o.Comment, "onbekend (zie #\u200d5 @\u200dbob)") {
		t.Errorf("reason not neutralised:\n%s", o.Comment)
	}
}

func TestCommentEstimateBeforeStopExpires(t *testing.T) {
	g0 := &Gate0{Blockers: []int{5}, Label: "3-blocked-external"}
	j := estimated("x")
	j.RouteLine = "#7 Poort 0: stop — #5, 3-blocked-external"
	o := Choose(outcomeFacts(), nil, g0, j, outcomeLabels, Target{Language: "nl"})
	est, exp := strings.Index(o.Comment, "**Schatting**"), strings.Index(o.Comment, protocol.Heading("triage_stop_expires", "nl"))
	if est < 0 || exp < 0 || est > exp {
		t.Errorf("estimate at %d, stop-expires at %d:\n%s", est, exp, o.Comment)
	}
}

func TestCommentWithoutEstimate(t *testing.T) {
	devs := []Deviation{{Kind: "missing"}}
	if o := Choose(outcomeFacts(), devs, nil, nil, outcomeLabels, Target{Language: "nl"}); o.Row != RowInvariant || strings.Contains(o.Comment, "Schatting") {
		t.Errorf("invariant comment shows an estimate:\n%s", o.Comment)
	}
	if o := Choose(outcomeFacts(), nil, nil, judged(4, "b", "#7 Poort 4b: x — y"), outcomeLabels, Target{Language: "nl"}); strings.Contains(o.Comment, "Schatting") {
		t.Errorf("empty estimate rendered:\n%s", o.Comment)
	}
}
