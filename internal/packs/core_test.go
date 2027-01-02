package packs

import (
	"io/fs"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/pack"
)

func TestCorePack(t *testing.T) {
	core, err := fs.Sub(pack.Files, "core")
	if err != nil {
		t.Fatal(err)
	}
	p, err := Load(core, "core", "dev")
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	kinds := map[Kind]int{}
	for _, u := range p.Units {
		kinds[u.Kind]++
		if u.Kind == KindFile {
			files = append(files, u.Path)
		}
	}
	sort.Strings(files)
	want := []string{
		".agents/skills/lighthouse-architecture-scan/SKILL.md",
		".agents/skills/lighthouse-audit-agent-config/SKILL.md",
		".agents/skills/lighthouse-audit-worktrees/SKILL.md",
		".agents/skills/lighthouse-close-issue/SKILL.md",
		".agents/skills/lighthouse-fix-pr/SKILL.md",
		".agents/skills/lighthouse-forge/SKILL.md",
		".agents/skills/lighthouse-forge/github.md",
		".agents/skills/lighthouse-forge/gitlab.md",
		".agents/skills/lighthouse-gsd-map-codebase/SKILL.md",
		".agents/skills/lighthouse-issue-contradictions/SKILL.md",
		".agents/skills/lighthouse-map-planned/SKILL.md",
		".agents/skills/lighthouse-migrate-memory/SKILL.md",
		".agents/skills/lighthouse-place-instruction/SKILL.md",
		".agents/skills/lighthouse-reflect/SKILL.md",
		".agents/skills/lighthouse-review-plan/SKILL.md",
		".agents/skills/lighthouse-review-plan/findings.schema.json",
		".agents/skills/lighthouse-review-plan/reviewer-prompt.md",
		".agents/skills/lighthouse-review-plan/verification.schema.json",
		".agents/skills/lighthouse-review-plan/verifier-prompt.md",
		".agents/skills/lighthouse-review-spec/SKILL.md",
		".agents/skills/lighthouse-review-spec/findings.schema.json",
		".agents/skills/lighthouse-review-spec/reviewer-prompt.md",
		".agents/skills/lighthouse-review-spec/verification.schema.json",
		".agents/skills/lighthouse-review-spec/verifier-prompt.md",
		".agents/skills/lighthouse-route-issue/SKILL.md",
		".agents/skills/lighthouse-security-sweep/SKILL.md",
		".agents/skills/lighthouse-start-issue/SKILL.md",
		".agents/skills/lighthouse-test-standard/SKILL.md",
		".agents/skills/lighthouse-upgrade/SKILL.md",
		".agents/skills/lighthouse-write-handoff/SKILL.md",
		".agents/skills/lighthouse-write-issue/SKILL.md",
		".agents/skills/lighthouse-write-pr/SKILL.md",
		".claude/agents/lighthouse-gsd-codebase-mapper.md",
		".claude/agents/lighthouse-issue-impact-scout.md",
		".claude/hooks/lighthouse/blocking",
		".claude/hooks/lighthouse/run.sh",
		".claude/skills/lighthouse-architecture-scan/SKILL.md",
		".claude/skills/lighthouse-audit-agent-config/SKILL.md",
		".claude/skills/lighthouse-audit-worktrees/SKILL.md",
		".claude/skills/lighthouse-close-issue/SKILL.md",
		".claude/skills/lighthouse-fix-pr/SKILL.md",
		".claude/skills/lighthouse-forge/SKILL.md",
		".claude/skills/lighthouse-forge/github.md",
		".claude/skills/lighthouse-forge/gitlab.md",
		".claude/skills/lighthouse-gsd-map-codebase/SKILL.md",
		".claude/skills/lighthouse-issue-contradictions/SKILL.md",
		".claude/skills/lighthouse-map-planned/SKILL.md",
		".claude/skills/lighthouse-migrate-memory/SKILL.md",
		".claude/skills/lighthouse-place-instruction/SKILL.md",
		".claude/skills/lighthouse-reflect/SKILL.md",
		".claude/skills/lighthouse-review-plan/SKILL.md",
		".claude/skills/lighthouse-review-plan/findings.schema.json",
		".claude/skills/lighthouse-review-plan/reviewer-prompt.md",
		".claude/skills/lighthouse-review-plan/verification.schema.json",
		".claude/skills/lighthouse-review-plan/verifier-prompt.md",
		".claude/skills/lighthouse-review-spec/SKILL.md",
		".claude/skills/lighthouse-review-spec/findings.schema.json",
		".claude/skills/lighthouse-review-spec/reviewer-prompt.md",
		".claude/skills/lighthouse-review-spec/verification.schema.json",
		".claude/skills/lighthouse-review-spec/verifier-prompt.md",
		".claude/skills/lighthouse-route-issue/SKILL.md",
		".claude/skills/lighthouse-security-sweep/SKILL.md",
		".claude/skills/lighthouse-start-issue/SKILL.md",
		".claude/skills/lighthouse-test-standard/SKILL.md",
		".claude/skills/lighthouse-upgrade/SKILL.md",
		".claude/skills/lighthouse-write-handoff/SKILL.md",
		".claude/skills/lighthouse-write-issue/SKILL.md",
		".claude/skills/lighthouse-write-pr/SKILL.md",
		".github/pull_request_template.md",
		".github/workflows/lighthouse-architecture-check.yml",
		".github/workflows/lighthouse-dependency-review.yml",
		".github/workflows/lighthouse-secret-scan.yml",
		".github/workflows/lighthouse-sensitive-refs.yml",
		".github/workflows/lighthouse-unblock-dependents.yml",
		".github/workflows/lighthouse-vuln-scan.yml",
		".lighthouse/headings.toml",
		".lighthouse/scripts/secret-scan-block.sh",
	}
	if strings.Join(files, "\n") != strings.Join(want, "\n") {
		t.Fatalf("files:\n%s", strings.Join(files, "\n"))
	}
	if kinds[KindBlock] != 1 || kinds[KindHook] != 27 {
		t.Fatalf("kinds = %v", kinds)
	}
	var tools []string
	for _, r := range p.Requires {
		tools = append(tools, r.Tool)
	}
	if strings.Join(tools, ",") != "codex,gh,git,gitleaks,jq,roborev,superpowers" {
		t.Fatalf("tools = %v", tools)
	}
}

