package lintcheck

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

var psFloor = []string{
	"PSAvoidUsingInvokeExpression", "PSAvoidUsingPlainTextForPassword",
	"PSAvoidUsingConvertToSecureStringWithPlainText", "PSAvoidUsingEmptyCatchBlock",
	"PSUseDeclaredVarsMoreThanAssignments",
}

const (
	psShellKey = "shell: pwsh"
	psCall     = "Invoke-ScriptAnalyzer -Path . -Recurse -EnableExit"
	psRepo     = ".lighthouse/scripts/psscriptanalyzer-repo.ps1"
)

// psStep is one workflow step with a block run script and extra keys (shell:, env:, …).
func psStep(run string, keys ...string) string {
	b := "      - run: |\n"
	for _, l := range strings.Split(run, "\n") {
		b += "          " + l + "\n"
	}
	for _, k := range keys {
		b += "        " + k + "\n"
	}
	return b
}

// psWorkflow is a push workflow with one job "lint" on ubuntu whose steps are the given ones.
func psWorkflow(steps ...string) string {
	return "on: [push]\njobs:\n  lint:\n    runs-on: ubuntu-latest\n    steps:\n" + strings.Join(steps, "")
}

func psStepsOf(t *testing.T, steps ...string) []Step {
	t.Helper()
	return stepsOf(t, map[string]string{wf + "ci.yml": psWorkflow(steps...)})
}

func psAllRules() string { return strings.Join(psFloor, ",") }

