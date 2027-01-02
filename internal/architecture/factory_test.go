package architecture

import (
	"bytes"
	"os/exec"
	"reflect"
	"sort"
	"strings"
	"testing"
)

const (
	fxMain        = "package main\n\nimport _ \"example.com/fx/a\"\n\nfunc main() {}\n"
	fxClosureFile = "a/a.go"
	fxHelperFile  = "internal/xtest/x.go"
	fxFactoryDoc  = "docs/architecture/factory.md"
	fxIssueURL    = "https://github.com/o/r/issues/7"
	fxHeadFactory = "## Factory"
	fxHeadRepo    = "## This repo only"
	fxHeadWay     = "## On the way in"
	fxHelperLine  = "internal/**/…test (1)"
	fxPackWork    = "pack/core/workflows/w.yml"
	fxCIWork      = ".github/workflows/ci.yml"
	fxDogWork     = ".github/workflows/lighthouse-w.yml"
)

func factoryFiles() map[string]string {
	return map[string]string{
		"go.mod":                      fixtureGoMod,
		"cmd/lighthouse/main.go":      fxMain,
		fxClosureFile:                 "// Package a does A.\npackage a\n",
		"b/b.go":                      "package b\n",
		fxHelperFile:                  "package xtest\n",
		"docs/areas/x.md":             "x\n",
		"docs/architecture/x.md":      "---\narea: x\nsummary: X.\npackages: [a]\n---\n# X\n",
		"docs/architecture/README.md": "# System\n",
	}
}

// factoryFixture loads a fixture with the files of factoryFiles plus extra, and the hand list front.
func factoryFixture(t *testing.T, extra map[string]string, front string) (*Repo, []*Doc, *Doc) {
	t.Helper()
	files := factoryFiles()
	for p, c := range extra {
		files[p] = c
	}
	r, _, areas := genDocs(t, files)
	f, err := ParseDoc(fxFactoryDoc, []byte("---\n"+front+"---\n# Factory\n"))
	if err != nil {
		t.Fatal(err)
	}
	return r, areas, f
}

func mustBlock(t *testing.T, r *Repo, areas []*Doc, f *Doc) string {
	t.Helper()
	got, err := FactoryBlock(r, areas, f)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// sectionOf is the text of one section of a block, heading to the next heading.
func sectionOf(block, head string) string {
	_, rest, _ := strings.Cut(block, head+"\n")
	body, _, _ := strings.Cut(rest, "\n## ")
	return body
}

func TestBinaryClosureFollowsImports(t *testing.T) {
	r, _, _ := factoryFixture(t, nil, "")
	got, err := r.BinaryClosure()
	if err != nil {
		t.Fatal(err)
	}
	if !got["a"] || got["b"] || !got[binaryDir] {
		t.Fatalf("closure = %v, want a and cmd/lighthouse but not b", got)
	}
	var rest []Package
	for _, p := range r.Packages {
		if p.Dir != binaryDir {
			rest = append(rest, p)
		}
	}
	r.Packages = rest
	if _, err := r.BinaryClosure(); err == nil {
		t.Fatal("want an error without cmd/lighthouse")
	}
}

func TestBinaryClosureMatchesGoList(t *testing.T) {
	cfg, err := ReadConfig("../..")
	if err != nil {
		t.Fatal(err)
	}
	r, err := Load("../..", cfg)
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.BinaryClosure()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "list", "-deps", "./cmd/lighthouse")
	cmd.Dir = "../.."
	cmd.Env = append(cmd.Environ(), "GOOS=linux")
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, line := range bytes.Fields(out) {
		if dir, ok := strings.CutPrefix(string(line), "github.com/CorneeldH/lighthouse/"); ok {
			want = append(want, dir)
		}
	}
	var have []string
	for dir := range got {
		have = append(have, dir)
	}
	sort.Strings(want)
	sort.Strings(have)
	if !reflect.DeepEqual(have, want) {
		t.Fatalf("closure differs from go list -deps:\nhave %v\nwant %v", have, want)
	}
}

