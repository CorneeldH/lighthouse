package roborev

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/orderedjson"
	"github.com/CorneeldH/lighthouse/internal/park"
	"github.com/CorneeldH/lighthouse/internal/usage"
	"github.com/CorneeldH/lighthouse/internal/workflowguard"
)

// Budget is the Codex budget check: the exit code (6 means `fallback`) and the JSON on stdout of
// `codex-usage budget`.
type Budget func() (code int, stdout string)

// DefaultBudget asks usage.ReadBudget in-process. A panic is an unreadable budget, as a
// crashing subprocess was.
func DefaultBudget() Budget { return budgetFrom(usage.ReadCodexStrict) }

// budgetFrom is DefaultBudget with the Codex reading as a parameter.
func budgetFrom(read func(context.Context, time.Duration) (usage.CodexState, error)) Budget {
	return func() (code int, stdout string) {
		defer func() {
			if recover() != nil {
				code, stdout = 1, ""
			}
		}()
		outcome, code, _ := usage.ReadBudget(context.Background(), read)
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(outcome); err != nil {
			return 1, ""
		}
		return code, buf.String()
	}
}

// ClaudeAlarm reads the current Claude usage alarm: the alarm and whether one touches.
type ClaudeAlarm func() (usage.Alarm, bool)

// DefaultClaudeAlarm reads the usage meter files. When the paths cannot be resolved there is no
// alarm, as in the usage gate.
func DefaultClaudeAlarm() ClaudeAlarm {
	return func() (usage.Alarm, bool) {
		paths, err := usage.DefaultPaths()
		if err != nil {
			return usage.Alarm{}, false
		}
		return paths.CurrentAlarm(time.Now(), park.ControllerRun(os.Getenv))
	}
}

// reviewAgent picks the agent of the review: `codex`, `claude-code` (Codex budget says fallback,
// claude is on PATH, no Claude alarm touches and claude is logged in) or none, with the skip
// reason. Exactly one of the two results is not empty.
func reviewAgent(budget Budget, alarm ClaudeAlarm) (agent, reason string) {
	code, out := budget()
	unreadable := fmt.Sprintf("Codex-budget: onleesbaar - exit %d", code)
	var data map[string]any
	if json.Unmarshal([]byte(out), &data) != nil {
		return "", withAlarm(unreadable, alarm)
	}
	decision, okD := data["decision"]
	reasonV, okR := data["reason"]
	if !okD || !okR || (code != 0 && code != 6) {
		return "", withAlarm(unreadable, alarm)
	}
	if decision == "codex" && code == 0 {
		return agentCodex, ""
	}
	skip := fmt.Sprintf("Codex-budget: %s - %s", pyStr(decision), pyStr(reasonV))
	if decision != "fallback" || code != 6 {
		return "", withAlarm(skip, alarm)
	}
	if _, err := exec.LookPath("claude"); err != nil {
		return "", skip + "; geen claude op PATH"
	}
	if a, ok := alarm(); ok {
		return "", fmt.Sprintf("%s; Claude-alarm: %s %d%%", skip, a.Kind, a.Pct)
	}
	if why := claudeLoggedOut(); why != "" {
		return "", skip + "; " + why
	}
	return "claude-code", ""
}

// claudeAuthTimeout bounds `claude auth status`; it reads local state and answers in a second.
const claudeAuthTimeout = 30 * time.Second

// claudeLoggedOut asks `claude auth status` whether the claude that roborev would start can
// authenticate, and returns the skip reason when it cannot (exit not 0, or no answer in time).
// The gate runs in the same environment as that review, so the answer holds for it: in the run
// devcontainer Claude Code removes its OAuth token from the environment of its Bash tool, and a
// nested claude there has no login (#750).
func claudeLoggedOut() string {
	ctx, cancel := context.WithTimeout(context.Background(), claudeAuthTimeout)
	defer cancel()
	err := exec.CommandContext(ctx, "claude", "auth", "status").Run()
	if err == nil {
		return ""
	}
	if ctx.Err() != nil {
		return fmt.Sprintf("claude niet ingelogd (claude auth status: geen antwoord binnen %s)", claudeAuthTimeout)
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return fmt.Sprintf("claude niet ingelogd (claude auth status: exit %d)", exit.ExitCode())
	}
	return fmt.Sprintf("claude niet ingelogd (claude auth status: %v)", err)
}

