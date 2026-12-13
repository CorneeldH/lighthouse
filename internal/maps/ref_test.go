package maps

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/orderedjson"
)

const testSlug = "CorneeldH/lighthouse"

func fixtureRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestResolve(t *testing.T) {
	root := fixtureRepo(t, map[string]string{
		"a.go":          "package a\n\nfunc Run() {}\n",
		"pkg/t.go":      "package pkg\n\ntype T struct{}\n\nfunc (t *T) M() {}\nfunc (t T) V() {}\n",
		"pkg/t_test.go": "package pkg\n\nfunc OnlyInTest() {}\n",
		"pkg/win.go":    "//go:build windows\n\npackage pkg\n\nfunc Win() {}\n",
		"tool.py":       "def f():\n    pass\n\nclass C:\n    def m(self):\n        pass\n\nclass D:\n    def x(self):\n        pass\n",
		"notes.md":      "one\nanchor text\nthree\n",
		"dup.md":        "anchor\nanchor\n",
	})
	cases := []struct {
		name string
		ref  Ref
		want string // substring of the error; empty = ok
	}{
		{"path exists", Ref{Path: "a.go"}, ""},
		{"path missing", Ref{Path: "nope.go"}, "nope.go"},
		{"path escapes the repo", Ref{Path: "../../x"}, "../../x"},
		{"go func in file", Ref{Path: "a.go", Symbol: "Run"}, ""},
		{"go func missing", Ref{Path: "a.go", Symbol: "Gone"}, "Gone"},
		{"go pointer method in dir", Ref{Path: "pkg", Symbol: "T.M"}, ""},
		{"go value method in dir", Ref{Path: "pkg", Symbol: "T.V"}, ""},
		{"go type in dir", Ref{Path: "pkg", Symbol: "T"}, ""},
		{"go symbol only in test", Ref{Path: "pkg", Symbol: "OnlyInTest"}, "OnlyInTest"},
		{"go build tag ignored", Ref{Path: "pkg", Symbol: "Win"}, ""},
		{"python func", Ref{Path: "tool.py", Symbol: "f"}, ""},
		{"python method", Ref{Path: "tool.py", Symbol: "C.m"}, ""},
		{"python method of other class", Ref{Path: "tool.py", Symbol: "C.x"}, "C.x"},
		{"python class", Ref{Path: "tool.py", Symbol: "D"}, ""},
		{"anchor once", Ref{Path: "notes.md", Symbol: "anchor text"}, ""},
		{"anchor twice", Ref{Path: "dup.md", Symbol: "anchor"}, "2 lines"},
		{"anchor zero", Ref{Path: "notes.md", Symbol: "absent"}, "absent"},
		{"blob URL", Ref{Path: "https://github.com/CorneeldH/lighthouse/blob/dev/a.go", Symbol: "Run"}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := Resolve(root, c.ref, testSlug)
			switch {
			case c.want == "" && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
				t.Fatalf("error = %v, want containing %q", err, c.want)
			}
		})
	}
}

func TestRepoPath(t *testing.T) {
	cases := []struct {
		in, want string
		fail     bool
	}{
		{"https://github.com/CorneeldH/lighthouse/blob/main/docs/x.md", "docs/x.md", false},
		{"https://github.com/CorneeldH/lighthouse/blob/dev/docs/x.md", "docs/x.md", false},
		{"https://github.com/Other/lighthouse/blob/main/docs/x.md", "", true},
		{"https://gitlab.com/CorneeldH/lighthouse/blob/main/docs/x.md", "", true},
		{"docs/x.md", "docs/x.md", false},
	}
	for _, c := range cases {
		got, err := RepoPath(c.in, testSlug)
		if (err != nil) != c.fail || got != c.want {
			t.Errorf("RepoPath(%q) = %q, %v; want %q, fail=%v", c.in, got, err, c.want, c.fail)
		}
	}
}

func TestRefs(t *testing.T) {
	one := orderedjson.NewObject()
	one.Set("path", "a.go")
	one.Set("symbol", "Run")
	two := map[string]any{"path": "b.go"}

	got, err := Refs(one)
	if err != nil || len(got) != 1 || got[0] != (Ref{Path: "a.go", Symbol: "Run"}) {
		t.Fatalf("object: %v, %v", got, err)
	}
	got, err = Refs([]any{one, two})
	if err != nil || len(got) != 2 || got[1] != (Ref{Path: "b.go"}) {
		t.Fatalf("list: %v, %v", got, err)
	}
	if _, err = Refs("a.go"); err == nil {
		t.Fatal("scalar must fail")
	}
	if _, err = Refs(map[string]any{"symbol": "x"}); err == nil {
		t.Fatal("missing path must fail")
	}
}

func TestRefsRejects(t *testing.T) {
	tests := map[string]any{
		"empty list":        []any{},
		"non-string symbol": map[string]any{"path": "a.go", "symbol": 5.0},
	}
	for name, v := range tests {
		if _, err := Refs(v); err == nil {
			t.Errorf("%s must fail", name)
		}
	}
}
