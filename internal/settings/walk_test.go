package settings

import (
	"testing"

	"github.com/CorneeldH/lighthouse/internal/packs"
)

// TestWalkReportsTheFirstError pins the message of each shape error and which one wins when a
// file has two: events in file order, then groups, then the matcher, the hooks array and the
// entries of a group.
func TestWalkReportsTheFirstError(t *testing.T) {
	const p = ".claude/settings.json: "
	cases := []struct{ name, doc, want string }{
		{"hooks", `{"hooks":1}`, p + `"hooks" is not an object`},
		{"event", `{"hooks":{"A":{}}}`, p + "hooks.A is not an array"},
		{"first event first", `{"hooks":{"A":[1],"B":{}}}`, p + "hooks.A[0] is not an object"},
		{"second event", `{"hooks":{"A":[],"B":{}}}`, p + "hooks.B is not an array"},
		{"group", `{"hooks":{"A":[{"hooks":[]},1]}}`, p + "hooks.A[1] is not an object"},
		{"matcher before hooks", `{"hooks":{"A":[{"matcher":1}]}}`, p + "hooks.A[0].matcher is not a string"},
		{"hooks array", `{"hooks":{"A":[{"matcher":"m"}]}}`, p + "hooks.A[0].hooks is not an array"},
		{"hooks array before entries", `{"hooks":{"A":[{"hooks":{}},{"hooks":[1]}]}}`, p + "hooks.A[0].hooks is not an array"},
		{"entry", `{"hooks":{"A":[{"hooks":[{"type":"prompt"},1]}]}}`, p + "hooks.A[0].hooks[1] is not an object"},
		{"command type", `{"hooks":{"A":[{"hooks":[{"command":1,"type":"command"}]}]}}`, p + "hooks.A[0].hooks[0].command is not a string"},
		{"command missing", `{"hooks":{"A":[{"hooks":[{"type":"command"}]}]}}`, p + "hooks.A[0].hooks[0] has type command but no command"},
		{"earlier group before later entry", `{"hooks":{"A":[{"hooks":[]},{"hooks":[1]},{"hooks":{}}]}}`, p + "hooks.A[1].hooks[0] is not an object"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, _, err := walk(parse(t, c.doc))
			if err == nil || err.Error() != c.want {
				t.Errorf("err = %v, want %q", err, c.want)
			}
		})
	}
}

func TestWalkGroups(t *testing.T) {
	doc := parse(t, `{"hooks":{"A":[{"matcher":"m","hooks":[{"type":"command","command":"x"}]},{"hooks":[]}],"B":[{"hooks":[{"type":"prompt"}]}]}}`)
	events, groups, err := walk(doc)
	if err != nil || events == nil || len(groups) != 3 {
		t.Fatalf("events %v, groups %d, err %v", events, len(groups), err)
	}
	want := []struct {
		event   string
		index   int
		matcher string
		entries int
	}{{"A", 0, "m", 1}, {"A", 1, "", 0}, {"B", 0, "", 1}}
	for i, w := range want {
		g := groups[i]
		if g.event != w.event || g.index != w.index || g.matcher != w.matcher || len(g.entries) != w.entries {
			t.Errorf("group %d = %s/%d/%q/%d, want %+v", i, g.event, g.index, g.matcher, len(g.entries), w)
		}
	}
	events, groups, err = walk(parse(t, `{"model":"x"}`))
	if events != nil || groups != nil || err != nil {
		t.Errorf("without hooks: %v %v %v", events, groups, err)
	}
}

// TestApplyLeavesTheDocAloneOnAnError pins that a file Apply does not understand is not rewritten.
func TestApplyLeavesTheDocAloneOnAnError(t *testing.T) {
	const doc = `{"model":"x","hooks":{"A":[{"hooks":[` + lhEntry15 + `]}],"B":{}}}`
	o := parse(t, doc)
	if err := Apply(o, []packs.Registration{lh(t, "15")}); err == nil {
		t.Fatal("want error")
	}
	if got := compact(t, o); got != doc {
		t.Errorf("doc changed:\n%s", got)
	}
}

func TestApplyMovesAnEntryToItsOwnGroup(t *testing.T) {
	// The id of a hook holds the matcher: the entry under Edit is not the wanted one under Bash.
	doc := `{"hooks":{"PreToolUse":[{"matcher":"Edit","hooks":[` + lhEntry15 + `]},{"matcher":"Write","hooks":[{"type":"command","command":"w.sh"}]}]}}`
	want := `{"hooks":{"PreToolUse":[{"matcher":"Write","hooks":[{"type":"command","command":"w.sh"}]},{"matcher":"Bash","hooks":[` + lhEntry15 + `]}]}}`
	if got := apply(t, doc, lh(t, "15")); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestApplyDropsADuplicateOfAWantedEntry(t *testing.T) {
	doc := `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[` + lhEntry15 + `,{"type":"command","command":"a.sh"},` + lhEntry15 + `]},{"matcher":"Bash","hooks":[` + lhEntry15 + `]}]}}`
	want := `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[` + lhEntry15 + `,{"type":"command","command":"a.sh"}]}]}}`
	if got := apply(t, doc, lh(t, "15")); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestApplyWantedTwice(t *testing.T) {
	want := `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[` + lhEntry15 + `]}]}}`
	if got := apply(t, `{}`, lh(t, "15"), lh(t, "15")); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestApplyKeepsAnEmptiedEventsOtherGroupsInOrder(t *testing.T) {
	doc := `{"hooks":{"E":[{"matcher":"a","hooks":[{"type":"command","command":"a.sh"}]},{"matcher":"Bash","hooks":[` + lhEntry15 + `]},{"matcher":"c","hooks":[{"type":"command","command":"c.sh"}]}]}}`
	want := `{"hooks":{"E":[{"matcher":"a","hooks":[{"type":"command","command":"a.sh"}]},{"matcher":"c","hooks":[{"type":"command","command":"c.sh"}]}]}}`
	o := parse(t, doc)
	if err := Apply(o, nil); err != nil {
		t.Fatal(err)
	}
	if got := compact(t, o); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}
