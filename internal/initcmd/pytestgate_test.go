package initcmd

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

// Each case is red when warnPytestGate misreads where pyproject.toml puts pytest: a warning for a
// pytest that `uv run` installs, or silence (or the wrong hint) for one it does not.
func TestWarnPytestGate(t *testing.T) {
	const gate = "uv run pytest -q"
	cases := []struct {
		name      string
		command   string
		pyproject string // "" means no pyproject.toml
		extra     map[string]string
		want      []string // substrings of the warning; nil means no output at all
	}{
		{name: "in project dependencies", command: gate,
			pyproject: "[project]\nname = \"x\"\ndependencies = [\"pytest>=8\"]\n"},
		{name: "in the dev group", command: gate,
			pyproject: "[project]\nname = \"x\"\n[dependency-groups]\ndev = [\"pytest>=8\"]\n"},
		{name: "in tool.uv dev-dependencies", command: gate,
			pyproject: "[project]\nname = \"x\"\n[tool.uv]\ndev-dependencies = [\"pytest\"]\n"},
		{name: "name normalised, extras and marker", command: gate,
			pyproject: "[project]\nname = \"x\"\n[dependency-groups]\ndev = [\"PyTest[toml] ; python_version >= '3.9'\"]\n"},
		{name: "group included by the dev group", command: gate,
			pyproject: "[project]\nname = \"x\"\n[dependency-groups]\ndev = [{include-group = \"test\"}]\ntest = [\"pytest\"]\n"},
		{name: "group made default", command: gate,
			pyproject: "[project]\nname = \"x\"\n[dependency-groups]\ntest = [\"pytest\"]\n[tool.uv]\ndefault-groups = [\"test\"]\n"},
		{name: "all groups default", command: gate,
			pyproject: "[project]\nname = \"x\"\n[dependency-groups]\ntest = [\"pytest\"]\n[tool.uv]\ndefault-groups = \"all\"\n"},
		{name: "gate inside a longer command", command: "make lint && uv run pytest -q tests/",
			pyproject: "[project]\nname = \"x\"\ndependencies = [\"requests\"]\n",
			want:      []string{"warning: lighthouse.toml: [test_gate] command runs `uv run pytest`", "does not declare pytest", "`uv add --dev pytest`", "`uv run --with pytest pytest -q`"}},
		{name: "a plugin brings pytest", command: gate,
			pyproject: "[project]\nname = \"x\"\n[dependency-groups]\ndev = [\"Pytest_Cov>=5\"]\n"},
		{name: "a name that only starts like pytest", command: gate,
			pyproject: "[project]\nname = \"x\"\n[dependency-groups]\ndev = [\"pytestify\"]\n",
			want:      []string{"does not declare pytest"}},
		{name: "dev group names the project with its test extra", command: gate,
			pyproject: "[project]\nname = \"My.Proj\"\n[project.optional-dependencies]\ntest = [\"pytest\"]\n[dependency-groups]\ndev = [\"my-proj[docs, test]\"]\n"},
		{name: "self reference without the extra that has pytest", command: gate,
			pyproject: "[project]\nname = \"myproj\"\n[project.optional-dependencies]\ntest = [\"pytest\"]\ndocs = [\"myproj[docs]\"]\n[dependency-groups]\ndev = [\"myproj[docs]\"]\n",
			want:      []string{"only in extra test"}},
		{name: "nox installs pytest", command: gate,
			pyproject: "[project]\nname = \"x\"\n",
			extra:     map[string]string{"noxfile.py": "import nox\n"},
			want:      []string{"does not declare pytest", "noxfile.py", "nox"}},
		{name: "tox installs pytest", command: gate,
			pyproject: "[project]\nname = \"x\"\n",
			extra:     map[string]string{"tox.ini": "[tox]\n"},
			want:      []string{"does not declare pytest", "tox.ini", "tox"}},
		{name: "default groups exclude dev", command: gate,
			pyproject: "[project]\nname = \"x\"\n[dependency-groups]\ndev = [\"pytest\"]\n[tool.uv]\ndefault-groups = []\n",
			want:      []string{"only in dependency group dev", "`uv run --group dev pytest -q`"}},
		{name: "only in a test group", command: gate,
			pyproject: "[project]\nname = \"x\"\n[dependency-groups]\ntest = [\"pytest\"]\n",
			want:      []string{"only in dependency group test", "`uv run --group test pytest -q`", "default-groups"}},
		{name: "only in an extra", command: gate,
			pyproject: "[project]\nname = \"x\"\n[project.optional-dependencies]\ntesting = [\"pytest\"]\n",
			want:      []string{"only in extra testing", "`uv run --extra testing pytest -q`"}},
		{name: "unreadable pyproject", command: gate,
			pyproject: "[project\n",
			want:      []string{"COULD NOT CHECK", "pyproject.toml"}},
		{name: "pytest brought by --with", command: "uv run --with pytest pytest -q",
			pyproject: "[project]\nname = \"x\"\n"},
		{name: "no uv run pytest", command: "go test ./...",
			pyproject: "[project]\nname = \"x\"\n"},
		{name: "a word that only ends in uv", command: "fluv run pytest -q",
			pyproject: "[project]\nname = \"x\"\n"},
		{name: "no pyproject", command: gate},
		{name: "uv workspace root", command: gate,
			pyproject: "[tool.uv.workspace]\nmembers = [\"packages/*\"]\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			if c.pyproject != "" {
				write(t, root, "pyproject.toml", c.pyproject)
			}
			for name, body := range c.extra {
				write(t, root, name, body)
			}
			var buf bytes.Buffer
			warnPytestGate(&buf, root, c.command)
			got := buf.String()
			if c.want == nil {
				if got != "" {
					t.Fatalf("want no output, got:\n%s", got)
				}
				return
			}
			if strings.Count(got, "\n") != 1 || !strings.HasSuffix(got, "\n") {
				t.Errorf("want one line, got:\n%s", got)
			}
			for _, w := range c.want {
				if !strings.Contains(got, w) {
					t.Errorf("missing %q in:\n%s", w, got)
				}
			}
		})
	}
}