func TestPsCallsVerdicts(t *testing.T) {
	cases := []struct {
		name   string
		step   string
		want   Verdict
		reason string // a part of the reason, "" for none
	}{
		{"pwsh step", psStep(psCall, psShellKey), Valid, ""},
		{"backtick continuation", psStep("Invoke-ScriptAnalyzer -Path . -Recurse `\n  -EnableExit", psShellKey), Valid, ""},
		{"backtick glued to a word", psStep("Invoke-ScriptAnalyzer -Path . -Recurse`\n  -EnableExit", psShellKey), Valid, ""},
		{"pwsh -Command in bash", psStep(`pwsh -NoProfile -Command "Invoke-ScriptAnalyzer -Path . -EnableExit"`), Valid, ""},
		{"repo script through pwsh -File", psStep("pwsh -File " + psRepo + " -Path x.ps1 -Rules " + psAllRules() + " -Version 1.23.0"), Valid, ""},
		{"repo script in pwsh step", psStep("& ./"+psRepo+" -Path x.ps1 -Rules '"+psAllRules()+"' -Version 1.23.0", psShellKey), Valid, ""},
		{"last after a semicolon", psStep("Write-Host start; "+psCall, psShellKey), Valid, ""},
		{"if block before the call", psStep("if ($true) { Write-Host x }\n"+psCall, psShellKey), Valid, ""},
		{"lower case", psStep("invoke-scriptanalyzer -path . -enableexit", psShellKey), Valid, ""},
		{"severity covers all", psStep(psCall+" -Severity Error,Warning,Information", psShellKey), Valid, ""},
		{"include rule covers the floor", psStep(psCall+" -IncludeRule PSAvoid*,PSUseDeclaredVarsMoreThanAssignments", psShellKey), Valid, ""},
		{"error action stop", psStep(psCall+" -ErrorAction Stop", psShellKey), Valid, ""},
		{"redirection", psStep(psCall+" 2>&1", psShellKey), Valid, ""},

		{"bare call", psStep("Invoke-ScriptAnalyzer -Path . -Recurse", psShellKey), Unrecognised, psNoExit},
		{"enable-exit in a comment", psStep("Invoke-ScriptAnalyzer -Path . -Recurse # -EnableExit", psShellKey), Unrecognised, psNoExit},
		{"enable-exit in a block comment", psStep("Invoke-ScriptAnalyzer -Path . <# -EnableExit #>", psShellKey), Unrecognised, psNoExit},
		{"enable-exit only in Write-Host", psStep("Write-Host 'Invoke-ScriptAnalyzer -EnableExit'\nInvoke-ScriptAnalyzer -Path .", psShellKey), Unrecognised, psNoExit},
		{"enable-exit false", psStep("Invoke-ScriptAnalyzer -Path . -EnableExit:$false", psShellKey), Unrecognised, psNoExit},
		{"or true in pwsh", psStep(psCall+" || true", psShellKey), Unrecognised, "chain"},
		{"or true in bash", psStep("pwsh -c '" + psCall + "' || true"), Unrecognised, "||"},
		{"continue-on-error", psStep(psCall, psShellKey, "continue-on-error: true"), Unrecognised, "continue-on-error"},
		{"inside if", psStep("if ($false) { "+psCall+" }", psShellKey), Unrecognised, "block"},
		{"inside multi-line try", psStep("try {\n  "+psCall+"\n} catch { }", psShellKey), Unrecognised, "block"},
		{"pipe in pwsh", psStep(psCall+" | Out-Null", psShellKey), Unrecognised, "pipeline"},
		{"pipe in bash", psStep(`pwsh -c "` + psCall + `" | tee log`), Unrecognised, "pipe"},
		{"and chain in pwsh", psStep(psCall+" && Write-Host ok", psShellKey), Unrecognised, "chain"},
		{"not last in pwsh", psStep(psCall+"\nWrite-Host done", psShellKey), Unrecognised, "last statement"},
		{"semicolon after in pwsh", psStep(psCall+"; Write-Host done", psShellKey), Unrecognised, "last statement"},
		{"not last inside -Command", psStep(`pwsh -c "` + psCall + `; exit 0"`), Unrecognised, "last statement"},
		{"bash {0}", psStep("pwsh -c '"+psCall+"'", "shell: bash {0}"), Unrecognised, "does not stop"},
		{"set +e in bash", psStep("set +e\npwsh -c '" + psCall + "'\necho done"), Unrecognised, "set +e"},
		{"error action silently continue", psStep(psCall+" -ErrorAction SilentlyContinue", psShellKey), Unrecognised, "-ErrorAction"},
		{"fix", psStep(psCall+" -Fix", psShellKey), Unrecognised, "-Fix"},
		{"unknown parameter", psStep(psCall+" -Bogus", psShellKey), Unrecognised, "-Bogus"},
		{"direct call in bash", psStep(psCall), Unrecognised, "call through"},
		{"through bash -c", psStep(`bash -c "pwsh -c '` + psCall + `'"`), Unrecognised, "call through bash"},
		{"shell powershell", psStep(psCall, "shell: powershell"), Unrecognised, "not pwsh"},
		{"assigned to a variable", psStep("$r = "+psCall, psShellKey), Unrecognised, "not called directly"},
		{"subexpression", psStep("("+psCall+")", psShellKey), Unrecognised, "not called directly"},
		{"trap", psStep("trap { continue }\n"+psCall, psShellKey), Unrecognised, "trap"},
		{"here-string", psStep("$x = @'\nhi\n'@\n"+psCall, psShellKey), Unrecognised, "not placeable"},
		{"background job", psStep(psCall+" &", psShellKey), Unrecognised, "background"},
		{"repo script rules as an array", psStep("& ./"+psRepo+" -Path x.ps1 -Rules "+psAllRules()+" -Version 1.23.0", psShellKey), Unrecognised, "-Rules"},
		{"repo script without rules", psStep("pwsh -File " + psRepo + " -Path x.ps1 -Version 1.23.0"), Unrecognised, "-Rules"},

		{"splat", psStep("$p = @{ ExcludeRule = 'PSAvoidUsingInvokeExpression' }\nInvoke-ScriptAnalyzer -Path . @p -EnableExit", psShellKey), Unrecognised, "splat"},
		{"splat as a value", psStep("Invoke-ScriptAnalyzer -Path @p -EnableExit", psShellKey), Unrecognised, "splat"},
		{"exit before", psStep("exit 0\n"+psCall, psShellKey), Unrecognised, "exit or return"},
		{"return before", psStep("Write-Host x; return\n"+psCall, psShellKey), Unrecognised, "exit or return"},
		{"exit inside if before", psStep("if ($env:SKIP) { exit 0 }\n"+psCall, psShellKey), Unrecognised, "exit or return"},
		{"break at the top before", psStep("break\n"+psCall, psShellKey), Unrecognised, "exit or return"},
		{"exit inside -Command", psStep(`pwsh -c "exit 0; ` + psCall + `"`), Unrecognised, "exit or return"},
		{"mentions in output and comments are harmless", psStep("Write-Host 'Invoke-ScriptAnalyzer'\n# Invoke-ScriptAnalyzer\n"+psCall, psShellKey), Valid, ""},

		{"exclude rule", psStep(psCall+" -ExcludeRule PSAvoidUsingInvokeExpression", psShellKey), Narrowed, "PSAvoidUsingInvokeExpression"},
		{"exclude rule by wildcard", psStep(psCall+" -ExcludeRule psavoid*", psShellKey), Narrowed, "PSAvoidUsingInvokeExpression"},
		{"exclude rule abbreviated", psStep(psCall+" -Exclude PSAvoidUsingEmptyCatchBlock", psShellKey), Narrowed, "PSAvoidUsingEmptyCatchBlock"},
		{"include rule misses the floor", psStep(psCall+" -IncludeRule PSAvoidUsingInvokeExpression", psShellKey), Narrowed, "PSAvoidUsingPlainTextForPassword"},
		{"severity error", psStep(psCall+" -Severity Error", psShellKey), Narrowed, "-Severity"},
		{"custom rule path alone", psStep(psCall+" -CustomRulePath ./rules", psShellKey), Narrowed, "-CustomRulePath"},
		{"custom rule path, default rules off", psStep(psCall+" -CustomRulePath ./rules -IncludeDefaultRules:$false", psShellKey), Narrowed, "-CustomRulePath"},
		{"exclude rule malformed wildcard", psStep(psCall+" -ExcludeRule 'PSAvoid[*'", psShellKey), Unrecognised, "wildcard"},
		{"repo script misses a rule", psStep("pwsh -File " + psRepo + " -Path x.ps1 -Rules " + strings.Join(psFloor[1:], ",") + " -Version 1.23.0"), Narrowed, "PSAvoidUsingInvokeExpression"},
		{"repo script rules by wildcard", psStep("pwsh -File " + psRepo + " -Path x.ps1 -Rules PSAvoid*,PSUseDeclaredVarsMoreThanAssignments -Version 1.23.0"), Narrowed, "PSAvoidUsingInvokeExpression"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			calls, _ := psCalls(psStepsOf(t, c.step), psFloor)
			if len(calls) != 1 {
				t.Fatalf("want 1 call, got %d: %+v", len(calls), calls)
			}
			checkPsVerdict(t, calls[0], c.want, c.reason)
		})
	}
}

