package settings

import (
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/orderedjson"
	"github.com/CorneeldH/lighthouse/internal/packs"
)

const lhCmd = `"$CLAUDE_PROJECT_DIR"/.claude/hooks/lighthouse/g.sh`

func parse(t *testing.T, s string) *orderedjson.Object {
	t.Helper()
	v, err := orderedjson.Parse([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return v.(*orderedjson.Object)
}

func compact(t *testing.T, o *orderedjson.Object) string {
	t.Helper()
	b, err := orderedjson.Marshal(o)
	if err != nil {
		t.Fatal(err)
	}
	// Compact, in file order: strip the whitespace of the pretty form outside strings.
	var sb strings.Builder
	inString := false
	for i := 0; i < len(b); i++ {
		c := b[i]
		if c == '"' && (i == 0 || b[i-1] != '\\') {
			inString = !inString
		}
		if !inString && (c == ' ' || c == '\n') {
			continue
		}
		sb.WriteByte(c)
	}
	return sb.String()
}

func reg(t *testing.T, event, matcher, entry string) packs.Registration {
	t.Helper()
	return packs.Registration{Event: event, Matcher: matcher, Entry: parse(t, entry)}
}

func lh(t *testing.T, timeout string) packs.Registration {
	return reg(t, "PreToolUse", "Bash", `{"type":"command","command":"\"$CLAUDE_PROJECT_DIR\"/.claude/hooks/lighthouse/g.sh","timeout":`+timeout+`}`)
}

const lhEntry15 = `{"type":"command","command":"\"$CLAUDE_PROJECT_DIR\"/.claude/hooks/lighthouse/g.sh","timeout":15}`

func apply(t *testing.T, doc string, want ...packs.Registration) string {
	t.Helper()
	o := parse(t, doc)
	if err := Apply(o, want); err != nil {
		t.Fatal(err)
	}
	return compact(t, o)
}

func TestApplyAppendsToExistingGroup(t *testing.T) {
	doc := `{"permissions":{"allow":[]},"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"x.sh"}]}]},"env":{"A":"1"}}`
	want := `{"permissions":{"allow":[]},"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"x.sh"},` + lhEntry15 + `]}]},"env":{"A":"1"}}`
	if got := apply(t, doc, lh(t, "15")); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestApplyNewGroupAtEnd(t *testing.T) {
	doc := `{"hooks":{"PreToolUse":[{"matcher":"Edit","hooks":[{"type":"command","command":"e.sh"}]}]}}`
	want := `{"hooks":{"PreToolUse":[{"matcher":"Edit","hooks":[{"type":"command","command":"e.sh"}]},{"matcher":"Bash","hooks":[` + lhEntry15 + `]}]}}`
	if got := apply(t, doc, lh(t, "15")); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestApplyNewEventAndHooks(t *testing.T) {
	if got, want := apply(t, `{"model":"x"}`, lh(t, "15")), `{"model":"x","hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[`+lhEntry15+`]}]}}`; got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	doc := `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"s.sh"}]}]}}`
	want := `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"s.sh"}]}],"PreToolUse":[{"matcher":"Bash","hooks":[` + lhEntry15 + `]}]}}`
	if got := apply(t, doc, lh(t, "15")); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestApplyReplacesInPlace(t *testing.T) {
	doc := `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"a.sh"},{"type":"command","command":"\"$CLAUDE_PROJECT_DIR\"/.claude/hooks/lighthouse/g.sh","timeout":5},{"type":"command","command":"b.sh"}]}]}}`
	want := `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"a.sh"},` + lhEntry15 + `,{"type":"command","command":"b.sh"}]}]}}`
	if got := apply(t, doc, lh(t, "15")); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestApplyRemovesDropped(t *testing.T) {
	doc := `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"a.sh"},` + lhEntry15 + `]},{"matcher":"Edit","hooks":[` + lhEntry15 + `]},{"matcher":"Read","hooks":[]}],"Stop":[{"hooks":[` + lhEntry15 + `]}]}}`
	want := `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"a.sh"}]},{"matcher":"Read","hooks":[]}]}}`
	if got := apply(t, doc); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestApplyIsIdempotent(t *testing.T) {
	doc := `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"a.sh"}]}]}}`
	once := apply(t, doc, lh(t, "15"))
	if twice := apply(t, once, lh(t, "15")); twice != once {
		t.Fatalf("second apply changed\n%s\n%s", once, twice)
	}
}

func TestApplyNoMatcher(t *testing.T) {
	doc := `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"s.sh"}]}]}}`
	r := reg(t, "Stop", "", `{"type":"command","command":"\"$CLAUDE_PROJECT_DIR\"/.claude/hooks/lighthouse/g.sh"}`)
	want := `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"s.sh"},{"type":"command","command":"\"$CLAUDE_PROJECT_DIR\"/.claude/hooks/lighthouse/g.sh"}]}]}}`
	if got := apply(t, doc, r); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	if got := apply(t, `{}`, r); strings.Contains(got, "matcher") {
		t.Fatalf("new group got a matcher: %s", got)
	}
}

func TestRejectsShape(t *testing.T) {
	cases := map[string]string{
		"hooks as array":          `{"hooks":[]}`,
		"event as object":         `{"hooks":{"PreToolUse":{}}}`,
		"group not object":        `{"hooks":{"PreToolUse":[1]}}`,
		"group without hooks":     `{"hooks":{"PreToolUse":[{"matcher":"Bash"}]}}`,
		"matcher not string":      `{"hooks":{"PreToolUse":[{"matcher":1,"hooks":[]}]}}`,
		"entry not object":        `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":["x"]}]}}`,
		"command hook no command": `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command"}]}]}}`,
		"command not string":      `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":1}]}]}}`,
	}
	for name, doc := range cases {
		t.Run(name, func(t *testing.T) {
			o := parse(t, doc)
			err := Apply(o, []packs.Registration{lh(t, "15")})
			if err == nil || !strings.Contains(err.Error(), "hooks") {
				t.Fatalf("err = %v", err)
			}
			if _, err := Registrations(o); err == nil {
				t.Fatal("Registrations accepted it")
			}
		})
	}
}

func TestPromptHookWithoutCommandIsFine(t *testing.T) {
	doc := `{"hooks":{"Stop":[{"hooks":[{"type":"prompt","prompt":"check"}]}]}}`
	if got := apply(t, doc); got != doc {
		t.Fatalf("got %s", got)
	}
}

func TestRegistrationsAndCommands(t *testing.T) {
	o := parse(t, `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"a.sh"},`+lhEntry15+`]}],"Stop":[{"hooks":[{"type":"prompt","prompt":"p"}]}]}}`)
	regs, err := Registrations(o)
	if err != nil {
		t.Fatal(err)
	}
	if len(regs) != 3 || regs[1].Event != "PreToolUse" || regs[1].Matcher != "Bash" || regs[2].Event != "Stop" || regs[2].Matcher != "" {
		t.Fatalf("regs = %+v", regs)
	}
	cmds, err := Commands(o)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(cmds, "|") != "a.sh|"+lhCmd {
		t.Fatalf("cmds = %v", cmds)
	}
}

func applyAllow(t *testing.T, doc string, want, drop []string) string {
	t.Helper()
	o := parse(t, doc)
	if err := ApplyAllow(o, want, drop); err != nil {
		t.Fatal(err)
	}
	return compact(t, o)
}

func TestApplyAllowAppends(t *testing.T) {
	got := applyAllow(t, `{"permissions":{"allow":["Bash(gh *)","Read(x)"],"deny":["y"]},"hooks":{}}`, []string{"Read(x)", "Bash(z)"}, nil)
	if got != `{"permissions":{"allow":["Bash(gh *)","Read(x)","Bash(z)"],"deny":["y"]},"hooks":{}}` {
		t.Fatal(got)
	}
}

func TestApplyAllowCreatesMissingParts(t *testing.T) {
	if got := applyAllow(t, `{"hooks":{}}`, []string{"Bash(z)"}, nil); got != `{"hooks":{},"permissions":{"allow":["Bash(z)"]}}` {
		t.Fatal(got)
	}
	if got := applyAllow(t, `{"permissions":{"deny":["y"]}}`, []string{"Bash(z)"}, nil); got != `{"permissions":{"deny":["y"],"allow":["Bash(z)"]}}` {
		t.Fatal(got)
	}
}

func TestApplyAllowDrops(t *testing.T) {
	got := applyAllow(t, `{"permissions":{"allow":["a","b","c"]}}`, []string{"c"}, []string{"b", "absent"})
	if got != `{"permissions":{"allow":["a","c"]}}` {
		t.Fatal(got)
	}
}

func TestApplyAllowNothingToDoLeavesDocAlone(t *testing.T) {
	if got := applyAllow(t, `{"hooks":{}}`, nil, []string{"b"}); got != `{"hooks":{}}` {
		t.Fatal(got)
	}
}

func TestApplyAllowIdempotent(t *testing.T) {
	once := applyAllow(t, `{"permissions":{"allow":["a"]}}`, []string{"b"}, nil)
	if twice := applyAllow(t, once, []string{"b"}, nil); twice != once {
		t.Fatalf("%s != %s", twice, once)
	}
}

func TestAllowRejectsShape(t *testing.T) {
	for _, doc := range []string{
		`{"permissions":[]}`,
		`{"permissions":{"allow":"a"}}`,
		`{"permissions":{"allow":["a",1]}}`,
	} {
		if _, err := Allow(parse(t, doc)); err == nil || !strings.Contains(err.Error(), "permissions") {
			t.Errorf("%s: err = %v", doc, err)
		}
		if err := ApplyAllow(parse(t, doc), []string{"x"}, nil); err == nil {
			t.Errorf("%s: ApplyAllow accepted it", doc)
		}
	}
}

func TestResponseLanguage(t *testing.T) {
	cases := []struct{ code, want string }{
		{"", ""},
		{"en", ""},
		{"EN", ""},
		{"nl", "dutch"},
		{"NL", "dutch"},
		{" nl ", "dutch"},
		{"de", "de"},
	}
	for _, c := range cases {
		if got := ResponseLanguage(c.code); got != c.want {
			t.Errorf("ResponseLanguage(%q) = %q, want %q", c.code, got, c.want)
		}
	}
}

func TestApplyLanguage(t *testing.T) {
	cases := []struct {
		name, doc, want, out, kept string
	}{
		{"absent is set last", `{"hooks":{}}`, "dutch", `{"hooks":{},"language":"dutch"}`, ""},
		{"same value stays", `{"language":"dutch","hooks":{}}`, "dutch", `{"language":"dutch","hooks":{}}`, ""},
		{"other value is the project's", `{"language":"english"}`, "dutch", `{"language":"english"}`, "english"},
		{"non-string value is the project's", `{"language":7}`, "dutch", `{"language":7}`, "7"},
		{"nothing wanted leaves it alone", `{"language":"english"}`, "", `{"language":"english"}`, ""},
		{"nothing wanted adds nothing", `{}`, "", `{}`, ""},
	}
	for _, c := range cases {
		doc := parse(t, c.doc)
		kept := ApplyLanguage(doc, c.want)
		if got := compact(t, doc); got != c.out || kept != c.kept {
			t.Errorf("%s: doc %s kept %q, want %s kept %q", c.name, got, kept, c.out, c.kept)
		}
	}
}

func TestApplyAutoMemory(t *testing.T) {
	cases := []struct {
		name, doc, stand, out string
		changed               bool
		kept                  any
	}{
		{"absent, on", `{"a":1}`, "on", `{"a":1,"autoMemoryEnabled":false}`, true, nil},
		{"absent, log", `{"a":1}`, "log", `{"a":1,"autoMemoryEnabled":false}`, true, nil},
		{"absent, off", `{"a":1}`, "off", `{"a":1,"autoMemoryEnabled":false}`, true, nil},
		{"false, on", `{"autoMemoryEnabled":false,"a":1}`, "on", `{"autoMemoryEnabled":false,"a":1}`, false, nil},
		{"false, log", `{"autoMemoryEnabled":false,"a":1}`, "log", `{"autoMemoryEnabled":false,"a":1}`, false, nil},
		{"false, off", `{"autoMemoryEnabled":false,"a":1}`, "off", `{"autoMemoryEnabled":false,"a":1}`, false, nil},
		{"true, on", `{"autoMemoryEnabled":true,"a":1}`, "on", `{"autoMemoryEnabled":false,"a":1}`, true, true},
		{"true, log", `{"autoMemoryEnabled":true,"a":1}`, "log", `{"autoMemoryEnabled":true,"a":1}`, false, true},
		{"true, off", `{"autoMemoryEnabled":true,"a":1}`, "off", `{"autoMemoryEnabled":true,"a":1}`, false, nil},
	}
	for _, c := range cases {
		doc := parse(t, c.doc)
		changed, kept := ApplyAutoMemory(doc, c.stand)
		if got := compact(t, doc); got != c.out || changed != c.changed || kept != c.kept {
			t.Errorf("%s: doc %s changed %v kept %v, want %s changed %v kept %v", c.name, got, changed, kept, c.out, c.changed, c.kept)
		}
	}
}

func TestApplyPluginAbsent(t *testing.T) {
	doc := parse(t, `{}`)
	changed := ApplyPlugin(doc, SuperpowersPlugin)
	want := `{"enabledPlugins":{"` + SuperpowersPlugin + `":true}}`
	if got := compact(t, doc); got != want || !changed {
		t.Errorf("doc %s changed %v, want %s changed true", got, changed, want)
	}
}

func TestApplyPluginKeepsFalse(t *testing.T) {
	in := `{"enabledPlugins":{"` + SuperpowersPlugin + `":false}}`
	doc := parse(t, in)
	changed := ApplyPlugin(doc, SuperpowersPlugin)
	if got := compact(t, doc); got != in || changed {
		t.Errorf("doc %s changed %v, want %s changed false", got, changed, in)
	}
}

func TestApplyPluginKeepsOthers(t *testing.T) {
	doc := parse(t, `{"a":1,"enabledPlugins":{"x@y":true},"b":2}`)
	changed := ApplyPlugin(doc, SuperpowersPlugin)
	want := `{"a":1,"enabledPlugins":{"x@y":true,"` + SuperpowersPlugin + `":true},"b":2}`
	if got := compact(t, doc); got != want || !changed {
		t.Errorf("doc %s changed %v, want %s changed true", got, changed, want)
	}
}

func TestApplyPluginNull(t *testing.T) {
	doc := parse(t, `{"enabledPlugins":null,"b":2}`)
	changed := ApplyPlugin(doc, SuperpowersPlugin)
	want := `{"enabledPlugins":{"` + SuperpowersPlugin + `":true},"b":2}`
	if got := compact(t, doc); got != want || !changed {
		t.Errorf("doc %s changed %v, want %s changed true", got, changed, want)
	}
}

func TestApplyPluginWrongType(t *testing.T) {
	in := `{"enabledPlugins":"nope"}`
	doc := parse(t, in)
	changed := ApplyPlugin(doc, SuperpowersPlugin)
	if got := compact(t, doc); got != in || changed {
		t.Errorf("doc %s changed %v, want %s changed false", got, changed, in)
	}
}

// Red if init stops turning the auto-mode-setup dialog off in a settings.json without the key.
func TestApplyAutoModeSetupOffAbsent(t *testing.T) {
	doc := parse(t, `{"a":1}`)
	changed := ApplyAutoModeSetupOff(doc)
	want := `{"a":1,"skillOverrides":{"auto-mode-setup":"off"}}`
	if got := compact(t, doc); got != want || !changed {
		t.Errorf("doc %s changed %v, want %s changed true", got, changed, want)
	}
}

// Red if init overrides a value the project set for auto-mode-setup, false positive "on" included.
func TestApplyAutoModeSetupOffKeepsExistingValue(t *testing.T) {
	for _, v := range []string{`"on"`, `"off"`, `"name-only"`} {
		in := `{"skillOverrides":{"auto-mode-setup":` + v + `}}`
		doc := parse(t, in)
		changed := ApplyAutoModeSetupOff(doc)
		if got := compact(t, doc); got != in || changed {
			t.Errorf("doc %s changed %v, want %s changed false", got, changed, in)
		}
	}
}

// Red if init drops or reorders another skill override of the project.
func TestApplyAutoModeSetupOffKeepsOtherOverrides(t *testing.T) {
	doc := parse(t, `{"skillOverrides":{"x":"on"},"b":2}`)
	changed := ApplyAutoModeSetupOff(doc)
	want := `{"skillOverrides":{"x":"on","auto-mode-setup":"off"},"b":2}`
	if got := compact(t, doc); got != want || !changed {
		t.Errorf("doc %s changed %v, want %s changed true", got, changed, want)
	}
}

func TestApplyAutoModeSetupOffNullAndWrongType(t *testing.T) {
	doc := parse(t, `{"skillOverrides":null}`)
	if !ApplyAutoModeSetupOff(doc) || compact(t, doc) != `{"skillOverrides":{"auto-mode-setup":"off"}}` {
		t.Errorf("null: doc %s", compact(t, doc))
	}
	in := `{"skillOverrides":"nope"}`
	doc = parse(t, in)
	if ApplyAutoModeSetupOff(doc) || compact(t, doc) != in {
		t.Errorf("wrong type: doc %s", compact(t, doc))
	}
}