// TestLanguagePacks loads each language package from the binary and pins its units.
// Each package PR of M0 (c) adds its row.
func TestLanguagePacks(t *testing.T) {
	cases := []languagePackCase{
		{
			name: "expo",
			files: []string{
				".agents/skills/lighthouse-refresh-expo-lockfiles/SKILL.md",
				".claude/skills/lighthouse-refresh-expo-lockfiles/SKILL.md",
			},
			detect: true,
			tools:  "git,osv-scanner,superpowers",
		},
		{
			name: "go",
			files: []string{
				".agents/skills/lighthouse-go-standard/SKILL.md",
				".claude/hooks/lighthouse/go-complexity-gate.sh",
				".claude/hooks/lighthouse/go-imports-gate.sh",
				".claude/hooks/lighthouse/go-lint-gate.sh",
				".claude/hooks/lighthouse/gofmt-check.sh",
				".claude/skills/lighthouse-go-standard/SKILL.md",
				".github/workflows/lighthouse-go-complexity.yml",
			},
			detect: true,
			tools:  "git,go,gofmt,golangci-lint,jq,osv-scanner",
			blocks: 1,
			hooks:  4,
		},
		{
			name: "node",
			files: []string{
				".agents/skills/lighthouse-frontend-stack/SKILL.md",
				".claude/hooks/lighthouse/node-complexity-gate.sh",
				".claude/hooks/lighthouse/node-imports-gate.sh",
				".claude/skills/lighthouse-frontend-stack/SKILL.md",
				".github/workflows/lighthouse-node-complexity.yml",
			},
			detect: true,
			tools:  "git,node,npm,npx,osv-scanner",
			blocks: 1,
			hooks:  2,
		},
		{
			name: "python",
			files: []string{
				".agents/skills/lighthouse-python-standard/SKILL.md",
				".claude/hooks/lighthouse/python-imports-gate.sh",
				".claude/hooks/lighthouse/ruff-format-check.sh",
				".claude/hooks/lighthouse/ty-gate.sh",
				".claude/skills/lighthouse-python-standard/SKILL.md",
				".lighthouse/scripts/gate_python.py",
				".lighthouse/scripts/quality/__init__.py",
				".lighthouse/scripts/quality/baseline.py",
				".lighthouse/scripts/quality/diffcov.py",
				".lighthouse/scripts/quality/gitenv.py",
				".lighthouse/scripts/quality/prcov.py",
				".lighthouse/scripts/quality/prcov_issues.py",
				".lighthouse/scripts/quality/ratchet.py",
				".lighthouse/scripts/quality/repeated_strings.py",
				".lighthouse/scripts/ruff.toml",
			},
			detect:   true,
			tools:    "gh,jq,osv-scanner,python3,tomllib,uv",
			blocks:   1,
			hooks:    3,
			fragment: "test_gate",
		},
		{
			name: "shell",
			files: []string{
				".agents/skills/lighthouse-shell-standard/SKILL.md",
				".claude/hooks/lighthouse/shell-lint-check.sh",
				".claude/skills/lighthouse-shell-standard/SKILL.md",
				".lighthouse/scripts/lib/shellcheck-bin.sh",
				".lighthouse/scripts/shellcheck-repo.sh",
			},
			detect: true,
			tools:  "curl,git,jq,tar,xz",
			blocks: 0,
			hooks:  1,
		},
		{
			name: "powershell",
			files: []string{
				".claude/hooks/lighthouse/powershell-lint-check.sh",
				".lighthouse/scripts/psscriptanalyzer-repo.ps1",
			},
			detect: true,
			tools:  "PSScriptAnalyzer,git,jq,pwsh",
			blocks: 0,
			hooks:  1,
		},
	}
	for _, c := range cases {
		t.Run(c.name, c.check)
	}
}

