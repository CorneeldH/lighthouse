package decision

import (
	"strings"
	"testing"
)

// Classification: pure function and key codec; the regression surface is a path the floor lets
// through that a run could use to leave its worktree or change its own hooks, and an object key
// that collides with another session or with the permission resume trigger.

const (
	toolEdit  = "Edit"
	toolWrite = "Write"
	toolRead  = "Read"
	floorRoot = "/w"
)

// Red when a part of the object is not encoded or the parse is not its inverse. A session id of
// "permission" cannot collide with the resume trigger "permission:<id>": the object always has
// three encoded parts, and the trigger has one.
func TestPermissionObjectRoundTrip(t *testing.T) {
	for _, session := range []string{"sess-1", "permission"} {
		obj := ObjectPermissionOf(session, toolEdit, "/w/a:b.txt")
		s, tool, path, ok := ParseObjectPermission(obj)
		if !ok || s != session || tool != toolEdit || path != "/w/a:b.txt" {
			t.Errorf("ParseObjectPermission(%q) = %q %q %q %v", obj, s, tool, path, ok)
		}
		if key := Key(PointPermission, obj); key != "decision:permission:"+obj {
			t.Errorf("Key = %q", key)
		}
	}
	if obj := ObjectPermissionOf("sess-1", toolEdit, "/w/a"); strings.HasPrefix(obj, "permission:") {
		t.Errorf("object %q starts with the permission resume trigger", obj)
	}
}

// Red when the parse accepts a shape that is not three non-empty encoded parts.
func TestParseObjectPermissionRefusesOtherShapes(t *testing.T) {
	for _, bad := range []string{"", "a:b", "a:b:c:d", "a::c", "a:b:%zz"} {
		if _, _, _, ok := ParseObjectPermission(bad); ok {
			t.Errorf("ParseObjectPermission(%q) is ok", bad)
		}
	}
}

type floorCase struct{ name, tool, path string }

// Red when the floor lets one of these through.
func TestPermissionFloorRefuses(t *testing.T) {
	cases := []floorCase{
		{"outside", toolEdit, "/x/a.go"},
		{"sibling prefix", toolEdit, "/w2/a.go"},
		{"dotdot", toolEdit, "/w/../x"},
		{"worktree itself", toolEdit, floorRoot},
		{"dot git", toolEdit, "/w/.git/config"},
		{"nested git", toolEdit, "/w/sub/.git/config"},
		{"claude", toolEdit, "/w/.claude/settings.json"},
		{"lighthouse bin", toolEdit, "/w/.lighthouse/bin/use-path"},
		{"lighthouse headings", toolEdit, "/w/.lighthouse/headings.toml"},
		{"nested lighthouse", toolWrite, "/w/sub/.Lighthouse/manifest.toml"},
		{"workflows", toolEdit, "/w/.github/workflows/ci.yml"},
		{"agents", toolEdit, "/w/AGENTS.md"},
		{"claude md", toolWrite, "/w/CLAUDE.md"},
		{"lighthouse toml", toolEdit, "/w/lighthouse.toml"},
		{"mcp", toolEdit, "/w/.mcp.json"},
		{"gitmodules", toolEdit, "/w/.gitmodules"},
		{"empty path", toolEdit, ""},
		{"bash", "Bash", "/w/a.go"},
		{"glob tool", "Glob", "/w/a.go"},
		{"grep tool", "Grep", "/w/a.go"},
		{"mcp tool", "mcp__x__write", "/w/a.go"},
		{"notebook", "NotebookEdit", "/w/a.ipynb"},
		{"star", toolEdit, "/w/*.go"},
		{"question mark", toolEdit, "/w/a?.go"},
		{"bracket", toolEdit, "/w/[a].go"},
		{"brace", toolEdit, "/w/{a,b}.go"},
		{"comma", toolEdit, "/w/a,b.go"},
		{"paren", toolEdit, "/w/a(1).go"},
		{"trailing slash", toolEdit, "/w/internal/"},
		{"relative", toolEdit, "internal/a.go"},
	}
	for _, c := range cases {
		p := PermissionPrompt{Tool: c.tool, Path: c.path, Resolved: true}
		if ok, why := PermissionFloor(p, floorRoot); ok || why == "" {
			t.Errorf("%s: PermissionFloor(%+v) = %v, %q; want false with a reason", c.name, p, ok, why)
		}
	}
}

// Red when the floor lets a prompt through whose flags or root are wrong.
func TestPermissionFloorRefusesFlagsAndRoot(t *testing.T) {
	file := "/w/a.go"
	for name, p := range map[string]PermissionPrompt{
		"missing":      {Tool: toolEdit, Path: file, Resolved: true, Missing: true},
		"not resolved": {Tool: toolEdit, Path: file},
	} {
		if ok, _ := PermissionFloor(p, floorRoot); ok {
			t.Errorf("%s: floor lets %+v through", name, p)
		}
	}
	p := PermissionPrompt{Tool: toolEdit, Path: file, Resolved: true}
	for _, root := range []string{"", "w"} {
		if ok, _ := PermissionFloor(p, root); ok {
			t.Errorf("worktree %q lets a path through", root)
		}
	}
}

// Red when the floor refuses a plain file inside the worktree, or compares the path with a root
// spelled through another symlink: the caller passes the resolved root, and then it matches.
func TestPermissionFloorAllows(t *testing.T) {
	for _, c := range []floorCase{
		{"existing", toolEdit, "/w/internal/x.go"},
		{"new", toolWrite, "/w/internal/new/file.go"},
		{"read", toolRead, "/w/notes/a.md"},
		{"resolved root", toolEdit, "/var/home/me/wt/a.go"},
	} {
		root := floorRoot
		if c.name == "resolved root" {
			root = "/var/home/me/wt"
		}
		p := PermissionPrompt{Tool: c.tool, Path: c.path, Resolved: true}
		if ok, why := PermissionFloor(p, root); !ok || why != "" {
			t.Errorf("%s: PermissionFloor(%+v, %q) = %v, %q; want true", c.name, p, root, ok, why)
		}
	}
	// The same path against the unresolved spelling of the root is outside: fails closed.
	p := PermissionPrompt{Tool: toolEdit, Path: "/var/home/me/wt/a.go", Resolved: true}
	if ok, _ := PermissionFloor(p, "/home/me/wt"); ok {
		t.Error("a root spelled through another symlink matched")
	}
}
