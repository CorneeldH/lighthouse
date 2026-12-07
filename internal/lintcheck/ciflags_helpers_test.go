package lintcheck

import (
	"reflect"
	"testing"
)

func TestLockfileOK(t *testing.T) {
	cases := []struct {
		name  string
		tool  string
		sub   string
		flags []string
		want  bool
	}{
		{"npm ci", "npm", "ci", nil, true},
		{"npm clean-install", "npm", "clean-install", nil, true},
		{"npm install", "npm", "install", nil, false},
		{"pnpm frozen", "pnpm", "install", []string{"--frozen-lockfile"}, true},
		{"pnpm short frozen", "pnpm", "i", []string{"--frozen-lockfile"}, true},
		{"pnpm not frozen", "pnpm", "install", nil, false},
		{"bun frozen", "bun", "install", []string{"--frozen-lockfile"}, true},
		{"bun not frozen", "bun", "i", nil, false},
		{"yarn immutable", "yarn", "install", []string{"--immutable"}, true},
		{"yarn bare frozen", "yarn", "", []string{"--frozen-lockfile"}, true},
		{"yarn bare", "yarn", "", nil, false},
		{"yarn add", "yarn", "add", []string{"--immutable"}, false},
		{"unknown tool", "pip", "ci", nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := lockfileOK(c.tool, c.sub, c.flags); got != c.want {
				t.Fatalf("lockfileOK(%q, %q, %v) = %v, want %v", c.tool, c.sub, c.flags, got, c.want)
			}
		})
	}
}

func TestScriptExtra(t *testing.T) {
	cases := []struct {
		name string
		tool string
		rest []string
		want []string
	}{
		{"npm after separator", "npm", []string{"--fix", "--", "a", "b"}, []string{"a", "b"}},
		{"npm without separator", "npm", []string{"a"}, nil},
		{"pnpm drops leading separator", "pnpm", []string{"--", "a"}, []string{"a"}},
		{"pnpm keeps the rest", "pnpm", []string{"a", "--", "b"}, []string{"a", "--", "b"}},
		{"yarn empty", "yarn", nil, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := scriptExtra(c.tool, c.rest); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("scriptExtra(%q, %v) = %v, want %v", c.tool, c.rest, got, c.want)
			}
		})
	}
}

func TestScriptName(t *testing.T) {
	cases := []struct {
		name     string
		tool     string
		rest     []string
		wantName string
		wantOK   bool
	}{
		{"run", "npm", []string{"run", "lint", "--", "x"}, "lint", true},
		{"run without a name", "npm", []string{"run"}, "", false},
		{"npm test", "npm", []string{"test"}, "test", true},
		{"npm t", "npm", []string{"t"}, "test", true},
		{"pnpm script", "pnpm", []string{"lint"}, "lint", true},
		{"pnpm builtin", "pnpm", []string{"install"}, "", false},
		{"npm bare script", "npm", []string{"lint"}, "", false},
		{"bun bare script", "bun", []string{"lint"}, "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			name, _, ok := scriptName(c.tool, c.rest)
			if name != c.wantName || ok != c.wantOK {
				t.Fatalf("scriptName(%q, %v) = %q, %v; want %q, %v", c.tool, c.rest, name, ok, c.wantName, c.wantOK)
			}
		})
	}
}

func TestRcDisableValue(t *testing.T) {
	cases := []struct {
		name   string
		line   string
		want   string
		wantOK bool
	}{
		{"disable", "disable=SC2164", "SC2164", true},
		{"spaces around key", "  disable = SC1,SC2", " SC1,SC2", true},
		{"comment dropped", "disable=SC2164 # why", "SC2164 ", true},
		{"comment only", "# disable=SC2164", "", false},
		{"other key", "enable=all", "", false},
		{"no equals", "disable", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := rcDisableValue(c.line)
			if got != c.want || ok != c.wantOK {
				t.Fatalf("rcDisableValue(%q) = %q, %v; want %q, %v", c.line, got, ok, c.want, c.wantOK)
			}
		})
	}
}

func TestJudgeFlagsReturnsTheFirstNonValid(t *testing.T) {
	judge := func(f flag, _ string) (Verdict, string) {
		switch f.name {
		case "--bad":
			return Narrowed, "bad " + f.value
		case "--worse":
			return Unrecognised, "worse"
		}
		return Valid, ""
	}
	cases := []struct {
		name string
		args []string
		v    Verdict
		why  string
	}{
		{"no flags", []string{"x"}, Valid, ""},
		{"first wins", []string{"--bad", "1", "--worse"}, Narrowed, "bad 1"},
		{"later hit", []string{"--ok", "--worse"}, Unrecognised, "worse"},
		{"after separator", []string{"--", "--bad"}, Valid, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v, why := judgeFlags(c.args, map[string]bool{"--bad": true}, ".", judge)
			if v != c.v || why != c.why {
				t.Fatalf("judgeFlags(%v) = %v, %q; want %v, %q", c.args, v, why, c.v, c.why)
			}
		})
	}
}