// wantIn fails for each of subs that text lacks (want true) or has (want false).
func wantIn(t *testing.T, label, text string, want bool, subs ...string) {
	t.Helper()
	for _, sub := range subs {
		if strings.Contains(text, sub) != want {
			t.Errorf("%s: contains %q = %v, want %v:\n%s", label, sub, !want, want, text)
		}
	}
}

func TestFactoryBlockSections(t *testing.T) {
	extra := map[string]string{"internal/ztest/z.go": "package ztest\n", fxClosureFile: "package a\n\nimport _ \"example.com/fx/internal/ztest\"\n"}
	r, areas, f := factoryFixture(t, extra, "")
	got := mustBlock(t, r, areas, f)
	heads := []int{strings.Index(got, fxHeadFactory), strings.Index(got, fxHeadRepo), strings.Index(got, fxHeadWay)}
	if !sort.IntsAreSorted(heads) || heads[0] < 0 {
		t.Fatalf("sections out of order in:\n%s", got)
	}
	factory, repo := sectionOf(got, fxHeadFactory), sectionOf(got, fxHeadRepo)
	wantIn(t, "Factory", factory, true, "[x](x.md) | 1 packages: a", "internal/ztest")
	wantIn(t, "Factory", factory, false, "xtest", "| — | 1 packages: b")
	wantIn(t, "This repo only", repo, true, "| — | 1 packages: b", fxHelperLine)
	wantIn(t, "This repo only", repo, false, "ztest")
}

func TestFactoryBlockCountsChangeBlock(t *testing.T) {
	base := map[string]string{"b/y/y.go": "package y\n"}
	r, areas, f := factoryFixture(t, base, "")
	before := mustBlock(t, r, areas, f)
	base["b/x/x.go"] = "package x\n"
	r, areas, f = factoryFixture(t, base, "")
	if after := mustBlock(t, r, areas, f); after == before {
		t.Fatalf("block did not change for a new package under a summarised prefix:\n%s", after)
	}
}

func TestFactoryBlockWorkflows(t *testing.T) {
	r, areas, f := factoryFixture(t, nil, "")
	base := mustBlock(t, r, areas, f)
	extra := map[string]string{fxPackWork: "a: 1\n", fxCIWork: "a: 1\n", fxDogWork: "a: 1\n"}
	r, areas, f = factoryFixture(t, extra, "")
	got := mustBlock(t, r, areas, f)
	factory, repo := sectionOf(got, fxHeadFactory), sectionOf(got, fxHeadRepo)
	wantIn(t, "Factory", factory, true, "[packs](", "1 packs: core; 1 workflows")
	wantIn(t, "This repo only", repo, true, "1 workflows", "1 installed copies of pack workflows")
	wantIn(t, "block", got, false, "lighthouse-w")
	for _, name := range []string{fxPackWork, fxCIWork, fxDogWork} {
		r, areas, f = factoryFixture(t, map[string]string{name: "a: 1\n"}, "")
		if mustBlock(t, r, areas, f) == base {
			t.Errorf("%s did not change the block", name)
		}
	}
}

func TestFactoryBlockHandListMoves(t *testing.T) {
	extra := map[string]string{"b/x/x.go": "package x\n", "bb/bb.go": "package bb\n"}
	front := "on_the_way:\n  - path: b/\n    issue: 7\n    summary: B is coming.\n"
	r, areas, f := factoryFixture(t, extra, front)
	r.Config.Repo = "o/r"
	got := mustBlock(t, r, areas, f)
	repo, way := sectionOf(got, fxHeadRepo), sectionOf(got, fxHeadWay)
	if !strings.Contains(repo, "bb") || strings.Contains(repo, "b/x") || strings.Contains(repo, "2 packages") {
		t.Errorf("b and b/x must move, bb must stay:\n%s", repo)
	}
	if !strings.Contains(way, "| b | — | [#7]("+fxIssueURL+") | B is coming. |") {
		t.Errorf("On the way in wrong:\n%s", way)
	}
}