// checkPsVerdict asserts the verdict, that the reason holds part, that every Unrecognised reason
// names -EnableExit and that a valid call has no reason.
func checkPsVerdict(t *testing.T, got Call, want Verdict, part string) {
	t.Helper()
	if got.Verdict != want || got.Linter != psLinter {
		t.Fatalf("verdict %v (%s) linter %s, want %v", got.Verdict, got.Reason, got.Linter, want)
	}
	switch {
	case want == Valid && got.Reason != "":
		t.Fatalf("valid call with reason %q", got.Reason)
	case !strings.Contains(got.Reason, part):
		t.Fatalf("reason %q, want it to contain %q", got.Reason, part)
	case want == Unrecognised && !strings.Contains(got.Reason, "-EnableExit"):
		t.Fatalf("reason %q does not name -EnableExit", got.Reason)
	}
}

// A statement that names the linter without calling it can redefine or configure the call: no
// call in that script counts, so wiredCall finds no valid one.
func TestPsCallsRedefinedNeverValid(t *testing.T) {
	for name, step := range map[string]string{
		"function":                         psStep("function Invoke-ScriptAnalyzer { }\n"+psCall, psShellKey),
		"alias":                            psStep("Set-Alias Invoke-ScriptAnalyzer Write-Output\n"+psCall, psShellKey),
		"default values":                   psStep("$PSDefaultParameterValues['Invoke-ScriptAnalyzer:ExcludeRule'] = 'PSAvoidUsingInvokeExpression'\n"+psCall, psShellKey),
		"inside -Command":                  psStep(`pwsh -c "Set-Alias Invoke-ScriptAnalyzer Write-Output; ` + psCall + `"`),
		"default values for every command": psStep("$PSDefaultParameterValues = @{ '*:ExcludeRule' = 'PSAvoidUsingInvokeExpression' }\n"+psCall, psShellKey),
		"default severity by index":        psStep("$PSDefaultParameterValues['*:Severity'] = 'Error'\n"+psCall, psShellKey),
	} {
		t.Run(name, func(t *testing.T) {
			calls, _ := psCalls(psStepsOf(t, step), psFloor)
			if len(calls) != 2 {
				t.Fatalf("want the mention and the call, got %+v", calls)
			}
			checkPsVerdict(t, calls[0], Unrecognised, "not called directly")
			checkPsVerdict(t, calls[1], Unrecognised, "redefine")
		})
	}
}

