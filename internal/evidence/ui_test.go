package evidence

import (
	"strings"
	"testing"
)

func uiStub(command, dir string) uiFunc {
	return func() (*uiConfig, error) {
		argv, _ := SplitCommand(command)
		return &uiConfig{Command: argv, TestDir: dir}, nil
	}
}

func testDirStub(dir string) testDirFunc {
	return func() (string, error) { return dir, nil }
}

func checkUI(t *testing.T, cell string, ui uiFunc) string {
	t.Helper()
	argv, reason := SplitCommand(cell)
	if reason != "" {
		t.Fatalf("split %q: %s", cell, reason)
	}
	got, err := check(argv, testDirStub("tests/"), ui)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestUIFormAllowed(t *testing.T) {
	ui := uiStub("npx playwright test", "e2e/")
	for _, cell := range []string{
		"npx playwright test e2e/runs.e2e.ts",
		"npx playwright test e2e/a.ts:12 e2e/b.ts",
	} {
		if got := checkUI(t, cell, ui); got != "" {
			t.Errorf("%q denied: %s", cell, got)
		}
	}
}

func TestUIFormDenied(t *testing.T) {
	ui := uiStub("npx playwright test", "e2e/")
	for _, cell := range []string{
		"npx playwright test",
		"npx playwright test e2e/../src/x.ts",
		"npx playwright test /etc/passwd",
		"npx playwright test src/x.ts",
		"npx playwright test e2e/a.ts --reporter=json",
	} {
		if got := checkUI(t, cell, ui); got == "" {
			t.Errorf("%q allowed", cell)
		}
	}
}

func TestUIFormFallsThroughToBuiltIn(t *testing.T) {
	ui := uiStub("uv run pytest", "tests/e2e/")
	if got := checkUI(t, "uv run pytest tests/unit/test_a.py", ui); got != "" {
		t.Errorf("built-in form denied: %s", got)
	}
	if got := checkUI(t, "uv run pytest src/x.py", ui); got == "" {
		t.Error("path outside both directories allowed")
	}
}

func TestBuiltInRowNeverLoadsUI(t *testing.T) {
	ui := func() (*uiConfig, error) {
		t.Fatal("ui config read for a built-in row")
		return nil, nil
	}
	for _, cell := range []string{"grep -F x f", "git log --oneline"} {
		if got := checkUI(t, cell, ui); got != "" {
			t.Errorf("%q denied: %s", cell, got)
		}
	}
}

func TestNoUIConfigChangesNothing(t *testing.T) {
	want := "`npx` is not in the allowlist"
	none := func() (*uiConfig, error) { return nil, nil }
	for name, ui := range map[string]uiFunc{"nil": nil, "not set": none} {
		if got := checkUI(t, "npx playwright test e2e/a.ts", ui); got != want {
			t.Errorf("%s: reason = %q, want %q", name, got, want)
		}
	}
}

func TestLoadUINeedsTestDir(t *testing.T) {
	withConfig(t, "[evidence]\nui_command = \"npx playwright test\"\n")
	_, err := loadUI()
	if err == nil || !strings.Contains(err.Error(), "evidence.ui_command needs evidence.ui_test_dir") {
		t.Fatalf("loadUI error = %v", err)
	}
}

func TestLoadUIReadsAllKeys(t *testing.T) {
	withConfig(t, "[evidence]\nui_command = \"npx playwright test\"\nui_test_dir = \"e2e/\"\n"+
		"ui_setup = [\"npm ci\", \"npx playwright install chromium\"]\n")
	u, err := loadUI()
	if err != nil || u == nil {
		t.Fatalf("loadUI = %v, %v", u, err)
	}
	if strings.Join(u.Command, " ") != "npx playwright test" || u.TestDir != "e2e/" ||
		len(u.Setup) != 2 || strings.Join(u.Setup[1], " ") != "npx playwright install chromium" {
		t.Errorf("loadUI = %+v", u)
	}
}

func TestLoadUIWithoutCommandIsNil(t *testing.T) {
	withConfig(t, "")
	if u, err := loadUI(); u != nil || err != nil {
		t.Fatalf("loadUI = %v, %v", u, err)
	}
}

// A backslash is a separator on some systems: `e2e/foo\..\..\outside.ts` must not pass the prefix.
func TestUnderDirRefusesBackslash(t *testing.T) {
	for _, arg := range []string{`e2e/foo\..\..\outside.ts`, `e2e\a.ts`, `e2e/a\.ts:3`} {
		if underDir(arg, "e2e/") {
			t.Errorf("underDir(%q) accepted a backslash", arg)
		}
	}
	for _, arg := range []string{"e2e/a.ts", "e2e/sub/b.ts:12"} {
		if !underDir(arg, "e2e/") {
			t.Errorf("underDir(%q) refused a normal path", arg)
		}
	}
}
