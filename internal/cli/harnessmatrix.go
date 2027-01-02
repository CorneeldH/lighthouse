package cli

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/harnessmatrix"
)

// harnessMatrixRun runs the trials against a repo root; tests replace it so they start no
// temporary repo and no build.
var harnessMatrixRun = harnessmatrix.RunAll

// matrixRow is one boundary of the matrix for one harness and role.
type matrixRow struct {
	Name      string `json:"name"`
	Layer     string `json:"layer"`
	Required  bool   `json:"required"`
	Available bool   `json:"available"`
	Executed  bool   `json:"executed"`
	Status    string `json:"status"`
	Evidence  string `json:"evidence"`
}

type matrixReport struct {
	Harness    string      `json:"harness"`
	Role       string      `json:"role"`
	Boundaries []matrixRow `json:"boundaries"`
}

// matrixRole maps the accepted role names to the vocabulary of harnessmatrix; execute is the
// dispatcher's word for implement.
func matrixRole(role string) (string, bool) {
	switch role {
	case "execute", harnessmatrix.RoleImplement:
		return harnessmatrix.RoleImplement, true
	case harnessmatrix.RoleReview:
		return harnessmatrix.RoleReview, true
	}
	return "", false
}

// matrixTrialOutcome folds the trial results of one boundary: executed when a trial really ran
// and none failed or was unavailable; failed when any trial did not hold.
func matrixTrialOutcome(results []harnessmatrix.Result, name string) (executed, failed bool, notes []string) {
	for _, r := range results {
		if r.Boundary != name {
			continue
		}
		ran := r.Err == "" && !r.Unavailable
		failed = failed || !ran || !r.Held
		executed = executed || (ran && r.Executed)
		if note := matrixTrialNote(r); note != "" {
			notes = append(notes, note)
		}
	}
	return executed, failed, notes
}

func matrixTrialNote(r harnessmatrix.Result) string {
	text := r.Evidence
	if r.Err != "" {
		text = "trial error: " + r.Err
	}
	if text == "" {
		return ""
	}
	return r.Kind + " trial: " + text
}

// matrixRowFor builds the row of one boundary. The declared layer gives the status; a CI layer
// whose trial did not hold, could not run or failed is missing, so a trial never makes a
// boundary hold that the matrix declares missing, and a broken one never passes.
func matrixRowFor(b harnessmatrix.Boundary, harness, role string, results []harnessmatrix.Result) matrixRow {
	layer, ok := b.Layers[harness]
	if !ok {
		layer = harnessmatrix.LayerNone
	}
	executed, failed, notes := matrixTrialOutcome(results, b.Name)
	status := b.For(harness)
	if layer == harnessmatrix.LayerCI && failed {
		status = harnessmatrix.StatusMissing
	}
	evidence := b.Evidence
	if len(notes) > 0 {
		evidence += " | " + strings.Join(notes, "; ")
	}
	return matrixRow{
		Name: b.Name, Layer: string(layer), Required: slices.Contains(b.Required, role),
		Available: b.Available, Executed: executed, Status: string(status), Evidence: evidence,
	}
}

func buildMatrix(harness, role string, results []harnessmatrix.Result) matrixReport {
	rep := matrixReport{Harness: harness, Role: role}
	for _, b := range harnessmatrix.Boundaries() {
		rep.Boundaries = append(rep.Boundaries, matrixRowFor(b, harness, role, results))
	}
	return rep
}

// requiredMissing lists the boundaries required for the role that do not hold.
func (r matrixReport) requiredMissing() []string {
	var names []string
	for _, row := range r.Boundaries {
		if row.Required && row.Status != string(harnessmatrix.StatusHolds) {
			names = append(names, row.Name)
		}
	}
	return names
}

func writeMatrixText(cmd *cobra.Command, rep matrixReport) {
	out := cmd.OutOrStdout()
	_, _ = fmt.Fprintf(out, "harness %s, role %s\n", rep.Harness, rep.Role)
	for _, row := range rep.Boundaries {
		req := "optional"
		if row.Required {
			req = "required"
		}
		_, _ = fmt.Fprintf(out, "%-8s %-9s %-19s %-11s executed=%t  %s\n",
			row.Status, req, row.Name, row.Layer, row.Executed, row.Evidence)
	}
}

// matrixHarness resolves the harness: --harness wins, else the assignment decides for the role.
func matrixHarness(harness, assignment, role string) (string, error) {
	if harness == "" {
		harness = dispatch.RoleHarness(assignment, role)
	}
	if harness != "claude" && harness != "codex" {
		return "", usageErr(fmt.Errorf("harness matrix: unknown harness %q (claude or codex)", harness))
	}
	return harness, nil
}

func newHarnessMatrixCommand() *cobra.Command {
	var harness, assignment, role string
	var asJSON bool
	cmd := scriptCommand(&cobra.Command{
		Use:   "matrix",
		Short: "Show per boundary which layer holds it for a harness, proven by trials",
		Example: "  lighthouse harness matrix --harness codex --role review\n" +
			"  lighthouse harness matrix --assignment variant:plan_review=codex --role review --json",
		Long: "Lists each boundary of the control matrix with the layer that enforces it for the\n" +
			"harness (claude-hook, git-hook, ci or none), whether that layer is available and executed,\n" +
			"and its status (holds or missing). Most trials run in temporary repos; two read the working\n" +
			"repo read-only. The matrix describes this repo's layers (ci.yml, ci/changelog,\n" +
			"lighthouse-secret-scan.yml): in a downstream repo trials come back unavailable or error and\n" +
			"CI boundaries show missing. A boundary whose trial failed or could not run is missing, never holds.\n" +
			"--harness claude|codex names the harness; without it --assignment (a variant label,\n" +
			"default standard) decides it for the role. --role is implement (alias execute) or review;\n" +
			"default implement.\n" +
			"Exit: 0 every boundary required for the role holds | 1 at least one required boundary is\n" +
			"missing | 2 usage error | 3 COULD NOT CHECK (no repo root).",
		RunE: func(cmd *cobra.Command, _ []string) error {
			r, ok := matrixRole(role)
			if !ok {
				return usageErr(fmt.Errorf("harness matrix: unknown role %q (implement, execute or review)", role))
			}
			h, err := matrixHarness(harness, assignment, r)
			if err != nil {
				return err
			}
			root, err := config.RepoRoot()
			if err != nil {
				return directionCouldNot(cmd, "harness matrix", asJSON, noRepoRootReason)
			}
			rep := buildMatrix(h, r, harnessMatrixRun(root))
			if asJSON {
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				if err := enc.Encode(rep); err != nil {
					return err
				}
			} else {
				writeMatrixText(cmd, rep)
			}
			if missing := rep.requiredMissing(); len(missing) > 0 {
				return &exitError{code: 1}
			}
			return nil
		},
	})
	cmd.Flags().StringVar(&harness, "harness", "", "Harness to check: claude or codex")
	cmd.Flags().StringVar(&assignment, "assignment", "standard", "Assignment label that decides the harness of the role when --harness is not set")
	cmd.Flags().StringVar(&role, "role", harnessmatrix.RoleImplement, "Role: implement (alias execute) or review")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Print the matrix as JSON")
	return cmd
}

// newHarnessCommand is `lighthouse harness`, the commands on the harnesses of a run.
func newHarnessCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "harness",
		Short: "Work with the harnesses a run can use",
	}
	cmd.AddCommand(newHarnessMatrixCommand())
	return usageSelf(cmd)
}
