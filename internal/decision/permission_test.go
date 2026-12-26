package decision

import "testing"

// Classification: pure function and key codec; the regression surface is a path the floor lets
// through that a run could use to leave its worktree or change its own hooks, and an object key
// that collides with another session or with the permission resume trigger.

// Red when a part of the object is not encoded or the parse is not its inverse.
func TestPermissionObjectRoundTrip(t *testing.T) {
	obj := ObjectPermissionOf("sess-1", "Edit", "/w/a:b.txt")
	if len(obj) >= 11 && obj[:11] == "permission:" {
		t.Errorf("object %q starts with the permission resume trigger", obj)
	}
	s, tool, path, ok := ParseObjectPermission(obj)
	if !ok || s != "sess-1" || tool != "Edit" || path != "/w/a:b.txt" {
		t.Errorf("ParseObjectPermission(%q) = %q %q %q %v", obj, s, tool, path, ok)
	}
	if key := Key(PointPermission, obj); key != "decision:permission:"+obj {
		t.Errorf("Key = %q", key)
	}
	for _, bad := range []string{"", "a:b", "a:b:c:d", "a::c", "a:b:%zz"} {
		if _, _, _, ok := ParseObjectPermission(bad); ok {
			t.Errorf("ParseObjectPermission(%q) is ok", bad)
		}
	}
}

// Red when the floor lets one of these through, or refuses the two ok cases.
func TestPermissionFloor(t *testing.T) {
	const w = "/w"
	r := func(tool, path string) PermissionPrompt {
		return PermissionPrompt{Tool: tool, Path: path, Resolved: true}
	}
	refused := map[string]PermissionPrompt{
		"missing":          {Tool: "Edit", Path: "/w/a.go", Resolved: true, Missing: true},
		"outside":          r("Edit", "/x/a.go"),
		"sibling prefix":   r("Edit", "/w2/a.go"),
		"dotdot":           r("Edit", "/w/../x"),
		"resolved outside": r("Write", "/outside/real.go"),
		"worktree itself":  r("Edit", "/w"),
		"git":              r("Edit", "/w/.git/config"),
		"nested git":       r("Edit", "/w/sub/.git/config"),
		"claude":           r("Edit", "/w/.claude/settings.json"),
		"workflows":        r("Edit", "/w/.github/workflows/ci.yml"),
		"agents":           r("Edit", "/w/AGENTS.md"),
		"claude md":        r("Write", "/w/CLAUDE.md"),
		"lighthouse toml":  r("Edit", "/w/lighthouse.toml"),
		"mcp":              r("Edit", "/w/.mcp.json"),
		"gitmodules":       r("Edit", "/w/.gitmodules"),
		"empty path":       r("Edit", ""),
		"bash":             r("Bash", "/w/a.go"),
		"glob tool":        r("Glob", "/w/a.go"),
		"grep tool":        r("Grep", "/w/a.go"),
		"mcp tool":         r("mcp__x__write", "/w/a.go"),
		"notebook":         r("NotebookEdit", "/w/a.ipynb"),
		"star":             r("Edit", "/w/*.go"),
		"question mark":    r("Edit", "/w/a?.go"),
		"bracket":          r("Edit", "/w/[a].go"),
		"brace":            r("Edit", "/w/{a,b}.go"),
		"comma":            r("Edit", "/w/a,b.go"),
		"paren open":       r("Edit", "/w/a(1).go"),
		"trailing slash":   r("Edit", "/w/internal/"),
		"not resolved":     {Tool: "Edit", Path: "/w/a.go"},
		"relative":         r("Edit", "internal/a.go"),
	}
	for name, p := range refused {
		if ok, why := PermissionFloor(p, w); ok || why == "" {
			t.Errorf("%s: PermissionFloor(%+v) = %v, %q; want false with a reason", name, p, ok, why)
		}
	}
	if ok, _ := PermissionFloor(r("Edit", "/w/a.go"), ""); ok {
		t.Error("an empty worktree lets a path through")
	}
	if ok, _ := PermissionFloor(r("Edit", "/w/a.go"), "w"); ok {
		t.Error("a relative worktree lets a path through")
	}
	for _, p := range []PermissionPrompt{r("Edit", "/w/internal/x.go"), r("Write", "/w/internal/new/file.go"), r("Read", "/w/docs/a.md")} {
		if ok, why := PermissionFloor(p, w); !ok || why != "" {
			t.Errorf("PermissionFloor(%+v) = %v, %q; want true", p, ok, why)
		}
	}
}