// languagePackCase is what one language pack must hold after Load.
type languagePackCase struct {
	name     string
	files    []string
	detect   bool
	tools    string
	blocks   int
	hooks    int
	fragment string
}

func (c languagePackCase) check(t *testing.T) {
	t.Helper()
	sub, err := fs.Sub(pack.Files, c.name)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Load(sub, c.name, "dev")
	if err != nil {
		t.Fatal(err)
	}
	c.checkUnits(t, p)
	var tables []string
	for _, tb := range p.Config {
		tables = append(tables, tb.Name)
	}
	if strings.Join(tables, ",") != c.fragment {
		t.Fatalf("fragment tables = %v, want %q", tables, c.fragment)
	}
	if (p.Detect != nil) != c.detect {
		t.Fatalf("detect = %v, want %v", p.Detect, c.detect)
	}
	var tools []string
	for _, r := range p.Requires {
		tools = append(tools, r.Tool)
	}
	if strings.Join(tools, ",") != c.tools {
		t.Fatalf("tools = %v", tools)
	}
}

func (c languagePackCase) checkUnits(t *testing.T, p Pack) {
	t.Helper()
	var files []string
	kinds := map[Kind]int{}
	for _, u := range p.Units {
		kinds[u.Kind]++
		if u.Kind == KindFile {
			files = append(files, u.Path)
		}
	}
	if kinds[KindBlock] != c.blocks || kinds[KindHook] != c.hooks || kinds[KindPermission] != 0 {
		t.Fatalf("kinds = %v, want %d block(s) and %d hook(s)", kinds, c.blocks, c.hooks)
	}
	sort.Strings(files)
	if strings.Join(files, "\n") != strings.Join(c.files, "\n") {
		t.Fatalf("files:\n%s", strings.Join(files, "\n"))
	}
}

// TestReviewSkillsNameOwnFilesFromRepoRoot: a review skill names its own files
// (prompts, schemas) with the installed path from the repo root, never bare.
func TestReviewSkillsNameOwnFilesFromRepoRoot(t *testing.T) {
	names := regexp.MustCompile(`(reviewer-prompt\.md|verifier-prompt\.md|findings\.schema\.json|verification\.schema\.json)`)
	for _, skill := range []string{"review-plan", "review-spec"} {
		for variant, root := range map[string]string{"claude": ".claude", "agents": ".agents"} {
			path := "core/skills/" + skill + "/" + variant + "/SKILL.md"
			data, err := fs.ReadFile(pack.Files, path)
			if err != nil {
				t.Fatal(err)
			}
			text := string(data)
			prefix := root + "/skills/lighthouse-" + skill + "/"
			for _, m := range names.FindAllStringIndex(text, -1) {
				if m[0] < len(prefix) || text[m[0]-len(prefix):m[0]] != prefix {
					line := strings.Count(text[:m[0]], "\n") + 1
					t.Errorf("%s:%d names %q without %q", path, line, text[m[0]:m[1]], prefix)
				}
			}
		}
	}
}
