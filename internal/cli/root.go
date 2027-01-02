// Package cli defines the lighthouse command line.
package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/forgecache"
	"github.com/CorneeldH/lighthouse/internal/review"
	"github.com/CorneeldH/lighthouse/internal/roborev"
	"github.com/CorneeldH/lighthouse/internal/usage"
	"github.com/CorneeldH/lighthouse/internal/version"
	"github.com/CorneeldH/lighthouse/internal/web"
)

func init() {
	// Every command, in the process or in a test, closes the forge cache it opened: Windows
	// cannot delete forge-cache.db (a TempDir) while it is open.
	cobra.OnFinalize(forgecache.CloseAll)
}

// Execute runs the command line on the process streams and returns the exit code.
func Execute() int {
	return execute(NewRoot(os.Stdin, os.Stdout, os.Stderr), os.Stderr)
}

// exitError makes execute return code; a nil or errSilent err prints nothing.
type exitError struct {
	code int
	err  error
}

func (e *exitError) Error() string {
	if e.err == nil {
		return ""
	}
	return e.err.Error()
}

func (e *exitError) Unwrap() error { return e.err }

// execute runs root and returns the exit code: the code of an exitError, else 1.
// An error that is nil or wraps errSilent is not printed; any other goes to errOut.
func execute(root *cobra.Command, errOut io.Writer) int {
	err := root.Execute()
	if err == nil {
		return 0
	}
	code := 1
	var ee *exitError
	if errors.As(err, &ee) {
		code = ee.code
		if ee.err == nil {
			return code
		}
	}
	if !errors.Is(err, errSilent) {
		_, _ = fmt.Fprintf(errOut, "lighthouse: %v\n", err)
	}
	return code
}

// inspectUI is the source of the embedded UI's status for the root; tests replace it so they do
// not depend on a ui-build.json in a local build.
var inspectUI = web.Inspect

