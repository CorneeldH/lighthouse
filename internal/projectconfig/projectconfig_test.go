package projectconfig

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

func appendMissing(t *testing.T, in string, want []Table) (string, []string, []string) {
	t.Helper()
	out, added, manual, err := AppendMissing([]byte(in), want)
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	md, err := toml.Decode(string(out), &v)
	if err != nil {
		t.Fatalf("output is not valid TOML: %v\n%s", err, out)
	}
	for _, k := range added {
		if !md.IsDefined(strings.Split(k, ".")...) {
			t.Fatalf("added %s is not defined in\n%s", k, out)
		}
	}
	return string(out), added, manual
}

func TestAppendToEmpty(t *testing.T) {
	out, added, _ := appendMissing(t, "", CoreTables(Forge{Kind: "github", Repo: "acme/w"}, true))
	if want := "[project]\nlanguage = \"en\"\n\n[forge]\nkind = \"github\"\nrepo = \"acme/w\"\n"; out != want {
		t.Fatalf("got %q", out)
	}
	if strings.Join(added, ",") != "project.language,forge.kind,forge.repo" {
		t.Fatalf("added %v", added)
	}
}

const paiaShaped = `# Project config. Committed.

[forge]
repo = "acme/w"   # the repo

[forge.board]
project_number = 1

[controller]
state_dir = "x/controller"
# knobs follow
plekken = 4
`

func TestAppendKeepsEverything(t *testing.T) {
	out, added, manual := appendMissing(t, paiaShaped, CoreTables(Forge{Kind: "github", Repo: "acme/w"}, true))
	want := strings.Replace(paiaShaped, "repo = \"acme/w\"   # the repo\n", "repo = \"acme/w\"   # the repo\nkind = \"github\"\n", 1) + "\n[project]\nlanguage = \"en\"\n"
	if out != want {
		t.Fatalf("got\n%s\nwant\n%s", out, want)
	}
	if strings.Join(added, ",") != "project.language,forge.kind" || len(manual) != 0 {
		t.Fatalf("added %v manual %v", added, manual)
	}
}

func TestAppendBeforeTrailingComments(t *testing.T) {
	in := "[forge]\nrepo = \"a/b\"\n\n# about the next table\n[labels]\nx = \"y\"\n"
	out, _, _ := appendMissing(t, in, []Table{{Name: "forge", Keys: []KV{{"kind", `"github"`}}}})
	if want := "[forge]\nrepo = \"a/b\"\nkind = \"github\"\n\n# about the next table\n[labels]\nx = \"y\"\n"; out != want {
		t.Fatalf("got %q", out)
	}
}

func TestAppendToEmptySection(t *testing.T) {
	out, _, _ := appendMissing(t, "[forge]\n[labels]\n", []Table{{Name: "forge", Keys: []KV{{"kind", `"github"`}}}})
	if want := "[forge]\nkind = \"github\"\n[labels]\n"; out != want {
		t.Fatalf("got %q", out)
	}
}

func TestAppendWithoutFinalNewline(t *testing.T) {
	out, _, _ := appendMissing(t, "[labels]\nx = \"y\"", []Table{{Name: "project", Keys: []KV{{"language", `"en"`}}}})
	if want := "[labels]\nx = \"y\"\n\n[project]\nlanguage = \"en\"\n"; out != want {
		t.Fatalf("got %q", out)
	}
}

func TestAppendNothingMissing(t *testing.T) {
	in := "[project]\nlanguage = \"nl\"\n\n[forge]\nkind = \"github\"\nrepo = \"x/y\"\n"
	out, added, manual := appendMissing(t, in, CoreTables(Forge{Kind: "github", Repo: "acme/w"}, true))
	if out != in || len(added) != 0 || len(manual) != 0 {
		t.Fatalf("out %q added %v manual %v", out, added, manual)
	}
}

func TestManual(t *testing.T) {
	for _, in := range []string{
		"forge = { repo = \"a/b\" }\n",
		"forge.repo = \"a/b\"\n",
		"[forge.board]\nproject_number = 1\n",
	} {
		out, added, manual := appendMissing(t, in, []Table{{Name: "forge", Keys: []KV{{"kind", `"github"`}, {"repo", `"a/b"`}}}})
		if out != in || len(added) != 0 || strings.Join(manual, ",") == "" || !strings.Contains(strings.Join(manual, ","), "forge.kind") {
			t.Errorf("in %q: out %q added %v manual %v", in, out, added, manual)
		}
	}
}

