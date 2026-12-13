package hooks

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/gitinvocations"
	"github.com/CorneeldH/lighthouse/internal/gitpath"
	"github.com/CorneeldH/lighthouse/internal/hook"
	"github.com/CorneeldH/lighthouse/internal/workflowguard"
)

const pushGatePrefix = "Workflow-push gate: "

// reasonWorkflowPath is the block of a push whose range touches the workflow directory.
var reasonWorkflowPath = hook.Declare("workflow-push-gate", "workflow-path")[0]

// pushValueOptions are the `git push` options whose value is the next word.
var pushValueOptions = map[string]bool{"-o": true, "--push-option": true, "--repo": true, "--receive-pack": true, "--exec": true}

// pushManyOptions push refs the gate cannot list from the command: it does not guess them.
var pushManyOptions = map[string]bool{"--all": true, "--branches": true, "--mirror": true, "--tags": true, "--follow-tags": true}

// readOnlyGit are the git subcommands that move neither HEAD nor a ref, so a push after them in
// the same command is still measured right. `add` stages only; a later commit is what moves.
var readOnlyGit = map[string]bool{
	"status": true, "log": true, "diff": true, "show": true, "fetch": true, "rev-parse": true,
	"ls-files": true, "ls-remote": true, "ls-tree": true, "cat-file": true, "describe": true,
	"blame": true, "grep": true, "shortlog": true, "merge-base": true, "for-each-ref": true,
	"show-ref": true, "rev-list": true, "diff-tree": true, "diff-index": true, "diff-files": true,
	"add": true, "push": true, "help": true, "version": true,
}

// WorkflowPushGate blocks, only in a controller run, a `git push` whose range touches
// .github/workflows/: the workflow pusher pushes that, after V2b and a handoff with
// `next: push-workflows`. The range is origin/<branch>..<tip>, or from the merge-base with
// origin/<default branch> when the branch is not on origin. It reads `git -C <path>`, a
// preceding `cd`, refspecs and shell wrappers. What it cannot measure blocks with COULD NOT
// CHECK: a push after a git step in the same command that may move HEAD or a ref (the hook runs
// before the whole command), a push without refspec under a configured push refspec or
// push.default=matching. Outside a controller run it does nothing.
//
// It stops mistakes, not evasion, which is a declared non-goal: a git alias, `eval git push`,
// `G=git; $G push`, a script that pushes, or a locally rewritten refs/remotes/origin/<branch> (which
// shrinks the range) get past it. GitHub's own check on the token stays the barrier there.
func WorkflowPushGate(ctx context.Context, _, _ string, p hook.Payload) hook.Result {
	if !uuidShape.MatchString(os.Getenv("LIGHTHOUSE_CONTROLLER_RUN")) {
		return hook.Result{}
	}
	command, cwd, ok := readGatePayload(p.Raw)
	if !ok {
		return pushUncheckable("the payload is not valid JSON, so the command is unknown.")
	}
	if !strings.Contains(command, "git") || !strings.Contains(command, "push") {
		return hook.Result{}
	}
	if _, err := exec.LookPath("git"); err != nil {
		return pushUncheckable("missing tooling: git.")
	}
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	steps, err := gitinvocations.Walk(command, cwd)
	if errors.Is(err, gitinvocations.ErrUnparseable) {
		return pushUncheckable("the command cannot be parsed (open quote).")
	}
	if err != nil {
		return pushUncheckable("the command parser failed: " + err.Error())
	}
	walk := pushWalk{}
	for _, step := range steps {
		if res, stop := walk.step(ctx, step); stop {
			return res
		}
	}
	return hook.Result{}
}

// pushWalk is the state while the gate goes over the steps of one command: the default branch,
// read once at the first push, and the first git subcommand that may move HEAD or a ref.
type pushWalk struct{ defaultBr, moved string }