func TestPsCallsNotFound(t *testing.T) {
	for name, step := range map[string]string{
		"no call":                 psStep("Write-Host hi", psShellKey),
		"only in Write-Host":      psStep("Write-Host 'Invoke-ScriptAnalyzer -EnableExit'", psShellKey),
		"only in a string":        psStep(`"Invoke-ScriptAnalyzer -EnableExit"`, psShellKey),
		"only in a comment":       psStep("# Invoke-ScriptAnalyzer -EnableExit", psShellKey),
		"echo in bash":            psStep("echo Invoke-ScriptAnalyzer -EnableExit"),
		"install only":            psStep("Install-Module PSScriptAnalyzer -RequiredVersion 1.23.0 -Force", psShellKey),
		"step that never runs":    psStep(psCall, psShellKey, "if: false"),
		"another script by -File": psStep("pwsh -File ./build.ps1"),
	} {
		t.Run(name, func(t *testing.T) {
			if calls, _ := psCalls(psStepsOf(t, step), psFloor); len(calls) != 0 {
				t.Fatalf("want no call, got %+v", calls)
			}
		})
	}
}

func TestPsCallsSettings(t *testing.T) {
	steps := psStepsOf(t,
		psStep("Invoke-ScriptAnalyzer -Path . -EnableExit", psShellKey),
		psStep(`Invoke-ScriptAnalyzer -Path . -Settings .\ps\other.psd1 -EnableExit`, psShellKey, "working-directory: sub"),
		psStep("pwsh -c 'Invoke-ScriptAnalyzer -Path . -Settings ./PSScriptAnalyzerSettings.psd1 -EnableExit'"),
	)
	calls, settings := psCalls(steps, psFloor)
	if len(calls) != 3 {
		t.Fatalf("want 3 calls, got %+v", calls)
	}
	want := map[int]string{1: "sub/ps/other.psd1", 2: "PSScriptAnalyzerSettings.psd1"}
	if len(settings) != len(want) {
		t.Fatalf("settings %v, want %v", settings, want)
	}
	for i, p := range want {
		if settings[i] != p {
			t.Fatalf("settings %v, want %v", settings, want)
		}
	}
	for _, c := range calls {
		if c.Verdict != Valid {
			t.Fatalf("a -Settings path alone does not narrow the call: %+v", c)
		}
	}
	// A -Settings value the check cannot read is no path and no green.
	calls, settings = psCalls(psStepsOf(t, psStep("Invoke-ScriptAnalyzer -Path . -Settings $cfg -EnableExit", psShellKey)), psFloor)
	if len(settings) != 0 || len(calls) != 1 || calls[0].Verdict != Unrecognised {
		t.Fatalf("got %+v %v", calls, settings)
	}
}