func TestInvalidTOML(t *testing.T) {
	out, _, _, err := AppendMissing([]byte("[forge\n"), CoreTables(Forge{Kind: "github", Repo: "a/b"}, true))
	if err == nil || out != nil {
		t.Fatalf("err %v out %q", err, out)
	}
}

func TestForgeFromRemote(t *testing.T) {
	const own = "git.example.org"
	cases := []struct {
		name, in string
		hosts    []string
		want     Forge
		ok       bool
	}{
		{"github https .git", "https://github.com/acme/w.git", nil, Forge{"github", "acme/w", ""}, true},
		{"github https", "https://github.com/acme/w", nil, Forge{"github", "acme/w", ""}, true},
		{"github slash", "https://github.com/acme/w/", nil, Forge{"github", "acme/w", ""}, true},
		{"github scp", "git@github.com:acme/w.git", nil, Forge{"github", "acme/w", ""}, true},
		{"github ssh", "ssh://git@github.com/acme/w", nil, Forge{"github", "acme/w", ""}, true},
		{"github chars", "https://github.com/Acme-1/my.repo.git", nil, Forge{"github", "Acme-1/my.repo", ""}, true},
		{"gitlab https subgroup", "https://gitlab.com/g/s/r.git/", nil, Forge{"gitlab", "g/s/r", ""}, true},
		{"gitlab scp", "git@gitlab.com:g/s/r.git", nil, Forge{"gitlab", "g/s/r", ""}, true},
		{"gitlab ssh", "ssh://git@gitlab.com/g/s/r", nil, Forge{"gitlab", "g/s/r", ""}, true},
		{"gitlab two segments", "https://gitlab.com/g/r", nil, Forge{"gitlab", "g/r", ""}, true},
		{"gitlab host case", "https://GitLab.com/g/r", nil, Forge{"gitlab", "g/r", ""}, true},
		{"own https", "https://git.example.org/g/s/r", []string{own}, Forge{"gitlab", "g/s/r", own}, true},
		{"own scp", "git@git.example.org:g/r.git", []string{own}, Forge{"gitlab", "g/r", own}, true},
		{"own ssh port", "ssh://git@git.example.org:2222/g/s/r.git", []string{own}, Forge{"gitlab", "g/s/r", own}, true},
		{"own https port", "https://git.example.org:8443/g/r", []string{own}, Forge{"gitlab", "g/r", own}, true},
		{"own mixed case", "https://Git.Example.org/g/r", []string{"GIT.example.org"}, Forge{"gitlab", "g/r", own}, true},
		{"own after junk host", "https://git.example.org/g/r", []string{"bad host", "", own}, Forge{"gitlab", "g/r", own}, true},
		{"gitlab.com in list", "https://gitlab.com/g/r", []string{"gitlab.com"}, Forge{"gitlab", "g/r", ""}, true},
		{"gitlab one segment", "https://gitlab.com/solo", nil, Forge{}, false},
		{"github three segments", "https://github.com/a/b/c", nil, Forge{}, false},
		{"github one segment", "https://github.com/a", nil, Forge{}, false},
		{"unknown host", "git@git.example.org:g/s/r.git", nil, Forge{}, false},
		{"other known host", "git@git.example.org:g/r.git", []string{"other.org"}, Forge{}, false},
		{"quote in segment", "https://gitlab.com/g/s\"/r", nil, Forge{}, false},
		{"angle in segment", "git@gitlab.com:g/<x>/r", nil, Forge{}, false},
		{"github quote", "git@github.com:a/b\"c", nil, Forge{}, false},
		{"empty segment", "https://gitlab.com/g//r", nil, Forge{}, false},
		{"regex host not a wildcard", "https://gitXexample.org/g/r", []string{own}, Forge{}, false},
		{"hostile host entry ignored", "https://gitlab.com/g/r", []string{"a\"b"}, Forge{"gitlab", "g/r", ""}, true},
		{"empty", "", nil, Forge{}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := ForgeFromRemote(c.in, c.hosts)
			if ok != c.ok || got != c.want {
				t.Errorf("ForgeFromRemote(%q, %v) = %+v %v, want %+v %v", c.in, c.hosts, got, ok, c.want, c.ok)
			}
		})
	}
}

func TestCoreTablesWithoutRepo(t *testing.T) {
	tables := CoreTables(Forge{}, false)
	if len(tables) != 1 || tables[0].Name != "project" {
		t.Fatalf("tables %+v", tables)
	}
}

