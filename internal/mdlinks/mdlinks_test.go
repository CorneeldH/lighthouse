package mdlinks

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const fixturePath = "../../tests/pack/fixtures/md_links/links.json"

type textCase[T any] struct {
	Name   string `json:"name"`
	Text   string `json:"text"`
	Expect T      `json:"expect"`
}

type problemCase struct {
	Name   string            `json:"name"`
	Files  map[string]string `json:"files"`
	Dirs   []string          `json:"dirs"`
	MD     string            `json:"md"`
	Expect [][2]string       `json:"expect"`
}

type fixtures struct {
	StripCode []textCase[string]   `json:"strip_code"`
	Relative  []textCase[[]string] `json:"relative"`
	Absolute  []textCase[[]string] `json:"absolute"`
	Problems  []problemCase        `json:"problems"`
}

func loadFixtures(t *testing.T) fixtures {
	t.Helper()
	raw, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatal(err)
	}
	var f fixtures
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.StripCode) == 0 || len(f.Relative) == 0 || len(f.Absolute) == 0 || len(f.Problems) == 0 {
		t.Fatalf("a fixture section is empty: %d/%d/%d/%d",
			len(f.StripCode), len(f.Relative), len(f.Absolute), len(f.Problems))
	}
	return f
}

func sameList(got, want []string) bool {
	return len(got) == 0 && len(want) == 0 || reflect.DeepEqual(got, want)
}

func sameProblems(got, want [][2]string) bool {
	return len(got) == 0 && len(want) == 0 || reflect.DeepEqual(got, want)
}

// writeProblemTree lays out the files and directories of one problem case under root.
func writeProblemTree(t *testing.T, root string, c problemCase) {
	t.Helper()
	for rel, body := range c.Files {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range c.Dirs {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

// runProblemCase runs FindProblems on one problem case in a fresh temporary tree.
func runProblemCase(t *testing.T, c problemCase) {
	root := t.TempDir()
	writeProblemTree(t, root, c)
	got, err := FindProblems(filepath.Join(root, c.MD), root)
	if err != nil {
		t.Fatal(err)
	}
	var pairs [][2]string
	for _, p := range got {
		pairs = append(pairs, [2]string{p.Kind, p.Target})
	}
	if !sameProblems(pairs, c.Expect) {
		t.Errorf("FindProblems = %v, want %v", pairs, c.Expect)
	}
}

// runTextCases runs one subtest per case; check returns the failure text or "".
func runTextCases[T any](t *testing.T, cases []textCase[T], check func(c textCase[T]) string) {
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			if msg := check(c); msg != "" {
				t.Error(msg)
			}
		})
	}
}

func checkStripCode(c textCase[string]) string {
	if got := StripCode(c.Text); got != c.Expect {
		return fmt.Sprintf("StripCode(%q) = %q, want %q", c.Text, got, c.Expect)
	}
	return ""
}

func checkRelative(c textCase[[]string]) string {
	if got := RelativeLinks(c.Text); !sameList(got, c.Expect) {
		return fmt.Sprintf("RelativeLinks(%q) = %q, want %q", c.Text, got, c.Expect)
	}
	return ""
}

func checkAbsolute(c textCase[[]string]) string {
	if got := AbsoluteLinks(c.Text); !sameList(got, c.Expect) {
		return fmt.Sprintf("AbsoluteLinks(%q) = %q, want %q", c.Text, got, c.Expect)
	}
	return ""
}

func TestSameProblems(t *testing.T) {
	one := [][2]string{{"absolute", "/x"}}
	cases := []struct {
		name      string
		got, want [][2]string
		same      bool
	}{
		{"nil and empty are equal", nil, [][2]string{}, true},
		{"equal lists", one, [][2]string{{"absolute", "/x"}}, true},
		{"empty got, filled want", nil, one, false},
		{"filled got, empty want", one, nil, false},
		{"different lists", one, [][2]string{{"broken", "y"}}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := sameProblems(c.got, c.want); got != c.same {
				t.Errorf("sameProblems(%v, %v) = %v, want %v", c.got, c.want, got, c.same)
			}
		})
	}
}

// TestFixtures runs the cases of tests/pack/fixtures/md_links, written with the former Python link
// parser as the oracle.
func TestFixtures(t *testing.T) {
	f := loadFixtures(t)
	t.Run("strip_code", func(t *testing.T) { runTextCases(t, f.StripCode, checkStripCode) })
	t.Run("relative", func(t *testing.T) { runTextCases(t, f.Relative, checkRelative) })
	t.Run("absolute", func(t *testing.T) { runTextCases(t, f.Absolute, checkAbsolute) })
	t.Run("problems", func(t *testing.T) {
		for _, c := range f.Problems {
			t.Run(c.Name, func(t *testing.T) { runProblemCase(t, c) })
		}
	})
}

func TestFindProblemsReadError(t *testing.T) {
	root := t.TempDir()
	if _, err := FindProblems(filepath.Join(root, "missing.md"), root); err == nil {
		t.Fatal("want an error for an unreadable file, got nil")
	}
}