// Red when init stops calling the check, or reads the command from somewhere other than the
// [test_gate] command it wrote: the Python pack writes `uv run pytest -q` into a repo whose
// pyproject.toml lacks pytest.
func TestInitWarnsPytestGateWithoutPytest(t *testing.T) {
	root := newRepo(t)
	write(t, root, "pyproject.toml", "[project]\nname = \"x\"\n")
	write(t, root, "noxfile.py", "import nox\n")
	r := run(t, root, "", all(yes, withPython))
	if r.code != 0 {
		t.Fatalf("rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	if !strings.Contains(r.err, "[test_gate] command runs `uv run pytest`") || strings.Contains(r.out, "uv run --with pytest") {
		t.Fatalf("want the warning on stderr only;\nstdout:\n%s\nstderr:\n%s", r.out, r.err)
	}
}

// Red when init warns for a repo whose dev group carries pytest.
func TestInitQuietPytestGateWithPytest(t *testing.T) {
	root := newRepo(t)
	write(t, root, "pyproject.toml", "[project]\nname = \"x\"\n[dependency-groups]\ndev = [\"pytest\"]\n")
	r := run(t, root, "", all(yes, withPython))
	if r.code != 0 || strings.Contains(r.err, "uv run pytest") {
		t.Fatalf("rc %d, unexpected warning:\n%s", r.code, r.err)
	}
}

// Red when init warns that the test gate fails at every commit while commit-test-gate is off: on
// light the gate never runs, so the warning is noise. The standard subtest shows the setup still
// triggers the warning where the gate runs.
func TestInitSkipsPytestGateWarningWhenGateOff(t *testing.T) {
	for _, c := range []struct {
		level string
		want  bool
	}{{"light", false}, {"standard", true}} {
		t.Run(c.level, func(t *testing.T) {
			root := newRepo(t)
			write(t, root, "pyproject.toml", "[project]\nname = \"x\"\n")
			write(t, root, "lighthouse.toml", "[test_gate]\ncommand = \"uv run pytest -q\"\n")
			r := run(t, root, "", func(o *Options) {
				o.Yes = true
				o.Packs = os.DirFS("../../pack")
				o.AddPacks = []string{"python"}
				o.Level = c.level
			})
			if r.code != 0 {
				t.Fatalf("rc %d\n%s\n%s", r.code, r.out, r.err)
			}
			if got := strings.Contains(r.err, "fails at every commit"); got != c.want {
				t.Fatalf("warning present = %v, want %v;\nstderr:\n%s", got, c.want, r.err)
			}
		})
	}
}