// NewRoot builds the root command with its subcommands.
func NewRoot(in io.Reader, out, errOut io.Writer) *cobra.Command {
	root := &cobra.Command{
		Use:           "lighthouse",
		Short:         "Install the lighthouse packages and run the lighthouse server",
		SilenceUsage:  true,
		SilenceErrors: true,
		Version:       version.String(),
	}
	root.SetVersionTemplate("lighthouse {{.Version}}\n")
	root.SetIn(in)
	root.SetOut(out)
	root.SetErr(errOut)
	root.AddCommand(newInitCommand())
	root.AddCommand(newUninstallCommand())
	root.AddCommand(newConfigCommand())
	root.AddCommand(newLevelCommand())
	root.AddCommand(newCoconutAuditCommand())
	root.AddCommand(newSteerCommand())
	root.AddCommand(newHeadingsCommand())
	root.AddCommand(newMeasureStartIssueKPICommand())
	root.AddCommand(newMeasureFixPRKPICommand())
	root.AddCommand(newRedCauseCommand(defaultForgeEnv()))
	root.AddCommand(newProtocolCommand())
	root.AddCommand(newHookCommand())
	root.AddCommand(newUsageCommand())
	root.AddCommand(newCodexUsageCommand(usage.ReadCodexStrict))
	root.AddCommand(newReviewRunCommand(usage.ReadCodexStrict))
	root.AddCommand(newRoborevGateCommand(roborev.DefaultBudget(), roborev.DefaultClaudeAlarm()))
	root.AddCommand(newRoborevCommentCommand())
	root.AddCommand(newPlanReviewRecordCommand(review.DefaultDeps()))
	root.AddCommand(newReviewIndexCommand())
	root.AddCommand(newCompareReviewersCommand())
	root.AddCommand(newReviewPairCommand(review.DefaultPairDeps()))
	root.AddCommand(newServeCommand())
	root.AddCommand(newTickCommand())
	root.AddCommand(newPushWorkflowsCommand())
	root.AddCommand(newGatherCommand())
	root.AddCommand(newRunCommand())
	root.AddCommand(newTriageCommand(defaultTriageEnv))
	root.AddCommand(newPauseCommand())
	root.AddCommand(newScheduledCommand(defaultScheduledEnv()))
	root.AddCommand(newRunsCommand(defaultRunsEnv()), newCleanupCommand(defaultRunsEnv()))
	root.AddCommand(newBrakeCommand(defaultBrakeEnv()))
	root.AddCommand(newQuestionsCommand(defaultOverviewEnv()))
	root.AddCommand(newReturnedCommand(defaultOverviewEnv()))
	root.AddCommand(newInboxCommand(defaultOverviewEnv()))
	root.AddCommand(newContradictionsCommand(defaultOverviewEnv()))
	root.AddCommand(newPrioritiesCommand(defaultPrioritiesEnv()))
	root.AddCommand(newBacklogCommand(defaultBacklogEnv()))
	root.AddCommand(newGateCommand())
	root.AddCommand(newImportsCommand())
	root.AddCommand(newComplexityCommand())
	root.AddCommand(newLintCommand())
	root.AddCommand(newAskCommand(defaultAskEnv()))
	root.AddCommand(newHandleReturnCommand(defaultHandleReturnEnv()))
	root.AddCommand(newSelfUpdateCommand())
	root.AddCommand(newChannelCommand())
	root.AddCommand(newReleasesCommand())
	root.AddCommand(newTurnRootsCommand())
	root.AddCommand(newPrBodyGateCommand())
	root.AddCommand(newEvidenceCommand())
	root.AddCommand(newForgeCommand())
	root.AddCommand(newPinsCommand(defaultPinsEnv, laneEnvFrom(os.Getenv, "")))
	root.AddCommand(newBoardStartCommand())
	root.AddCommand(newRouteMarkCommand())
	root.AddCommand(newStateCommand())
	root.AddCommand(newLabelsCommand())
	root.AddCommand(newUnblockDependentsCommand())
	root.AddCommand(newPostArtefactCommand(defaultPostArtefactEnv()))
	root.AddCommand(newWorktreeAuditCommand(defaultWorktreeAuditEnv()))
	root.AddCommand(newReportCommand(defaultReportEnv()))
	root.AddCommand(newMeasureRecoveryCommand(defaultMeasureRecoveryEnv()))
	root.AddCommand(newDesignMetricsCommand(defaultDesignMetricsEnv()))
	root.AddCommand(newTelemetryCommand(defaultCollectEnv()))
	root.AddCommand(newHubCommand(defaultCollectEnv()))
	root.AddCommand(newTrajectoryCommand(defaultTrajectoryEnv()))
	root.AddCommand(newCheckInstructionsCommand())
	root.AddCommand(newDirectionCommand())
	root.AddCommand(newArchitectureCommand())
	root.AddCommand(newMapCommand())
	root.AddCommand(newCheckHooksCommand())
	root.AddCommand(newAgentAuditCommand())
	root.AddCommand(newCheckpointScanCommand())
	root.AddCommand(newSecretScanCommand())
	root.AddCommand(newVulnScanCommand())
	root.AddCommand(newSensitiveRefsCommand())
	root.AddCommand(newMemoryCommand())
	root.AddCommand(newHistoryCommand(defaultHistoryEnv()))
	root.AddCommand(newVersionCommand(inspectUI))
	keepShortInLong(root)
	return root
}

// keepShortInLong puts the Short text before a Long that is only an Exit: line: cobra prints Long
// instead of Short in --help, so the description would be lost.
func keepShortInLong(cmd *cobra.Command) {
	if strings.HasPrefix(cmd.Long, "Exit:") && cmd.Short != "" {
		cmd.Long = cmd.Short + "\n\n" + cmd.Long
	}
	for _, c := range cmd.Commands() {
		keepShortInLong(c)
	}
}
