package redcause

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

const mainJob = 2

const (
	testModule  = "example.com/lh"
	testBranch  = "main"
	checkTest   = "test"
	checkLint   = "lint"
	bucketFail  = "fail"
	bucketPass  = "pass"
	netLog      = "dial tcp: lookup proxy.golang.org: no such host"
	plainLog    = "FAIL\texample.com/lh/internal/beta\t0.010s"
	netFailLog  = "FAIL\texample.com/lh/internal/beta\t0.010s\n" + netLog
	betaFile    = "internal/beta/beta.go"
	alphaFile   = "notes/alpha.md"
	alphaCode   = "internal/alpha/alpha.go"
	concEnv     = "omgeving"
	concCode    = "code"
	concUnknown = "onbekend"
)

// fakeSource is a Source with canned answers and optional failures.
type fakeSource struct {
	checks    []forge.Check
	checksErr error
	logs      map[int64]string
	logErr    error
	noLogJobs map[int64]bool
	failJobs  map[int64]error
	files     []string
	filesErr  error
	main      map[string]*forge.Check
	mainErr   error
}

func (f *fakeSource) Checks(context.Context, int) ([]forge.Check, error) {
	return f.checks, f.checksErr
}

func (f *fakeSource) JobLog(_ context.Context, job int64) (string, error) {
	if f.logErr != nil {
		return "", f.logErr
	}
	if f.noLogJobs[job] {
		return "", forge.ErrNoJobLog
	}
	if err := f.failJobs[job]; err != nil {
		return "", err
	}
	return f.logs[job], nil
}

func (f *fakeSource) ChangeFiles(context.Context, int) ([]string, error) {
	return f.files, f.filesErr
}

func (f *fakeSource) RefChecks(_ context.Context, ref, name string) (*forge.Check, error) {
	if ref != testBranch {
		return nil, fmt.Errorf("unexpected ref %q", ref)
	}
	return f.main[name], f.mainErr
}

// scenario is a source with one red check "test" (job 1) and the given facts.
func scenario(mainBucket, log string, files ...string) *fakeSource {
	s := &fakeSource{
		checks: []forge.Check{{Name: checkTest, Bucket: bucketFail, Job: 1}},
		logs:   map[int64]string{1: log, mainJob: log},
		files:  files,
		main:   map[string]*forge.Check{},
	}
	if mainBucket != "" {
		s.main[checkTest] = &forge.Check{Name: checkTest, Bucket: mainBucket, Job: mainJob}
	}
	return s
}

func analyseOne(t *testing.T, s *fakeSource) Result {
	t.Helper()
	res, err := AnalyseModule(context.Background(), s, 7, "", testBranch, testModule)
	if err != nil {
		t.Fatalf("Analyse: %v", err)
	}
	if len(res) != 1 {
		t.Fatalf("want 1 result, got %d", len(res))
	}
	return res[0]
}

func boolIs(p *bool, want bool) bool { return p != nil && *p == want }

func reasonsContain(r Result, sub string) bool {
	return strings.Contains(strings.Join(r.Reasons, "|"), sub)
}

func TestEnvironmentWhenMainRedDiffUntouchedPattern(t *testing.T) {
	r := analyseOne(t, scenario(bucketFail, netFailLog, alphaFile))
	if r.Conclusion != concEnv {
		t.Fatalf("conclusion = %q (%v)", r.Conclusion, r.Reasons)
	}
	if !boolIs(r.RedOnMain, true) || !boolIs(r.DiffTouches, false) || r.EnvPattern == nil || *r.EnvPattern != "network" {
		t.Fatalf("answers wrong: %+v", r)
	}
}

func TestCodeWhenDiffTouchesAndMainGreen(t *testing.T) {
	r := analyseOne(t, scenario(bucketPass, plainLog, betaFile))
	if r.Conclusion != concCode || !boolIs(r.DiffTouches, true) || !boolIs(r.RedOnMain, false) {
		t.Fatalf("unexpected: %+v", r)
	}
}

func TestUnknownWhenDiffTouchesAndMainRed(t *testing.T) {
	r := analyseOne(t, scenario(bucketFail, netFailLog, betaFile))
	if r.Conclusion != concUnknown {
		t.Fatalf("conclusion = %q", r.Conclusion)
	}
}

