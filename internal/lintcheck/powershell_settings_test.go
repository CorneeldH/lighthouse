package lintcheck

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

const floorRule = "PSAvoidUsingInvokeExpression"

func names(items []psdItem) []string {
	var out []string
	for _, it := range items {
		out = append(out, it.Name)
	}
	return out
}

func mustParse(t *testing.T, src string) psdSettingsFile {
	t.Helper()
	f, err := parseSettings([]byte(src))
	if err != nil {
		t.Fatalf("parseSettings(%q): %v", src, err)
	}
	return f
}

func TestParseSettingsLiteral(t *testing.T) {
	f := mustParse(t, "@{\n  ExcludeRules = @('PSAvoidUsingInvokeExpression', 'Other')\n}")
	if got := names(f.Exclude); !reflect.DeepEqual(got, []string{floorRule, "Other"}) {
		t.Fatalf("Exclude = %v", got)
	}
	if f.Exclude[0].Line != 2 {
		t.Fatalf("line = %d, want 2", f.Exclude[0].Line)
	}
}

func TestParseSettingsIncludeAndRules(t *testing.T) {
	f := mustParse(t, "@{ IncludeRules = 'A','B' }")
	if !f.HasInclude || !reflect.DeepEqual(names(f.Include), []string{"A", "B"}) {
		t.Fatalf("bare list: %+v", f)
	}
	f = mustParse(t, "@{ IncludeRules = @(\n 'A'\n \"B\"\n C\n) }")
	if !reflect.DeepEqual(names(f.Include), []string{"A", "B", "C"}) {
		t.Fatalf("paren list: %+v", f.Include)
	}
	f = mustParse(t, "@{ Rules = @{ PSUseDeclaredVarsMoreThanAssignments = @{ Enable = $false }; Other = @{ Enable = $true; Foo = 1 } } }")
	if got := names(f.Disabled); !reflect.DeepEqual(got, []string{"PSUseDeclaredVarsMoreThanAssignments"}) {
		t.Fatalf("Disabled = %v", got)
	}
	if f.HasInclude {
		t.Fatal("HasInclude without key")
	}
}

func TestParseSettingsUnreadable(t *testing.T) {
	for _, src := range []string{
		"@{ ExcludeRules = $rules }",
		"@{ Rules = Get-Rules }",
		"@{ ExcludeRules = @(Get-X) }",
		"@{ ExcludeRules = @('A' }",
		"@{ ExcludeRules = @('A') ",
		"@{ Rules = @{ A = @{ Enable = $flag } } }",
		"@{ ExcludeRules = \"$x\" }",
		"@{ ExcludeRules = @('PSAvoid[*') }",
		"@{ IncludeRules = '[' }",
	} {
		_, err := parseSettings([]byte(src))
		var u UncheckedError
		if !errors.As(err, &u) {
			t.Errorf("%q: want UncheckedError, got %v", src, err)
		}
	}
	_, err := parseSettings([]byte("@{\n ExcludeRules = $rules }"))
	if err == nil || !strings.Contains(err.Error(), "2: cannot read ExcludeRules: not a literal") {
		t.Fatalf("message = %v", err)
	}
}

func TestParseSettingsIgnoresComments(t *testing.T) {
	f := mustParse(t, "@{\n# ExcludeRules = @('PSAvoidUsingInvokeExpression')\n<# ExcludeRules = $x\n#>\n IncludeRules = @('A') # trailing 'x'\n}")
	if len(f.Exclude) != 0 || !reflect.DeepEqual(names(f.Include), []string{"A"}) {
		t.Fatalf("%+v", f)
	}
	if f.Include[0].Line != 5 {
		t.Fatalf("line = %d, want 5", f.Include[0].Line)
	}
}

func TestParseSettingsCaseAndWildcard(t *testing.T) {
	f := mustParse(t, "@{ excluderules = @('psavoidusinginvokeexpression', 'PSAvoid*') }")
	if len(f.Exclude) != 2 {
		t.Fatalf("%+v", f)
	}
	got := settingsFindings(f, "s.psd1", []string{floorRule})
	if len(got) != 2 {
		t.Fatalf("findings = %+v", got)
	}
}

func TestParseSettingsNarrowingKeys(t *testing.T) {
	cases := []struct {
		src  string
		want []string
	}{
		{"@{ Severity = @('Error') }", []string{"Severity"}},
		{"@{ Severity = @('Error','warning','INFORMATION') }", nil},
		{"@{ CustomRulePath = @('./r.psm1') }", []string{"CustomRulePath"}},
		{"@{ CustomRulePath = @('./r.psm1'); IncludeDefaultRules = $true }", nil},
		{"@{ IncludeDefaultRules = $false }", []string{"IncludeDefaultRules"}},
	}
	for _, c := range cases {
		if got := names(mustParse(t, c.src).Narrowing); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: Narrowing = %v, want %v", c.src, got, c.want)
		}
	}
	for _, src := range []string{"@{ Severity = $s }", "@{ CustomRulePath = $p }", "@{ IncludeDefaultRules = $x }"} {
		if _, err := parseSettings([]byte(src)); err == nil {
			t.Errorf("%q: want error", src)
		}
	}
}

func TestSettingsFindingsNarrowing(t *testing.T) {
	f := mustParse(t, "@{\n Severity = @('Error')\n IncludeDefaultRules = $false\n}")
	got := settingsFindings(f, "s.psd1", []string{floorRule})
	if len(got) != 2 {
		t.Fatalf("findings = %+v", got)
	}
	if got[0].Msg != "settings Severity narrows the floor rules" || got[0].Line != 2 || got[0].File != "s.psd1" {
		t.Fatalf("got %+v", got[0])
	}
	if got[1].Msg != "settings IncludeDefaultRules narrows the floor rules" {
		t.Fatalf("got %+v", got[1])
	}
}

func TestSettingsFindings(t *testing.T) {
	floor := []string{floorRule, "PSAvoidUsingPlainTextForPassword"}
	f := mustParse(t, "@{ ExcludeRules = @('PSAvoidUsingInvokeExpression') }")
	got := settingsFindings(f, "s.psd1", floor)
	if len(got) != 1 || got[0].Msg != "floor rule "+floorRule+" excluded" {
		t.Fatalf("exclude: %+v", got)
	}
	f = mustParse(t, "@{ IncludeRules = @('PSAvoidUsingInvokeExpression') }")
	got = settingsFindings(f, "s.psd1", floor)
	if len(got) != 1 || got[0].Msg != "floor rule PSAvoidUsingPlainTextForPassword dropped from IncludeRules" {
		t.Fatalf("include: %+v", got)
	}
	f = mustParse(t, "@{ Rules = @{ PSAvoidUsingInvokeExpression = @{ Enable = $false } } }")
	got = settingsFindings(f, "s.psd1", floor)
	if len(got) != 1 || got[0].Msg != "floor rule "+floorRule+" disabled in Rules" {
		t.Fatalf("disabled: %+v", got)
	}
	if got := settingsFindings(mustParse(t, "@{ }"), "s.psd1", floor); len(got) != 0 {
		t.Fatalf("clean: %+v", got)
	}
	f = mustParse(t, "@{ IncludeRules = @('PSAvoid*') }")
	if got := settingsFindings(f, "s.psd1", floor); len(got) != 0 {
		t.Fatalf("wildcard include: %+v", got)
	}
}