// withAlarm names the Claude alarm in a skip reason when one touches.
func withAlarm(reason string, alarm ClaudeAlarm) string {
	if a, ok := alarm(); ok {
		return fmt.Sprintf("%s; Claude-alarm: %s %d%%", reason, a.Kind, a.Pct)
	}
	return reason
}

// settings are the config values the gate reads.
func settings(root string) (setting, defaultBranch string, securityPaths []string, err error) {
	cfg, err := config.Load(filepath.Join(root, "lighthouse.toml"))
	if err != nil {
		return "", "", nil, checkf("config: %v", err)
	}
	values := make([]any, 0, 3)
	for _, key := range []string{"review.roborev", "forge.default_branch", "review.security_paths"} {
		v, err := config.Lookup(cfg, key)
		if err != nil {
			return "", "", nil, checkf("config: %v", err)
		}
		values = append(values, v)
	}
	return pyStr(values[0]), pyStr(values[1]), anyStrings(values[2]), nil
}

// anyStrings is the strings of a config list value.
func anyStrings(v any) []string {
	var out []string
	list, _ := v.([]any)
	for _, item := range list {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func base(root string) (string, error) {
	_, branch, _, err := settings(root)
	if err != nil {
		return "", err
	}
	return git(root, true, "merge-base", "origin/"+branch, "HEAD")
}

// Gate prints (returns) the verdict the skill acts on: off, done, skip, classify or run. Every
// verdict except off carries `state` and `raw`, the absolute paths of <stem>.json and <stem>.md.
// A skip is written to the state file at once, so a restart repeats the reason instead of
// deciding again on a budget that may have moved.
func Gate(root string, budget Budget, alarm ClaudeAlarm) (*orderedjson.Object, error) {
	return gate(root, budget, alarm, false)
}

// GatePush is Gate for a branch whose workflow changes the workflow pusher pushes: it reviews the
// unpushed range (origin/<branch>..HEAD, or from the merge-base when the branch is not on origin,
// as workflow-push-gate measures it) without the code-line threshold, and reads and writes only
// the push record `push-<head>.json` (raw review `push-<head>.md`). Every other skip reason stays
// a skip, which the pusher counts red.
func GatePush(root string, budget Budget, alarm ClaudeAlarm) (*orderedjson.Object, error) {
	return gate(root, budget, alarm, true)
}

func gate(root string, budget Budget, alarm ClaudeAlarm, push bool) (*orderedjson.Object, error) {
	setting, defaultBranch, securityPaths, err := settings(root)
	if err != nil {
		return nil, err
	}
	out := orderedjson.NewObject()
	if setting != "local" {
		out.Set("verdict", "off")
		return out, nil
	}
	head, state, raw, err := gatePaths(root, push)
	if err != nil {
		return nil, err
	}
	// The skill redirects the review into `raw`: the directory must exist before roborev runs.
	if err := mkdir(filepath.Dir(state)); err != nil {
		return nil, err
	}
	withPaths := func(o *orderedjson.Object) *orderedjson.Object {
		o.Set("state", state)
		o.Set("raw", raw)
		return o
	}

	recorded, err := readState(state)
	if err != nil {
		return nil, err
	}
	if recorded != nil {
		return withPaths(recorded), nil
	}
	if isFile(raw) {
		out.Set("verdict", "classify")
		return withPaths(out), nil
	}

	head, start, err := gateStart(root, push, head, defaultBranch)
	if err != nil {
		return nil, err
	}
	numstat, err := git(root, false, "diff", "--numstat", "--no-renames", "-z", start, "HEAD")
	if err != nil {
		return nil, err
	}
	lines := CountCodeLines(numstat)
	rng := start + ".." + head

	agent, reason := gateReason(root, push, lines, budget, alarm)
	if reason != "" {
		skip := orderedjson.NewObject()
		skip.Set("range", rng)
		skip.Set("uitkomst", "skip")
		skip.Set("reden", reason)
		if err := writeState(state, skip); err != nil {
			return nil, err
		}
		out.Set("verdict", "skip")
		out.Set("reason", reason)
		return withPaths(out), nil
	}
	out.Set("verdict", "run")
	out.Set("range", rng)
	out.Set("lines", lines)
	if agent != "" {
		out.Set("agent", agent)
		types, security := securityDecision(agent, numstat, securityPaths)
		out.Set("review_types", types)
		out.Set("security", security)
	}
	return withPaths(out), nil
}

// agentCodex is the review agent that runs the security review.
const agentCodex = "codex"

// typesDefault is the review_types of a run without a security review.
const typesDefault = "default"

// typesSecurity is the review_types of a run with a security review.
const typesSecurity = "default,security"

// maxSecurityHits is how many sensitive paths the `security` field names before `+<n> meer`.
const maxSecurityHits = 3

// securityDecision is the review_types of the run and the one-line account of the security review:
// it runs when a sensitive path is touched and the agent is codex; claude-code is the budget
// fallback and runs the default review only.
func securityDecision(agent, numstat string, globs []string) (types, security string) {
	hits := SensitivePaths(numstat, globs)
	switch {
	case len(globs) == 0:
		return typesDefault, "niet gedraaid: geen gevoelige paden geconfigureerd"
	case len(hits) == 0:
		return typesDefault, "niet gedraaid: geen gevoelig pad geraakt"
	case agent != agentCodex:
		return typesDefault, "niet gedraaid: Codex-budget: fallback"
	}
	shown := hits[:min(len(hits), maxSecurityHits)]
	security = "draait: " + strings.Join(shown, ", ")
	if rest := len(hits) - len(shown); rest > 0 {
		security += fmt.Sprintf(" +%d meer", rest)
	}
	return typesSecurity, security
}

// gatePaths are the state file and raw review the gate uses, and head when the push gate needs
// it for the paths.
func gatePaths(root string, push bool) (head, state, raw string, err error) {
	if !push {
		state, raw, err = StatePaths(root)
		return "", state, raw, err
	}
	if head, err = git(root, true, "rev-parse", "HEAD"); err != nil {
		return "", "", "", err
	}
	state, raw, err = PushPaths(root, head)
	return head, state, raw, err
}

// gateStart is head and the start of the reviewed range: the unpushed range for the push gate,
// else the merge-base with the default branch.
func gateStart(root string, push bool, head, defaultBranch string) (string, string, error) {
	if push {
		start, err := pushBase(root, head, defaultBranch)
		return head, start, err
	}
	head, err := git(root, true, "rev-parse", "HEAD")
	if err != nil {
		return "", "", err
	}
	start, err := git(root, true, "merge-base", "origin/"+defaultBranch, "HEAD")
	return head, start, err
}

// gateReason is the agent to run, or the reason to skip: the first condition that holds.
func gateReason(root string, push bool, lines int, budget Budget, alarm ClaudeAlarm) (agent, reason string) {
	_, noRoborev := exec.LookPath("roborev")
	_, noCodex := exec.LookPath("codex")
	switch {
	case !isFile(filepath.Join(root, ".roborev.toml")):
		reason = "geen .roborev.toml"
	case noRoborev != nil || noCodex != nil:
		reason = "geen roborev of codex op PATH"
	case !push && lines < Threshold:
		reason = fmt.Sprintf("%d coderegels (drempel %d)", lines, Threshold)
	default:
		agent, reason = reviewAgent(budget, alarm)
	}
	return agent, reason
}

// pushBase is the start of the unpushed range of head, measured as workflow-push-gate does.
func pushBase(root, head, defaultBranch string) (string, error) {
	branch, err := git(root, true, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return "", err
	}
	if branch == "HEAD" {
		branch = ""
	}
	start, err := workflowguard.Base(func(args ...string) (string, error) { return git(root, true, args...) },
		head, branch, defaultBranch)
	if err != nil {
		return "", checkf("unpushed range: %v", err)
	}
	return start, nil
}