func TestUnknownWithoutPattern(t *testing.T) {
	r := analyseOne(t, scenario(bucketFail, plainLog, alphaFile))
	if r.Conclusion != concUnknown || r.EnvPattern != nil {
		t.Fatalf("unexpected: %+v", r)
	}
}

func TestJobZeroHasNoPatternAndReason(t *testing.T) {
	s := scenario(bucketFail, netFailLog, alphaFile)
	s.checks[0].Job = 0
	r := analyseOne(t, s)
	if r.EnvPattern != nil || r.Conclusion != concUnknown || len(r.Reasons) == 0 {
		t.Fatalf("unexpected: %+v", r)
	}
}

func TestNoJobLogHasNoPatternAndReason(t *testing.T) {
	s := scenario(bucketFail, netFailLog, alphaFile)
	s.logErr = forge.ErrNoJobLog
	r := analyseOne(t, s)
	if r.EnvPattern != nil || r.Conclusion != concUnknown || len(r.Reasons) == 0 {
		t.Fatalf("unexpected: %+v", r)
	}
}

func TestNoCheckOnMainIsNilWithReason(t *testing.T) {
	r := analyseOne(t, scenario("", netFailLog, alphaFile))
	if r.RedOnMain != nil || r.Conclusion != concUnknown || len(r.Reasons) == 0 {
		t.Fatalf("unexpected: %+v", r)
	}
}

func TestUnknownOnlyNameIsError(t *testing.T) {
	_, err := AnalyseModule(context.Background(), scenario(bucketFail, plainLog), 7, "nope", testBranch, testModule)
	if err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("want error naming the check, got %v", err)
	}
}