func TestFactoryBlockRepoOnly(t *testing.T) {
	front := "repo_only:\n  - path: a/file.go\n    reason: Kept here.\n"
	extra := map[string]string{"a/file.go": "package a\n"}
	r, areas, f := factoryFixture(t, extra, front)
	got := mustBlock(t, r, areas, f)
	if !strings.Contains(sectionOf(got, fxHeadFactory), "1 packages: a") {
		t.Errorf("a must stay in Factory:\n%s", got)
	}
	repo := sectionOf(got, fxHeadRepo)
	if !strings.Contains(repo, "| a/file.go | [x](x.md) | Kept here. |") || strings.Contains(repo, "[]()") {
		t.Errorf("repo_only line wrong:\n%s", repo)
	}
	front += "    issue: 7\n"
	r, areas, f = factoryFixture(t, extra, front)
	r.Config.Repo = "o/r"
	if repo = sectionOf(mustBlock(t, r, areas, f), fxHeadRepo); !strings.Contains(repo, "Kept here. [#7]("+fxIssueURL+")") {
		t.Errorf("issue link missing:\n%s", repo)
	}
}

func TestFactoryBlockLinks(t *testing.T) {
	extra := map[string]string{
		fxPackWork:                   "a: 1\n",
		"docs/areas/packs.md":        "packs\n",
		"docs/architecture/packs.md": "---\narea: packs\nsummary: P.\npaths:\n  - path: pack\n    summary: Packs.\n---\n# Packs\n",
	}
	r, areas, f := factoryFixture(t, extra, "")
	got := mustBlock(t, r, areas, f)
	if !strings.Contains(got, "[x](x.md) | 1 packages: a") || !strings.Contains(got, "| — | 1 packages: b") {
		t.Errorf("area links wrong:\n%s", got)
	}
	if !strings.Contains(got, "| [packs](packs.md) |") {
		t.Errorf("pack line does not link packs:\n%s", got)
	}
}

func TestFactoryBlockNeedsRepoForIssues(t *testing.T) {
	front := "on_the_way:\n  - path: b\n    issue: 7\n    summary: S.\n"
	r, areas, f := factoryFixture(t, nil, front)
	r.Config.Repo = ""
	if _, err := FactoryBlock(r, areas, f); err == nil {
		t.Fatal("want an error when [forge] repo is unset")
	}
}

const (
	realRoot        = "../.."
	maxSectionLines = 40
)

// realFactory loads the real repo and its factory doc.
func realFactory(t *testing.T) (Config, *Repo, []*Doc, *Doc) {
	t.Helper()
	cfg, err := ReadConfig(realRoot)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Load(realRoot, cfg)
	if err != nil {
		t.Fatal(err)
	}
	_, areas, _, err := ReadDocs(realRoot, cfg)
	if err != nil {
		t.Fatal(err)
	}
	f, err := ReadFactory(realRoot, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if f == nil {
		t.Fatal("docs/architecture/factory.md is missing")
	}
	return cfg, r, areas, f
}

func TestFactoryBlockSectionsFitOneScreen(t *testing.T) {
	_, r, areas, f := realFactory(t)
	block := mustBlock(t, r, areas, f)
	for _, head := range []string{fxHeadFactory, fxHeadRepo, fxHeadWay} {
		body := strings.TrimRight(sectionOf(block, head), "\n")
		if n := len(strings.Split(body, "\n")) + 1; n > maxSectionLines {
			t.Errorf("section %q has %d lines, want at most %d", head, n, maxSectionLines)
		}
	}
}

func TestRealRepoFactoryHasNoFindings(t *testing.T) {
	cfg, _, _, _ := realFactory(t)
	res, err := Check(realRoot, cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range res.Findings {
		if strings.Contains(f, "factory.md") {
			t.Errorf("finding on factory.md: %s", f)
		}
	}
}
