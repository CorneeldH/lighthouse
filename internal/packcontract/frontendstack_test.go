package packcontract

import (
	"strings"
	"testing"
)

// frontend-stack: what lives only in the text of the skill (#1303). Name, paths, links and
// English are covered generically.

const frontendSkill = "node/skills/frontend-stack"

// Classification: fails when the stack table drops one of the chosen parts, so a new frontend
// is picked again from scratch.
func TestFrontendStackNamesTheStack(t *testing.T) {
	for variant, body := range variants(t, frontendSkill) {
		t.Run(variant, func(t *testing.T) {
			wantAll(t, sectionUntilNext(t, body, "## The stack"), "React", "TypeScript", "Vite",
				"TanStack Router", "TanStack Query", "shadcn/ui", "Tailwind", "pnpm", "Biome",
				"FastAPI", "OpenAPI")
		})
	}
}

// Classification: fails when the skill stops yielding to a stack that is already there, or
// loses its description trigger and exclusion, or its pointers to the UI and test skills.
func TestFrontendStackYieldsToTheExistingStack(t *testing.T) {
	for variant, body := range variants(t, frontendSkill) {
		t.Run(variant, func(t *testing.T) {
			wantAll(t, sectionUntilNext(t, body, "## Domain"), "the stack that is there wins",
				"Do not propose a conversion", "ui-standard", "lighthouse-test-standard")
			wantAll(t, frontmatter(t, body), "new frontend", "NOT for")
		})
	}
}

// kpiCommands returns the command cell of each KPI row, failing on a row without three cells
// or a command that is not in backticks.
func kpiCommands(t *testing.T, rows []string) []string {
	t.Helper()
	var cmds []string
	for _, row := range rows {
		cells := strings.Split(row, "|")
		if len(cells) < 4 {
			t.Fatalf("row without three cells: %q", row)
		}
		cmd := strings.TrimSpace(cells[2])
		if !strings.HasPrefix(cmd, "`") || !strings.HasSuffix(cmd, "`") {
			t.Errorf("command cell is not in backticks: %q", cmd)
		}
		cmds = append(cmds, cmd)
	}
	return cmds
}

// Classification: fails when a KPI row is not a command in backticks, when a row is added or
// lost without this test, or when the API-client row stops checking that openapi.json and
// src/client are tracked.
func TestFrontendStackKPIRowsAreCommands(t *testing.T) {
	for variant, body := range variants(t, frontendSkill) {
		t.Run(variant, func(t *testing.T) {
			rows := kpiRows(t, body)
			if len(rows) != 6 {
				t.Fatalf("want 6 KPI rows, got %d", len(rows))
			}
			cmds := kpiCommands(t, rows)
			if !strings.Contains(strings.Join(cmds, "\n"), "git ls-files --error-unmatch openapi.json src/client") {
				t.Error("no row checks that openapi.json and src/client are tracked")
			}
		})
	}
}