func TestOnlyFiltersToThatCheck(t *testing.T) {
	s := scenario(bucketFail, plainLog, betaFile)
	s.checks = append(s.checks, forge.Check{Name: checkLint, Bucket: bucketFail, Job: 2})
	res, err := AnalyseModule(context.Background(), s, 7, checkLint, testBranch, testModule)
	if err != nil || len(res) != 1 || res[0].Check != checkLint {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

func TestNoRedChecksGivesEmptyNonNilSlice(t *testing.T) {
	s := scenario(bucketFail, plainLog)
	s.checks = []forge.Check{{Name: checkTest, Bucket: bucketPass, Job: 1}}
	res, err := AnalyseModule(context.Background(), s, 7, "", testBranch, testModule)
	if err != nil || res == nil || len(res) != 0 {
		t.Fatalf("res=%#v err=%v", res, err)
	}
}

func TestChecksErrorIsReturned(t *testing.T) {
	s := &fakeSource{checksErr: errors.New("boom checks")}
	if _, err := AnalyseModule(context.Background(), s, 7, "", testBranch, testModule); err == nil {
		t.Fatal("want error")
	}
}

// failureNamed asserts a source failure is never swallowed: either an error
// naming it, or a null answer whose reasons name it.
func failureNamed(t *testing.T, s *fakeSource, name string, nullAnswer func(Result) bool) {
	t.Helper()
	res, err := AnalyseModule(context.Background(), s, 7, "", testBranch, testModule)
	if err != nil {
		if !strings.Contains(err.Error(), name) {
			t.Fatalf("error does not name the failure: %v", err)
		}
		return
	}
	if len(res) != 1 || !nullAnswer(res[0]) || !reasonsContain(res[0], name) || res[0].Conclusion != concUnknown {
		t.Fatalf("failure %q swallowed: %+v", name, res)
	}
}

func TestJobLogFailureIsNotSilent(t *testing.T) {
	s := scenario(bucketFail, netFailLog, alphaFile)
	s.logErr = errors.New("boom joblog")
	failureNamed(t, s, "boom joblog", func(r Result) bool { return r.EnvPattern == nil })
}

func TestChangeFilesFailureIsNotSilent(t *testing.T) {
	s := scenario(bucketFail, netFailLog)
	s.filesErr = errors.New("boom changefiles")
	failureNamed(t, s, "boom changefiles", func(r Result) bool { return r.DiffTouches == nil })
}

func TestRefChecksFailureIsNotSilent(t *testing.T) {
	s := scenario(bucketFail, netFailLog, alphaFile)
	s.mainErr = errors.New("boom refchecks")
	failureNamed(t, s, "boom refchecks", func(r Result) bool { return r.RedOnMain == nil })
}

// multiPackageLog is a realistic `go test ./...` run: one passing package that
// also prints a test file, one failing package, and a package that fails to build.
const multiPackageLog = `2026-05-01T10:00:01.1234567Z ok  	example.com/lh/internal/alpha	0.012s
2026-05-01T10:00:02.0000000Z --- FAIL: TestBeta (0.00s)
2026-05-01T10:00:02.0000000Z     foo_test.go:12: got x, want y
2026-05-01T10:00:02.0000000Z FAIL
2026-05-01T10:00:02.0000000Z FAIL	example.com/lh/internal/beta	0.010s
2026-05-01T10:00:03.0000000Z ok  	example.com/lh/internal/gamma	0.300s
2026-05-01T10:00:04.0000000Z # example.com/lh/cmd/tool [example.com/lh/cmd/tool.test]
2026-05-01T10:00:04.0000000Z cmd/tool/main_test.go:3:2: undefined: x
2026-05-01T10:00:04.0000000Z FAIL	example.com/lh/cmd/tool [build failed]
2026-05-01T10:00:05.0000000Z FAIL
`

func TestFailedDirsComeOnlyFromFailLines(t *testing.T) {
	got, unmapped := failedDirs(multiPackageLog, testModule)
	want := []string{"cmd/tool", "internal/beta"}
	if !reflect.DeepEqual(got, want) || len(unmapped) != 0 {
		t.Fatalf("failedDirs = %v, want %v", got, want)
	}
}

func TestMultiPackageLogDiffTouchesOnlyFailedPackage(t *testing.T) {
	// the diff touches alpha (ok) only: the failed packages are beta and tool.
	r := analyseOne(t, scenario(bucketFail, multiPackageLog, alphaFile, "internal/gamma/g_test.go"))
	if !boolIs(r.DiffTouches, false) {
		t.Fatalf("ok packages must not count: %+v", r)
	}
	// a rename's old path in the failed package still touches it.
	r = analyseOne(t, scenario(bucketFail, multiPackageLog, alphaFile, "internal/beta/sub/x.go"))
	if !boolIs(r.DiffTouches, true) {
		t.Fatalf("diff under failed package must touch: %+v", r)
	}
}

func TestDirPrefixIsNotSubstringMatch(t *testing.T) {
	r := analyseOne(t, scenario(bucketFail, plainLog, "internal/beta2/x_test.go"))
	if !boolIs(r.DiffTouches, false) {
		t.Fatalf("beta2 is not under beta: %+v", r)
	}
}

func TestNoDerivablePackageIsNilWithReason(t *testing.T) {
	r := analyseOne(t, scenario(bucketFail, netLog, betaFile))
	if r.DiffTouches != nil || r.Conclusion != concUnknown || len(r.Reasons) == 0 {
		t.Fatalf("unexpected: %+v", r)
	}
}

func TestConcludeTable(t *testing.T) {
	yes, no := true, false
	pat := "network"
	cases := []struct {
		name       string
		main, diff *bool
		env        *string
		want       string
	}{
		{"env", &yes, &no, &pat, concEnv},
		{"env without pattern", &yes, &no, nil, concUnknown},
		{"main unknown", nil, &no, &pat, concUnknown},
		{"diff unknown", &yes, nil, &pat, concUnknown},
		{"main red diff touches", &yes, &yes, &pat, concUnknown},
		{"code", &no, &yes, nil, concCode},
		{"code with pattern", &no, &yes, &pat, concCode},
		{"main green diff untouched", &no, &no, &pat, concUnknown},
		{"diff touches main unknown", nil, &yes, &pat, concUnknown},
	}
	for _, c := range cases {
		if got := conclude(c.main, c.diff, c.env); got != c.want {
			t.Errorf("%s: conclude = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestReadModule(t *testing.T) {
	got, err := parseModule("// c\nmodule example.com/lh\n\ngo 1.22\n")
	if err != nil || got != testModule {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := parseModule("go 1.22\n"); err == nil {
		t.Fatal("want error without module line")
	}
}

func TestFailureOutsideModuleLeavesDiffUnknown(t *testing.T) {
	log := plainLog + "\nFAIL\texample.com/other/gen\t0.1s\n" + netLog
	r := analyseOne(t, scenario(bucketFail, log, "tools/gen/x_test.go"))
	if r.DiffTouches != nil || r.Conclusion != concUnknown || !reasonsContain(r, "example.com/other/gen") {
		t.Fatalf("unexpected: %+v", r)
	}
}

func TestCodeOutsideFailedPackagesLeavesDiffUnknown(t *testing.T) {
	for _, f := range []string{alphaCode, "go.mod", "go.sum", "sub/go.mod"} {
		r := analyseOne(t, scenario(bucketFail, netFailLog, f))
		if r.DiffTouches != nil || r.Conclusion != concUnknown || !reasonsContain(r, "outside the failed packages") {
			t.Fatalf("%s: unexpected: %+v", f, r)
		}
	}
}

func TestHarmlessDiffOutsideFailedPackagesIsUntouched(t *testing.T) {
	r := analyseOne(t, scenario(bucketFail, netFailLog, "notes/x.md", "internal/alpha/alpha_test.go", "web/a.ts"))
	if !boolIs(r.DiffTouches, false) || r.Conclusion != concEnv {
		t.Fatalf("unexpected: %+v", r)
	}
}

func TestJobZeroAndChangeFilesErrorReportBoth(t *testing.T) {
	s := scenario(bucketFail, netFailLog)
	s.checks[0].Job = 0
	s.filesErr = errors.New("boom changefiles")
	r := analyseOne(t, s)
	if !reasonsContain(r, "no job") || !reasonsContain(r, "boom changefiles") {
		t.Fatalf("reasons = %v", r.Reasons)
	}
}

func TestOnlyGreenCheckGivesEmptyResult(t *testing.T) {
	s := scenario(bucketFail, plainLog)
	s.checks = append(s.checks, forge.Check{Name: checkLint, Bucket: bucketPass})
	res, err := AnalyseModule(context.Background(), s, 7, checkLint, testBranch, testModule)
	if err != nil || res == nil || len(res) != 0 {
		t.Fatalf("res=%#v err=%v", res, err)
	}
}

func TestAnalyseInReadsModuleFromRoot(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module "+testModule+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// nested module path under the root module: dir must stay root-relative.
	log := "FAIL\t" + testModule + "/tools/gen\t0.1s"
	res, err := AnalyseIn(context.Background(), scenario(bucketFail, log, "tools/gen/x_test.go"), 7, "", testBranch, root)
	if err != nil || len(res) != 1 || !boolIs(res[0].DiffTouches, true) {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

func TestAnalyseInGoModProblemsAreReasons(t *testing.T) {
	root := t.TempDir()
	r := firstResult(t, root)
	if r.DiffTouches != nil || !reasonsContain(r, "go.mod unreadable") {
		t.Fatalf("unreadable: %+v", r)
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("go 1.22\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r = firstResult(t, root)
	if r.DiffTouches != nil || !reasonsContain(r, "no module line") {
		t.Fatalf("no module line: %+v", r)
	}
}

func firstResult(t *testing.T, root string) Result {
	t.Helper()
	res, err := AnalyseIn(context.Background(), scenario(bucketFail, netFailLog, alphaFile), 7, "", testBranch, root)
	if err != nil || len(res) != 1 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	return res[0]
}

// Analyse itself must use the repository root, also from a nested directory.
func TestAnalyseUsesRepositoryRootFromNestedDir(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "tools")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module "+testModule+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "go.mod"), []byte("module "+testModule+"/tools\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Skipf("git init: %v %s", err, out)
	}
	t.Chdir(nested)
	log := "FAIL\t" + testModule + "/tools/gen\t0.1s"
	res, err := Analyse(context.Background(), scenario(bucketFail, log, "tools/gen/x_test.go"), 7, "", testBranch)
	if err != nil || len(res) != 1 || !boolIs(res[0].DiffTouches, true) {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

// withMainLog gives the check on main a different log than the PR's.
func withMainLog(s *fakeSource, log string) *fakeSource {
	s.logs[mainJob] = log
	return s
}

const (
	tmpLog      = "want /private/var/folders/ab/T/x, got /var/folders/ab/T/x"
	failX       = "FAIL\texample.com/lh/internal/x\t0.1s\n"
	failPack    = "FAIL\texample.com/lh/internal/packcontract\t0.1s\n"
	mainOnlyLog = failX + tmpLog
	prBothLog   = failX + failPack + tmpLog
)

// The breakage of the PR hides behind a persistent red on main: a package that
// main does not fail must keep the answer open.
func TestPRFailingMorePackagesThanMainIsNotOnMain(t *testing.T) {
	s := withMainLog(scenario(bucketFail, prBothLog, "pack/core/skills/x/SKILL.md"), mainOnlyLog)
	r := analyseOne(t, s)
	if r.RedOnMain != nil || r.Conclusion != concUnknown || !reasonsContain(r, "internal/packcontract") {
		t.Fatalf("unexpected: %+v", r)
	}
}

func TestSameFailureOnMainStillGivesEnvironment(t *testing.T) {
	s := withMainLog(scenario(bucketFail, mainOnlyLog, "notes/x.md"), mainOnlyLog)
	r := analyseOne(t, s)
	if r.Conclusion != concEnv || !boolIs(r.RedOnMain, true) {
		t.Fatalf("unexpected: %+v", r)
	}
}

func TestPRFailingFewerPackagesThanMainIsOnMain(t *testing.T) {
	s := withMainLog(scenario(bucketFail, mainOnlyLog, "notes/x.md"), prBothLog)
	if r := analyseOne(t, s); !boolIs(r.RedOnMain, true) {
		t.Fatalf("subset must count as red on main: %+v", r)
	}
}

func TestMainLogWithoutThePatternIsNotOnMain(t *testing.T) {
	s := withMainLog(scenario(bucketFail, mainOnlyLog, "notes/x.md"), failX+"assertion failed")
	r := analyseOne(t, s)
	if r.RedOnMain != nil || r.Conclusion != concUnknown || !reasonsContain(r, "no such environment pattern") {
		t.Fatalf("unexpected: %+v", r)
	}
}

func TestMainLogMatchingOtherPatternIsNotOnMain(t *testing.T) {
	s := withMainLog(scenario(bucketFail, mainOnlyLog, "notes/x.md"), failX+netLog)
	if r := analyseOne(t, s); r.RedOnMain != nil || r.Conclusion != concUnknown {
		t.Fatalf("pattern of the PR must match on main: %+v", r)
	}
}

func TestMainWithoutJobOrLogIsNull(t *testing.T) {
	s := scenario(bucketFail, mainOnlyLog, "notes/x.md")
	s.main[checkTest].Job = 0
	r := analyseOne(t, s)
	if r.RedOnMain != nil || r.Conclusion != concUnknown || !reasonsContain(r, "no job") {
		t.Fatalf("job 0: %+v", r)
	}
	s = scenario(bucketFail, mainOnlyLog, "notes/x.md")
	delete(s.logs, mainJob)
	s.logErr = nil
	s.noLogJobs = map[int64]bool{mainJob: true}
	r = analyseOne(t, s)
	if r.RedOnMain != nil || r.Conclusion != concUnknown || !reasonsContain(r, "no log for job") {
		t.Fatalf("no log: %+v", r)
	}
}

func TestMainLogWithoutFailedPackageIsNull(t *testing.T) {
	s := withMainLog(scenario(bucketFail, mainOnlyLog, "notes/x.md"), tmpLog)
	if r := analyseOne(t, s); r.RedOnMain != nil || r.Conclusion != concUnknown {
		t.Fatalf("main without FAIL lines cannot cover the PR: %+v", r)
	}
}

func TestMainJobLogFailureIsError(t *testing.T) {
	s := scenario(bucketFail, mainOnlyLog, "notes/x.md")
	s.failJobs = map[int64]error{mainJob: errors.New("boom mainlog")}
	_, err := AnalyseModule(context.Background(), s, 7, "", testBranch, testModule)
	if err == nil || !strings.Contains(err.Error(), "boom mainlog") {
		t.Fatalf("want error, got %v", err)
	}
}

func TestMissingFromAndPatternMatches(t *testing.T) {
	if got := missingFrom([]string{"a", "b"}, []string{"b"}); !reflect.DeepEqual(got, []string{"a"}) {
		t.Fatalf("missingFrom = %v", got)
	}
	if patternMatches("network", tmpLog) || !patternMatches("tmp-path", tmpLog) || patternMatches("nope", tmpLog) {
		t.Fatal("patternMatches wrong")
	}
}

func TestParseModuleToleratesCommentAndQuotes(t *testing.T) {
	for _, text := range []string{"module example.com/lh // the root\n", "module \"example.com/lh\"\n", "module `example.com/lh`\n", "\tmodule example.com/lh\r\n"} {
		if got, err := parseModule(text); err != nil || got != testModule {
			t.Errorf("parseModule(%q) = %q, %v", text, got, err)
		}
	}
	if _, err := parseModule("module // nothing\n"); err == nil {
		t.Error("a comment is not a module path")
	}
}