// step judges one step; stop is true when it ends the gate with res.
func (w *pushWalk) step(ctx context.Context, step gitinvocations.Step) (hook.Result, bool) {
	if gitinvocations.Basename(step.Words[step.Idx]) != "git" {
		return hook.Result{}, false
	}
	target, known, raw, _, idx := gitinvocations.GitTarget(step)
	if idx >= len(step.Words) {
		return hook.Result{}, false
	}
	if action := step.Words[idx]; action != "push" {
		if !readOnlyGit[action] && w.moved == "" {
			w.moved = action
		}
		return hook.Result{}, false
	}
	if w.moved != "" {
		return pushUncheckable("'git " + w.moved + "' earlier in this command may move HEAD or a ref after the " +
			"hook measured the range: run the push as its own command."), true
	}
	if !known {
		return pushUncheckable("the path '" + raw + "' of this push cannot be resolved."), true
	}
	if w.defaultBr == "" {
		branch, errText, ok := defaultBranch()
		if !ok {
			return pushUncheckable("the default branch could not be read: " + errText), true
		}
		w.defaultBr = branch
	}
	return checkPush(ctx, target, step.Words[idx+1:], step.Literal[idx+1:], w.defaultBr)
}

// pushSpec is one ref a push sends: the local source and the branch on origin it lands on ("" when
// the destination is no branch).
type pushSpec struct{ src, dest string }

// checkPush judges one push run in dir; stop is true when it blocks.
func checkPush(ctx context.Context, dir string, args []string, literal []bool, defaultBr string) (hook.Result, bool) {
	existing, ok := gitinvocations.ExistingAncestor(dir)
	if !ok {
		return hook.Result{}, false
	}
	dir = existing
	root, res, stop := pushRoot(ctx, dir)
	if stop {
		return res, true
	}
	if root == "" {
		return hook.Result{}, false
	}
	specs, configured, why := pushSpecs(args, literal)
	if why != "" {
		return pushUncheckable(why), true
	}
	git := func(a ...string) (string, error) {
		out, msg, err := runGit(ctx, root, true, a...)
		if err != nil {
			return "", errors.New(orNoMessage(msg))
		}
		return out, nil
	}
	if configured {
		if why := configuredPush(ctx, root); why != "" {
			return pushUncheckable(why), true
		}
	}
	for _, s := range specs {
		if s.src == "" {
			continue // a deletion pushes no commits
		}
		if res, stop := checkSpec(git, root, s, defaultBr); stop {
			return res, true
		}
	}
	return hook.Result{}, false
}

// pushRoot is the git root of dir. root is "" with no stop when dir is no repository: the push
// falls outside the gate. stop is true when git cannot say.
func pushRoot(ctx context.Context, dir string) (root string, res hook.Result, stop bool) {
	root, gitMessage, err := runGit(ctx, dir, true, "rev-parse", "--show-toplevel")
	root = gitpath.Native(root)
	if err != nil || root == "" {
		if containsAny(gitMessage, notARepo) {
			return "", hook.Result{}, false
		}
		return "", pushUncheckable("git could not read '" + dir + "': " + orNoMessage(gitMessage) + "."), true
	}
	return root, hook.Result{}, false
}

// checkSpec measures the range of one ref a push sends; stop is true when it blocks.
func checkSpec(git func(...string) (string, error), root string, s pushSpec, defaultBr string) (hook.Result, bool) {
	if s.src == "HEAD" && s.dest == "HEAD" {
		current, err := git("symbolic-ref", "--quiet", "--short", "HEAD")
		if err != nil {
			return pushUncheckable("HEAD in '" + root + "' is on no branch, so the destination is unknown."), true
		}
		s.dest = current
	}
	tip, err := git("rev-parse", "--verify", "--quiet", "--end-of-options", s.src+"^{commit}")
	if err != nil || tip == "" {
		return pushUncheckable("'" + s.src + "' is no commit in '" + root + "'."), true
	}
	rng, paths, err := workflowguard.Check(git, tip, s.dest, defaultBr)
	if err != nil {
		return pushUncheckable(err.Error()), true
	}
	if len(paths) > 0 {
		return hook.Block(reasonWorkflowPath, pushGatePrefix+"blocked — "+workflowguard.Refusal(rng, paths)+workflowPushNext), true
	}
	return hook.Result{}, false
}