// psValidCall returns the one valid call in steps.
func psValidCall(t *testing.T, steps []Step) Call {
	t.Helper()
	calls, _ := psCalls(steps, psFloor)
	for _, c := range calls {
		if c.Verdict == Valid {
			return c
		}
	}
	t.Fatalf("no valid call in %+v", calls)
	return Call{}
}

func TestPsCIVersion(t *testing.T) {
	install := func(v string) string {
		return psStep("Install-Module PSScriptAnalyzer -RequiredVersion "+v+" -Force", psShellKey)
	}
	envKey := "env:\n          LIGHTHOUSE_PSSA_VERSION: '1.23.0'"
	cases := []struct {
		name  string
		steps []string
		want  string
		found bool
		at    int // index of the step that sets the version
	}{
		{"install in an earlier step", []string{install("1.23.0"), psStep(psCall, psShellKey)}, "1.23.0", true, 0},
		{"env on the step", []string{psStep("Install-Module PSScriptAnalyzer -RequiredVersion $env:LIGHTHOUSE_PSSA_VERSION -Force", psShellKey, envKey), psStep(psCall, psShellKey)}, "1.23.0", true, 0},
		{"pin file", []string{install("(Get-Content .psscriptanalyzer-version)"), psStep(psCall, psShellKey)}, fromPinFile, true, 0},
		{"import in the same step", []string{psStep("Import-Module PSScriptAnalyzer -RequiredVersion 1.22.0\n"+psCall, psShellKey)}, "1.22.0", true, 0},
		{"install through pwsh -Command", []string{psStep(`pwsh -c "Install-Module PSScriptAnalyzer -RequiredVersion 1.23.0 -Force"`), psStep(psCall, psShellKey)}, "1.23.0", true, 0},
		{"nearest install wins", []string{install("1.23.0"), psStep("Install-Module -Name PSScriptAnalyzer -Scope CurrentUser -RequiredVersion 1.22.0", psShellKey), psStep(psCall, psShellKey)}, "1.22.0", true, 1},
		{"nearest install unpinned", []string{install("1.23.0"), psStep("Install-Module PSScriptAnalyzer -Force", psShellKey), psStep(psCall, psShellKey)}, "", false, 1},
		{"install after the call", []string{psStep(psCall, psShellKey), install("1.23.0")}, "", false, 0},
		{"install in a comment", []string{psStep("# Install-Module PSScriptAnalyzer -RequiredVersion 1.23.0", psShellKey), psStep(psCall, psShellKey)}, "", false, 1},
		{"nothing", []string{psStep(psCall, psShellKey)}, "", false, 0},
		{"repo script version", []string{psStep("pwsh -File " + psRepo + " -Path x.ps1 -Rules " + psAllRules() + " -Version 1.23.0")}, "1.23.0", true, 0},
		{"repo script reads the pin file", []string{psStep("pwsh -File " + psRepo + ` -Path x.ps1 -Rules ` + psAllRules() + ` -Version "$(cat .psscriptanalyzer-version)"`)}, fromPinFile, true, 0},
		{"repo script without version", []string{psStep("pwsh -File " + psRepo + " -Path x.ps1 -Rules " + psAllRules())}, "", false, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			steps := psStepsOf(t, c.steps...)
			v, at, found := psCIVersion(steps, psValidCall(t, steps), "1.23.0")
			if v != c.want || found != c.found {
				t.Fatalf("version %q found %v, want %q %v", v, found, c.want, c.found)
			}
			if found && at.Index != c.at {
				t.Fatalf("version set at step %d, want %d", at.Index, c.at)
			}
		})
	}
}