func TestCoreTablesForge(t *testing.T) {
	cases := []struct {
		name string
		f    Forge
		want []KV
	}{
		{"github", Forge{"github", "a/b", ""}, []KV{{"kind", `"github"`}, {"repo", `"a/b"`}}},
		{"gitlab.com", Forge{"gitlab", "g/s/r", ""}, []KV{{"kind", `"gitlab"`}, {"repo", `"g/s/r"`}}},
		{"own host", Forge{"gitlab", "g/r", "git.example.org"}, []KV{{"kind", `"gitlab"`}, {"repo", `"g/r"`}, {"host", `"git.example.org"`}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tables := CoreTables(c.f, true)
			if len(tables) != 2 || tables[1].Name != "forge" || !slices.Equal(tables[1].Keys, c.want) {
				t.Fatalf("tables %+v, want forge keys %v", tables, c.want)
			}
		})
	}
}

func TestParseFragment(t *testing.T) {
	got, err := ParseFragment([]byte("# c\n[test_gate]\ncommand = \"uv run pytest -q\"\n\nunchecked_exit_codes = [3, 4, 5]\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := []Table{{Name: "test_gate", Keys: []KV{{"command", `"uv run pytest -q"`}, {"unchecked_exit_codes", "[3, 4, 5]"}}}}
	if len(got) != 1 || got[0].Name != want[0].Name || len(got[0].Keys) != 2 || got[0].Keys[0] != want[0].Keys[0] || got[0].Keys[1] != want[0].Keys[1] {
		t.Fatalf("got %#v", got)
	}
}

func TestParseFragmentTwoTables(t *testing.T) {
	got, err := ParseFragment([]byte("[a]\nx = 1\n[b.c]\ny = \"z\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[1].Name != "b.c" || got[1].Keys[0] != (KV{"y", `"z"`}) {
		t.Fatalf("got %#v", got)
	}
}

func TestParseFragmentRejects(t *testing.T) {
	cases := map[string]struct{ in, line string }{
		"key before header":   {"a = 1\n[t]\nb = 2\n", "line 1"},
		"multi-line value":    {"[t]\na = [1,\n2]\n", "line 2"},
		"empty table":         {"[t]\n[u]\nb = 1\n", "line 1"},
		"empty last table":    {"[t]\nb = 1\n[u]\n", "line 3"},
		"table twice":         {"[t]\na = 1\n[t]\nb = 1\n", "line 3"},
		"key twice":           {"[t]\na = 1\na = 2\n", "line 3"},
		"array of tables":     {"[[t]]\na = 1\n", "line 1"},
		"dotted key":          {"[t]\na.b = 1\n", "line 2"},
		"upper-case table":    {"[T]\na = 1\n", "line 1"},
		"no value":            {"[t]\na = \n", "line 2"},
		"trailing comment":    {"[t]\na = 1 # c\n", "line 2"},
		"subtable of a table": {"[t]\na = 1\n[t.a]\nb = 1\n", "line 3"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := ParseFragment([]byte(c.in))
			if err == nil {
				t.Fatal("no error")
			}
			if !strings.Contains(err.Error(), c.line) {
				t.Fatalf("error %q does not name %s", err, c.line)
			}
		})
	}
}

func TestLabelTables(t *testing.T) {
	tables := LabelTables("a/b.md")
	if len(tables) != 2 || tables[0].Name != "paths" || len(tables[0].Keys) != 1 || tables[1].Name != "labels" || len(tables[1].Keys) != 4 {
		t.Fatalf("tables = %+v", tables)
	}
	if tables[0].Keys[0] != (KV{Key: "labels", Value: `"a/b.md"`}) {
		t.Fatalf("paths.labels = %+v", tables[0].Keys[0])
	}
	for _, kv := range tables[1].Keys {
		if !strings.HasPrefix(kv.Value, `"`) || !strings.HasSuffix(kv.Value, `"`) {
			t.Errorf("%s = %s is not quoted", kv.Key, kv.Value)
		}
	}
}

// Fails when SetTopLevel appends at the end of the file instead of before the first
// table header: the key would then land inside the last table.
func TestSetTopLevelInsertsBeforeFirstTable(t *testing.T) {
	out, err := SetTopLevel([]byte("[project]\nlanguage = \"nl\"\n"), "level", `"light"`)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Level   string
		Project struct{ Language string }
	}
	if _, err := toml.Decode(string(out), &got); err != nil {
		t.Fatal(err)
	}
	if got.Level != "light" || got.Project.Language != "nl" {
		t.Errorf("got %+v from:\n%s", got, out)
	}
	if !strings.HasPrefix(string(out), "level = \"light\"\n") {
		t.Errorf("key not before the first table:\n%s", out)
	}
}

// Fails when the replace drops the trailing comment or the surrounding lines.
func TestSetTopLevelReplacesAndKeepsComments(t *testing.T) {
	in := "# head\nlevel = \"light\" # why\n\n[project]\nlanguage = \"nl\"\n"
	out, err := SetTopLevel([]byte(in), "level", `"full"`)
	if err != nil {
		t.Fatal(err)
	}
	want := "# head\nlevel = \"full\" # why\n\n[project]\nlanguage = \"nl\"\n"
	if string(out) != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
}

// Fails when the insert assumes a header exists (no tables) or forgets the final newline.
func TestSetTopLevelFileWithoutTables(t *testing.T) {
	for in, want := range map[string]string{
		"":                "level = \"light\"\n",
		"a = 1":           "a = 1\nlevel = \"light\"\n",
		"# only\na = 1\n": "# only\na = 1\nlevel = \"light\"\n",
	} {
		out, err := SetTopLevel([]byte(in), "level", `"light"`)
		if err != nil {
			t.Fatal(err)
		}
		if string(out) != want {
			t.Errorf("in %q: got %q, want %q", in, out, want)
		}
	}
}

// Fails when the scan matches a key line anywhere instead of only before the first header.
func TestSetTopLevelIgnoresSameKeyInsideATable(t *testing.T) {
	in := "[forge]\nlevel = \"x\"\n"
	out, err := SetTopLevel([]byte(in), "level", `"light"`)
	if err != nil {
		t.Fatal(err)
	}
	want := "level = \"light\"\n\n[forge]\nlevel = \"x\"\n"
	if string(out) != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
}

// Fails when invalid input is accepted instead of reported.
func TestSetTopLevelInvalidTOML(t *testing.T) {
	if _, err := SetTopLevel([]byte("[broken"), "level", `"light"`); err == nil {
		t.Error("want an error for invalid TOML")
	}
	if _, err := SetTopLevel([]byte("a = 1\n"), "level", `"unterminated`); err == nil {
		t.Error("want an error for an invalid value")
	}
}

// Fails when SetTopLevel puts a new key above a file's leading comment block when the top
// section holds only comments, instead of after that block.
func TestSetTopLevelAfterLeadingComments(t *testing.T) {
	for name, c := range map[string][2]string{
		"blank then table":   {"# Lighthouse\n# config\n\n[project]\nlanguage = \"nl\"\n", "# Lighthouse\n# config\nlevel = \"light\"\n\n[project]\nlanguage = \"nl\"\n"},
		"comments only":      {"# only\n", "# only\nlevel = \"light\"\n"},
		"comment on a table": {"# project settings\n[project]\nlanguage = \"nl\"\n", "level = \"light\"\n\n# project settings\n[project]\nlanguage = \"nl\"\n"},
	} {
		out, err := SetTopLevel([]byte(c[0]), "level", `"light"`)
		if err != nil {
			t.Fatal(name, err)
		}
		if string(out) != c[1] {
			t.Errorf("%s: got:\n%s\nwant:\n%s", name, out, c[1])
		}
	}
}

// Fails when init proposes area_prefix: without area labels on the forge the prefix makes
// write-issue step 3b demand a label that cannot exist.
func TestLabelTablesProposeNoAreaPrefix(t *testing.T) {
	for _, tb := range LabelTables("a/b.md") {
		for _, kv := range tb.Keys {
			if kv.Key == "area_prefix" {
				t.Errorf("[%s] proposes area_prefix = %s", tb.Name, kv.Value)
			}
		}
	}
}

func TestLabelTablesUseNewKeys(t *testing.T) {
	var labels []KV
	for _, tb := range LabelTables("a/b.md") {
		if tb.Name == "labels" {
			labels = tb.Keys
		}
	}
	got := map[string]string{}
	for _, kv := range labels {
		got[kv.Key] = kv.Value
	}
	if got["needs_session"] != `"needs-session"` || got["needs_action"] != `"needs-action"` {
		t.Errorf("labels = %v, want needs_session and needs_action", got)
	}
	for _, old := range []string{"needs_shaping", "needs_decision", "needs_testing"} {
		if _, ok := got[old]; ok {
			t.Errorf("labels still has %s", old)
		}
	}
}

func TestAppendMissingShapes(t *testing.T) {
	kv := func(k string) KV { return KV{Key: k, Value: `"v"`} }
	tests := []struct {
		name    string
		in      string
		want    []Table
		out     string
		added   string
		manual  string
		wantErr string
	}{
		{
			name:  "inserts, new tables and keys in table order",
			in:    "[forge]\nrepo = \"a\"\n\n[labels]\nx = \"y\"\n",
			want:  []Table{{"forge", []KV{kv("repo"), kv("kind")}}, {"project", []KV{kv("language")}}, {"labels", []KV{kv("x"), kv("z")}}, {"extra", []KV{kv("a"), kv("b")}}},
			out:   "[forge]\nrepo = \"a\"\nkind = \"v\"\n\n[labels]\nx = \"y\"\nz = \"v\"\n\n[project]\nlanguage = \"v\"\n\n[extra]\na = \"v\"\nb = \"v\"\n",
			added: "forge.kind,project.language,labels.z,extra.a,extra.b",
		},
		{
			name:  "a manual key beside a new table",
			in:    "forge = {repo=\"a\"}\n",
			want:  []Table{{"forge", []KV{kv("kind")}}, {"project", []KV{kv("language")}}},
			out:   "forge = {repo=\"a\"}\n\n[project]\nlanguage = \"v\"\n",
			added: "project.language", manual: "forge.kind",
		},
		{
			name:  "a dotted table name",
			in:    "[forge]\nrepo = \"a\"\n",
			want:  []Table{{"forge.board", []KV{kv("n")}}, {"forge", []KV{kv("kind")}}},
			out:   "[forge]\nrepo = \"a\"\nkind = \"v\"\n\n[forge.board]\nn = \"v\"\n",
			added: "forge.board.n,forge.kind",
		},
		{
			name:  "a dotted table that exists",
			in:    "[forge]\nrepo = \"a\"\n[forge.board]\nm = 1\n",
			want:  []Table{{"forge.board", []KV{kv("n")}}},
			out:   "[forge]\nrepo = \"a\"\n[forge.board]\nm = 1\nn = \"v\"\n",
			added: "forge.board.n",
		},
		{
			name:  "CRLF section keeps its line ends, the new line is LF",
			in:    "[forge]\r\nrepo = \"a\"\r\n",
			want:  []Table{{"forge", []KV{kv("kind")}}},
			out:   "[forge]\r\nrepo = \"a\"\r\nkind = \"v\"\n",
			added: "forge.kind",
		},
		{
			name:  "two new tables after content",
			in:    "x = 1\n",
			want:  []Table{{"p", []KV{kv("a")}}, {"q", []KV{kv("b")}}},
			out:   "x = 1\n\n[p]\na = \"v\"\n\n[q]\nb = \"v\"\n",
			added: "p.a,q.b",
		},
		{
			name: "a table without keys changes nothing",
			in:   "",
			want: []Table{{"a", nil}},
			out:  "",
		},
		{
			name:    "an insert that breaks the file",
			in:      "[a]\nx = 1\n",
			want:    []Table{{"a", []KV{{"y", "\"unterminated"}}}},
			wantErr: "lighthouse.toml: adding a.y would break the file: toml: line 3 (last key \"a.y\"): strings cannot contain newlines",
		},
		{
			name:    "a new table that breaks the file",
			in:      "",
			want:    []Table{{"a", []KV{{"y", "= ="}}}},
			wantErr: "lighthouse.toml: adding a.y would break the file: toml: line 2 (last key \"a.y\"): expected value but found '=' instead",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, added, manual, err := AppendMissing([]byte(tt.in), tt.want)
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr || out != nil || added != nil || manual != nil {
					t.Fatalf("err %v out %q added %v manual %v", err, out, added, manual)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if string(out) != tt.out || strings.Join(added, ",") != tt.added || strings.Join(manual, ",") != tt.manual {
				t.Errorf("out %q added %v manual %v", out, added, manual)
			}
		})
	}
}

// Fails when GlossaryTables stops proposing [paths] glossary with the default path.
func TestGlossaryTables(t *testing.T) {
	got := GlossaryTables()
	if len(got) != 1 || got[0].Name != "paths" || len(got[0].Keys) != 1 {
		t.Fatalf("GlossaryTables() = %+v, want one paths table with one key", got)
	}
	if k := got[0].Keys[0]; k.Key != "glossary" || k.Value != strconv.Quote(DefaultGlossaryPath) {
		t.Errorf("key = %+v, want glossary = %q", k, DefaultGlossaryPath)
	}
}