// configuredPush is why a push without refspec cannot be measured in root: a configured
// remote.<name>.push refspec or push.default=matching sends refs the command does not name.
// "" when neither is set.
func configuredPush(ctx context.Context, root string) string {
	// Exit 1 with no output is "not set"; a git that breaks says something on stderr.
	refspecs, msg, err := runGit(ctx, root, true, "config", "--get-regexp", `^remote\..*\.push$`)
	if err != nil && msg != "" {
		return "the push configuration cannot be read: " + msg
	}
	if refspecs != "" {
		return "a configured push refspec (" + strings.Fields(refspecs)[0] + ") decides what this push sends: name the refspec."
	}
	mode, msg, err := runGit(ctx, root, true, "config", "--get", "push.default")
	if err != nil && msg != "" {
		return "the push configuration cannot be read: " + msg
	}
	if mode == "matching" {
		return "push.default=matching pushes every matching branch: name the refspec."
	}
	return ""
}

// pushSpecs are the refs the push arguments send. why is set when they cannot be known: a
// non-literal refspec, or an option that pushes refs the command does not name. A push of
// deletions only gives no specs. configured is true without a refspec: then the configuration
// decides, and the spec is the current branch.
func pushSpecs(args []string, literal []bool) (specs []pushSpec, configured bool, why string) {
	positional, stop, why := pushPositionals(args, literal)
	if why != "" || stop {
		return nil, false, why
	}
	if len(positional) <= 1 {
		return []pushSpec{{"HEAD", "HEAD"}}, true, ""
	}
	return refSpecs(positional[1:]), false, ""
}

// pushPositionals are the words of a push that are no option: the remote, then the refspecs.
// stop is true when the arguments need no further reading: a deletion. why is set when the refs
// cannot be known.
func pushPositionals(args []string, literal []bool) (positional []string, stop bool, why string) {
	options := true
	for k := 0; k < len(args); k++ {
		arg := args[k]
		// The lexer keeps a redirection operator as a word of its own and splits the file
		// descriptor off as a digit word in front of it (`2>&1` is "2", ">"; a `&>` or `>&N`
		// target lands in a later segment). Neither the operator, its target nor the descriptor
		// is an argument of the push.
		if isRedirectOp(arg) {
			k++ // the target word, if this segment has one
			continue
		}
		if isDigits(arg) && k+1 < len(args) && isRedirectOp(args[k+1]) {
			continue
		}
		if options && arg == "--" {
			options = false
			continue
		}
		if options && strings.HasPrefix(arg, "-") && arg != "-" {
			name, _, inline := strings.Cut(arg, "=")
			switch {
			case pushManyOptions[name]:
				return nil, false, "'" + arg + "' pushes refs this command does not name."
			case name == "--delete" || name == "-d":
				return nil, true, ""
			case pushValueOptions[name] && !inline:
				k++
			}
			continue
		}
		// The first positional word is the remote: where it points does not change the range.
		if len(positional) > 0 && !literal[k] {
			return nil, false, "the refspec '" + arg + "' is not literal."
		}
		positional = append(positional, arg)
	}
	return positional, false, ""
}

// refSpecs turns the refspec words of a push into the source and destination branch of each.
func refSpecs(refs []string) []pushSpec {
	var specs []pushSpec
	for _, ref := range refs {
		ref = strings.TrimPrefix(ref, "+")
		src, dest, colon := strings.Cut(ref, ":")
		if !colon {
			dest = src
		}
		if src == "@" {
			src = "HEAD"
		}
		dest = strings.TrimPrefix(dest, "refs/heads/")
		if strings.HasPrefix(dest, "refs/") {
			dest = "" // a tag or another namespace: no branch on origin to start from
		}
		specs = append(specs, pushSpec{src, dest})
	}
	return specs
}

func pushUncheckable(reason string) hook.Result {
	return hook.CouldNotCheck(pushGatePrefix + workflowguard.Uncheckable(reason))
}

// isRedirectOp reports whether a lexed word is a redirection operator: a run of `<` and `>`.
func isRedirectOp(w string) bool {
	return w != "" && strings.Trim(w, "<>") == ""
}

// isDigits reports whether w is only digits, the file descriptor in front of a redirection.
func isDigits(w string) bool {
	return w != "" && strings.Trim(w, "0123456789") == ""
}

// workflowPushNext is the closing paragraph of a refused workflow push.
const workflowPushNext = "\nNext: leave the .github/workflows/ change out of this push; the workflow pusher pushes it (next: push-workflows).\n"
