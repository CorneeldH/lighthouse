package repoconfig

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

const catalogBlock = `
[[map]]
name = "catalog"
role = "catalog"
file = "docs/site/data/catalog.json"
items = "items"
text = ["what", "why"]

[[map.cover]]
kind = "skill"
each = "pack/core/skills/*"
id = "skill:{name}"
except = ["internal"]

[[map.cover]]
kind = "hook"
registry = "hooks-json"

[[map.derive]]
kind = "skill"
field = "what"
from = "frontmatter:description"
files = ["pack/core/skills/*/SKILL.md"]
`

const viewBlock = `
[[map]]
name = "loop"
role = "view"
file = "docs/site/data/loop.json"
items = "stages[*].chips"
catalog_id = "catalog"
source = "source"
match = { kind = ["lighthouse", "hook"] }
`

func TestMapsParse(t *testing.T) {
	r, err := Load(write(t, full+catalogBlock+viewBlock))
	if err != nil {
		t.Fatal(err)
	}
	want := []Map{
		{
			Name: "catalog", Role: "catalog", File: "docs/site/data/catalog.json", Items: "items",
			Text: []string{"what", "why"},
			Cover: []Cover{
				{Kind: "skill", Each: "pack/core/skills/*", ID: "skill:{name}", Except: []string{"internal"}},
				{Kind: "hook", Registry: "hooks-json"},
			},
			Derive: []Derive{{Kind: "skill", Field: "what", From: "frontmatter:description", Files: []string{"pack/core/skills/*/SKILL.md"}}},
		},
		{
			Name: "loop", Role: "view", File: "docs/site/data/loop.json", Items: "stages[*].chips",
			CatalogID: "catalog", Source: "source", Exempt: "issue",
			Match: map[string][]string{"kind": {"lighthouse", "hook"}},
		},
	}
	if !reflect.DeepEqual(r.Maps, want) {
		t.Errorf("Maps = %+v\nwant %+v", r.Maps, want)
	}
}

func TestMapsExemptExplicit(t *testing.T) {
	body := strings.Replace(viewBlock, `source = "source"`, "source = \"source\"\nexempt = \"todo\"", 1)
	r, err := Load(write(t, full+catalogBlock+body))
	if err != nil {
		t.Fatal(err)
	}
	if r.Maps[1].Exempt != "todo" {
		t.Errorf("Exempt = %q, want todo", r.Maps[1].Exempt)
	}
}

func TestMapsErrors(t *testing.T) {
	block := func(body string) string {
		return "[[map]]\nname = \"a\"\nrole = \"view\"\nfile = \"f.json\"\nitems = \"items\"\n" + body
	}
	tests := []struct {
		name, toml, want string
	}{
		{"unknown key", block("foo = 1\n"), "unknown key map.foo"},
		{"bad role", strings.Replace(block(""), `"view"`, `"x"`, 1), `role "x"`},
		{"two catalogs", strings.Replace(block(""), `"view"`, `"catalog"`, 1) + strings.Replace(strings.Replace(block(""), `"view"`, `"catalog"`, 1), `"a"`, `"b"`, 1), "more than one"},
		{"cover without each and registry", strings.Replace(block(""), `"view"`, `"catalog"`, 1) + "[[map.cover]]\nkind = \"skill\"\n", "each or registry"},
		{"unknown registry", strings.Replace(block(""), `"view"`, `"catalog"`, 1) + "[[map.cover]]\nkind = \"hook\"\nregistry = \"nope\"\n", `registry "nope"`},
		{"file escapes the repo", strings.Replace(block(""), "f.json", "../x.json", 1), "file"},
		{"duplicate name", block("") + block(""), `duplicate name "a"`},
		{"views without a catalog", block(""), `no block has role "catalog"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(write(t, full+tt.toml))
			if err == nil {
				t.Fatal("Load = nil error")
			}
			if !strings.Contains(err.Error(), tt.want) || !strings.Contains(err.Error(), "map") {
				t.Errorf("error %q does not mention %q", err, tt.want)
			}
		})
	}
}

func TestScheduleJobs(t *testing.T) {
	jobs := ScheduleJobs()
	for _, want := range []string{"map-refresh", "map-review"} {
		if !slices.Contains(jobs, want) {
			t.Errorf("ScheduleJobs = %v, missing %s", jobs, want)
		}
	}
	jobs[0] = "mutated"
	if ScheduleJobs()[0] == "mutated" {
		t.Error("ScheduleJobs returns the shared slice, not a copy")
	}
}

func TestMapsNoBlocksValid(t *testing.T) {
	r, err := Load(write(t, full))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Maps) != 0 {
		t.Errorf("Maps = %+v, want none", r.Maps)
	}
}
