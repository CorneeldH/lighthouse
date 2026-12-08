package cli

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"
)

const architectureTOML = "[project]\nlanguage = \"en\"\n\n[paths]\narchitecture = \"docs/architecture\"\nareas = \"docs/areas\"\n"

// architectureRepo is directionRepo with a Go module, one package and one area, all staged.
func architectureRepo(t *testing.T, toml, areaDoc string) {
	t.Helper()
	directionRepo(t, map[string]string{
		"lighthouse.toml":             toml,
		"go.mod":                      "module example.com/fx\n\ngo 1.21\n",
		"a/a.go":                      "// Package a does A.\npackage a\n",
		"docs/areas/x.md":             "x\n",
		"docs/architecture/README.md": "# System\n",
		"docs/architecture/x.md":      areaDoc,
	})
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	if out, err := exec.Command("git", "add", "-A").CombinedOutput(); err != nil {
		t.Fatalf("git add: %v\n%s", err, out)
	}
}

const architectureArea = "---\narea: x\nsummary: X does things.\npackages: [a]\n---\n# X\n" +
	"\n## What it does\n\n## Main flows\n\n## Invariants\n\n## Where to start reading\n\n## Rejected approaches\n\n## Known pitfalls\n"

func runArchitecture(t *testing.T, sub string) (code int, out, errOut string) {
	t.Helper()
	var o, e bytes.Buffer
	root := NewRoot(strings.NewReader(""), &o, &e)
	root.SetArgs([]string{"architecture", sub})
	code = execute(root, &e)
	return code, o.String(), e.String()
}

const architectureOff = "architecture check: off: [paths] architecture is not set in lighthouse.toml\n"

// Classification: cli-output. Fails when an unset [paths] architecture stops giving the one off
// line on stderr with exit 0 and no stdout.
func TestArchitectureCheckOff(t *testing.T) {
	architectureRepo(t, "[project]\nlanguage = \"en\"\n", architectureArea)
	code, out, errOut := runArchitecture(t, "check")
	if code != 0 || out != "" || errOut != architectureOff {
		t.Errorf("code %d out %q err %q", code, out, errOut)
	}
}

// Classification: cli-output. Fails when generate output stops satisfying check (exit 0).
func TestArchitectureCheckClean(t *testing.T) {
	architectureRepo(t, architectureTOML, architectureArea)
	if code, out, errOut := runArchitecture(t, "generate"); code != 0 {
		t.Fatalf("generate: code %d out %q err %q", code, out, errOut)
	}
	if code, out, errOut := runArchitecture(t, "check"); code != 0 || out != "" {
		t.Errorf("code %d out %q err %q", code, out, errOut)
	}
}

// Classification: cli-output. Fails when a stale block stops giving exit 1 and path:line: on stdout.
func TestArchitectureCheckFinding(t *testing.T) {
	architectureRepo(t, architectureTOML, architectureArea)
	code, out, errOut := runArchitecture(t, "check")
	if code != 1 || !strings.HasPrefix(out, "docs/architecture/") {
		t.Errorf("code %d out %q err %q", code, out, errOut)
	}
}

// Classification: cli-output. Fails when unparsable front matter stops giving exit 2 with COULD NOT CHECK.
func TestArchitectureCheckCouldNot(t *testing.T) {
	architectureRepo(t, architectureTOML, "---\narea: [x\n---\n# X\n")
	code, out, errOut := runArchitecture(t, "check")
	if code != 2 || out != "" || !strings.Contains(errOut, "architecture check: COULD NOT CHECK") {
		t.Errorf("code %d out %q err %q", code, out, errOut)
	}
}

// Classification: cli-output. Fails when generate writes with [paths] architecture unset.
func TestArchitectureGenerateOff(t *testing.T) {
	architectureRepo(t, "[project]\nlanguage = \"en\"\n", architectureArea)
	code, out, errOut := runArchitecture(t, "generate")
	if code != 0 || out != "" || errOut != strings.Replace(architectureOff, "check", "generate", 1) {
		t.Errorf("code %d out %q err %q", code, out, errOut)
	}
	if b, err := os.ReadFile("docs/architecture/x.md"); err != nil || string(b) != architectureArea {
		t.Errorf("doc changed or unreadable: %v %q", err, b)
	}
}