const (
	psHook     = hookDir + "powershell-lint-check.sh"
	psSettings = "PSScriptAnalyzerSettings.psd1"
	psPinName  = ".psscriptanalyzer-version"
)

func psInstall(version string) string {
	return "Install-Module PSScriptAnalyzer -RequiredVersion " + version + " -Force"
}

// psRepoFiles is a wired PowerShell repo; over replaces a file, or removes it with pyDelete.
func psRepoFiles(t *testing.T, over map[string]string) string {
	t.Helper()
	files := map[string]string{
		psHook:        "#!/bin/sh\nBLOCKING_RULES=\"" + psAllRules() + "\"\n",
		psPinName:     "1.23.0\n",
		wf + "ci.yml": psWorkflow(psStep(psInstall("1.23.0")+"\n"+psCall, psShellKey)),
		"x.ps1":       "Write-Host x\n",
	}
	for k, v := range over {
		if v == pyDelete {
			delete(files, k)
			continue
		}
		files[k] = v
	}
	return writeRepo(t, files)
}

func checkPs(t *testing.T, root string, env map[string]string) ([]string, []string, error) {
	t.Helper()
	for k, v := range env {
		t.Setenv(k, v)
	}
	findings, wired, err := PowershellChecker{}.Check(".", Env{Root: root})
	var lines []string
	for _, f := range findings {
		lines = append(lines, FormatFinding(f))
	}
	return lines, wired, err
}

