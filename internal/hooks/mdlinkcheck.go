package hooks

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/gitpath"
	"github.com/CorneeldH/lighthouse/internal/hook"
	"github.com/CorneeldH/lighthouse/internal/mdlinks"
)

func init() { hook.Register("md-link-check", mdLinkCheck) }

var mdLinkReasons = hook.Declare("md-link-check", "dead", "absolute")

var problemReasons = map[string]string{
	"dead":     "does not exist, resolved against the directory of the file",
	"absolute": "an absolute path is dead on the rendered site and as soon as the worktree is gone; use a relative path",
}

// cannotCheck blocks with COULD NOT CHECK on the first line: nothing was checked, and a silent
// pass would read as "all links are fine". detail, when set, is a paragraph of its own.
func cannotCheck(prefix, reason, detail string) hook.Result {
	s := prefix + "Linkcheck: COULD NOT CHECK — " + reason + "\n\n" +
		"This hook checks that markdown links are relative and exist.\n" +
		"Nothing was checked; that is not a green light.\n"
	if detail != "" {
		s += "\n" + detail + "\n"
	}
	return hook.CouldNotCheck(s)
}

// mdLinkCheck blocks (code 2) a written markdown file with a relative link that points nowhere or
// an absolute link, resolved against the root of the file's own git repository. A file outside
// every repository falls outside the check.
func mdLinkCheck(_ context.Context, _ string, _ string, p hook.Payload) hook.Result {
	git, err := exec.LookPath("git")
	if err != nil {
		return cannotCheck("", "missing tooling: git", "")
	}
	filePath, cwd, ok := linkTarget(p.Raw)
	if !ok {
		return cannotCheck("", "the payload is not valid JSON.", "")
	}
	if !strings.HasSuffix(filePath, ".md") && !strings.HasSuffix(filePath, ".markdown") {
		return hook.Result{}
	}

	abs, res, stop := resolveMarkdown(filePath, cwd)
	if stop {
		return res
	}
	root, res, stop := markdownRoot(git, abs)
	if stop {
		return res
	}

	// Proof that this path was reached: without it a green test does not show whether the hook
	// looked or stepped out early.
	trace := ""
	if os.Getenv("LIGHTHOUSE_LINKCHECK_TRACE") != "" {
		trace = "linkcheck: checking in " + root + "\n"
	}
	problems, err := mdlinks.FindProblems(abs, root)
	if err != nil {
		return cannotCheck(trace, "the link parser failed.", err.Error())
	}
	if len(problems) == 0 {
		return hook.Result{Stderr: trace}
	}
	return blockProblems(trace, abs, problems)
}

// resolveMarkdown makes filePath absolute against cwd (the working directory when cwd is empty)
// and canonical. stop is true when the check ends here with res: a file that is no regular file
// falls outside the check, a path that cannot be resolved is COULD NOT CHECK.
func resolveMarkdown(filePath, cwd string) (abs string, res hook.Result, stop bool) {
	abs = filePath
	if !filepath.IsAbs(abs) {
		base := cwd
		if base == "" {
			var err error
			if base, err = os.Getwd(); err != nil {
				return "", cannotCheck("", "cannot resolve '"+filePath+"'.", err.Error()), true
			}
		}
		abs = base + string(filepath.Separator) + filePath
	}
	if fi, err := os.Stat(abs); err != nil || !fi.Mode().IsRegular() {
		return "", hook.Result{}, true
	}
	canon, err := filepath.EvalSymlinks(abs)
	if err == nil {
		canon, err = filepath.Abs(canon)
	}
	if err != nil {
		return "", cannotCheck("", "cannot resolve '"+abs+"'.", err.Error()), true
	}
	return canon, hook.Result{}, false
}

// markdownRoot is the root of the git repository that holds abs. stop is true when the check ends
// here with res: "not a git repository" is a real outcome and stays silent; any other git
// failure is not. LC_ALL=C: git translates the text matched here.
func markdownRoot(git, abs string) (root string, res hook.Result, stop bool) {
	dir := filepath.Dir(abs)
	cmd := exec.Command(git, "-C", dir, "rev-parse", "--show-toplevel")
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	runErr := cmd.Run()
	root = strings.TrimRight(out.String(), "\n")
	if runErr != nil {
		if strings.Contains(root, "not a git repository") {
			return "", hook.Result{}, true
		}
		if root == "" {
			root = runErr.Error()
		}
		return "", cannotCheck("", "git could not read '"+dir+"'.", root), true
	}
	root = gitpath.Native(root)
	if root == "" {
		return "", cannotCheck("", "git gave no repository root for '"+dir+"'.", ""), true
	}
	return root, hook.Result{}, false
}

// blockProblems is the block for the problems found in abs, each with its reason and tag.
func blockProblems(trace, abs string, problems []mdlinks.Problem) hook.Result {
	var b strings.Builder
	b.WriteString(trace + "Linkcheck: markdown link(s) that are not relative-and-existing.\n\n")
	var used []hook.Reason
	for _, pr := range problems {
		reason, ok := problemReasons[pr.Kind]
		if !ok {
			reason = "unknown kind of problem"
		}
		tag := ""
		if i := slices.IndexFunc(mdLinkReasons, func(r hook.Reason) bool { return r.ID == pr.Kind }); i >= 0 {
			used = append(used, mdLinkReasons[i])
			tag = mdLinkReasons[i].Tag() + " "
		}
		b.WriteString("  " + tag + pr.Target + " — " + reason + "\n")
	}
	b.WriteString("In: " + abs + "\n")
	return hook.BlockTagged(b.String()+mdLinkNext, used...)
}

// linkTarget reads .tool_input.file_path and .cwd from the payload, as `jq -r '... // empty'`
// did: an empty payload or null has neither, and false is false only when the JSON cannot be
// read or a step on the way is no object.
func linkTarget(raw []byte) (filePath, cwd string, ok bool) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return "", "", true
	}
	var payload any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return "", "", false
	}
	if payload == nil {
		return "", "", true
	}
	data, isMap := payload.(map[string]any)
	if !isMap {
		return "", "", false
	}
	cwd, _ = data["cwd"].(string)
	switch input := data["tool_input"].(type) {
	case nil:
		return "", cwd, true
	case map[string]any:
		filePath, _ = input["file_path"].(string)
		return filePath, cwd, true
	}
	return "", "", false
}

// mdLinkNext is the closing paragraph of a refused markdown link.
const mdLinkNext = "\nNext: fix or remove each link above, then write the file again.\n"