// wantPs asserts the exact findings, and that the linter is wired only without findings.
func wantPs(t *testing.T, over map[string]string, want ...string) {
	t.Helper()
	got, wired, err := checkPs(t, psRepoFiles(t, over), nil)
	if err != nil {
		t.Fatalf("unexpected error %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("findings:\n got %q\nwant %q", got, want)
	}
	if len(want) == 0 && !reflect.DeepEqual(wired, []string{"psscriptanalyzer"}) {
		t.Fatalf("want psscriptanalyzer wired, got %v", wired)
	}
	if len(want) > 0 && len(wired) > 0 {
		t.Fatalf("wired with findings: %v", wired)
	}
}

func wantPsUnchecked(t *testing.T, over map[string]string, inMsg string) {
	t.Helper()
	_, _, err := checkPs(t, psRepoFiles(t, over), nil)
	var u UncheckedError
	if !errors.As(err, &u) {
		t.Fatalf("want UncheckedError, got %v", err)
	}
	if !strings.Contains(err.Error(), inMsg) {
		t.Fatalf("error %q lacks %q", err, inMsg)
	}
}

func TestPowershellWired(t *testing.T) { wantPs(t, nil) }

func TestPowershellNoPin(t *testing.T) {
	wantPs(t, map[string]string{psPinName: pyDelete}, ".psscriptanalyzer-version: psscriptanalyzer — pin missing")
}

func TestPowershellNoCIStep(t *testing.T) {
	wantPs(t, map[string]string{wf + "ci.yml": pyDelete}, ".github/workflows: psscriptanalyzer — no CI step runs psscriptanalyzer")
}

func TestPowershellBareInvokeFails(t *testing.T) {
	got, _, err := checkPs(t, psRepoFiles(t, map[string]string{
		wf + "ci.yml": psWorkflow(psStep(psInstall("1.23.0")+"\nInvoke-ScriptAnalyzer -Path .", psShellKey)),
	}), nil)
	if err != nil || len(got) != 1 || !strings.Contains(got[0], "-EnableExit") {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestPowershellCIVersionMismatch(t *testing.T) {
	got, _, err := checkPs(t, psRepoFiles(t, map[string]string{
		wf + "ci.yml": psWorkflow(psStep(psInstall("1.22.0")+"\n"+psCall, psShellKey)),
	}), nil)
	if err != nil || len(got) != 1 || !strings.Contains(got[0], "CI version 1.22.0, pin 1.23.0") {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestPowershellSettingsExcludesFloorRule(t *testing.T) {
	excl := "@{\n  ExcludeRules = 'PSAvoidUsingEmptyCatchBlock'\n}\n"
	wantPs(t, map[string]string{psSettings: excl},
		"PSScriptAnalyzerSettings.psd1:2: psscriptanalyzer — floor rule PSAvoidUsingEmptyCatchBlock excluded")
	wantPs(t, map[string]string{
		"other.psd1":  excl,
		wf + "ci.yml": psWorkflow(psStep(psInstall("1.23.0")+"\n"+psCall+" -Settings other.psd1", psShellKey)),
	}, "other.psd1:2: psscriptanalyzer — floor rule PSAvoidUsingEmptyCatchBlock excluded")
}

func TestPowershellSettingsUnreadableIsUnchecked(t *testing.T) {
	wantPsUnchecked(t, map[string]string{psSettings: "@{ ExcludeRules = $x }\n"}, psSettings)
	// A named settings file that does not exist, and a preset name (not a path), fail closed.
	for _, name := range []string{"missing.psd1", "PSGallery"} {
		wantPsUnchecked(t, map[string]string{
			wf + "ci.yml": psWorkflow(psStep(psInstall("1.23.0")+"\n"+psCall+" -Settings "+name, psShellKey)),
		}, name)
	}
}

func TestPowershellMissingHookIsUnchecked(t *testing.T) {
	wantPsUnchecked(t, map[string]string{psHook: pyDelete}, "powershell-lint-check.sh")
}

// The env var LIGHTHOUSE_PSSA_VERSION is not read: the pin file alone decides.
func TestPowershellEnvPinIgnoredByCheck(t *testing.T) {
	root := psRepoFiles(t, map[string]string{psPinName: pyDelete})
	got, _, err := checkPs(t, root, map[string]string{"LIGHTHOUSE_PSSA_VERSION": "1.23.0"})
	if err != nil || len(got) != 1 || !strings.Contains(got[0], "pin missing") {
		t.Fatalf("got %q, %v", got, err)
	}
}

// The pin is the first line of the pin file, without blanks, as the hook reads it.
func TestPowershellPinFirstLine(t *testing.T) {
	for _, pin := range []string{"1.23.0\nsecond line\n", "1.23.0\r\n", " 1.23.0 \n"} {
		wantPs(t, map[string]string{psPinName: pin})
	}
	for _, pin := range []string{"", "\n1.23.0\n"} {
		wantPs(t, map[string]string{psPinName: pin}, ".psscriptanalyzer-version: psscriptanalyzer — pin missing")
	}
}

// A CI step whose only call is Narrowed is a finding, never green.
func TestPowershellNarrowedCallFails(t *testing.T) {
	wantPs(t, map[string]string{
		wf + "ci.yml": psWorkflow(psStep(psInstall("1.23.0")+"\n"+psCall+" -ExcludeRule PSAvoidUsingInvokeExpression", psShellKey)),
	}, ".github/workflows/ci.yml:6: psscriptanalyzer — CI flag -ExcludeRule turns off floor rule PSAvoidUsingInvokeExpression")
}

// A -Settings path outside the repo is not read, even when the file exists: it fails closed.
func TestPowershellSettingsOutsideRepoIsUnchecked(t *testing.T) {
	abs := filepath.Join(t.TempDir(), "abs.psd1")
	if err := os.WriteFile(abs, []byte("@{ }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"../out.psd1", "sub/../../out.psd1", filepath.ToSlash(abs)} {
		root := psRepoFiles(t, map[string]string{
			wf + "ci.yml": psWorkflow(psStep(psInstall("1.23.0")+"\n"+psCall+" -Settings "+p, psShellKey)),
		})
		if err := os.WriteFile(filepath.Join(root, "..", "out.psd1"), []byte("@{ }\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		_, _, err := checkPs(t, root, nil)
		var u UncheckedError
		if !errors.As(err, &u) || !strings.Contains(err.Error(), "lies outside the repo") {
			t.Fatalf("%s: want UncheckedError outside the repo, got %v", p, err)
		}
	}
}
