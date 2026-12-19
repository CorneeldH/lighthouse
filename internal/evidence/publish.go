package evidence

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/prbody"
)

const (
	// evidenceBranchRef is the screenshot branch on origin.
	evidenceBranchRef = "refs/heads/lighthouse-evidence"
	// publishRefPrefix holds the fetched origin tip of one publish, under a ref of its own so that
	// parallel publishes in one clone never contend for a lock on the remote-tracking ref.
	publishRefPrefix = "refs/lighthouse-publish/"
	// maxPushAttempts bounds the pushes of one publish; only a moved origin tip earns another.
	maxPushAttempts = 3
	// mtimeSlack is the file-system timestamp resolution a fresh PNG may lag the start time by.
	mtimeSlack = 2 * time.Second
	// gitlabHost is the GitLab host of a repo without forge.host, as prbody reads the link.
	gitlabHost = "gitlab.com"
)

// failure is why publish stopped: code 1 refuses (nothing published), code 3 could not check.
type failure struct {
	code int
	msg  string
}

func refuse(format string, args ...any) *failure {
	return &failure{code: 1, msg: fmt.Sprintf(format, args...)}
}

// Publish is `evidence publish`: it runs the UI command of the Command cell in cwd, and only when
// it exits 0 and wrote png (and no other PNG next to it) during that run it commits png to
// origin's lighthouse-evidence branch, without touching the work tree or the current branch, and
// prints the image link on stdout. Exit 1 refuses with the reason on stderr and publishes
// nothing; exit 3 is COULD NOT CHECK when the configuration cannot be read.
func Publish(png string, issue int, command, cwd string, stdout, stderr io.Writer) int {
	link, f := publish(png, issue, command, cwd)
	if f != nil {
		_, _ = fmt.Fprintln(stderr, f.msg)
		return f.code
	}
	_, _ = fmt.Fprintln(stdout, link)
	return 0
}

func publish(png string, issue int, command, cwd string) (string, *failure) {
	cwd, err := filepath.Abs(cwd)
	if err != nil {
		return "", refuse("cannot resolve the working directory: %v", err)
	}
	if !filepath.IsAbs(png) {
		png = filepath.Join(cwd, png)
	}
	repo, ui, f := publishConfig()
	if f != nil {
		return "", f
	}
	argv, f := publishArgv(png, issue, command, ui)
	if f != nil {
		return "", f
	}
	if f := runForShot(argv, cwd, png); f != nil {
		return "", f
	}
	sha, path, f := commitAndPush(cwd, issue, png, strings.TrimSpace(command))
	if f != nil {
		return "", f
	}
	return imageLink(repo, sha, path), nil
}

// publishConfig reads the forge repo and the UI form; an unreadable configuration is exit 3.
func publishConfig() (prbody.Repo, *uiConfig, *failure) {
	couldNot := func(err error) *failure { return &failure{code: 3, msg: "COULD NOT CHECK: " + err.Error()} }
	path, err := config.Path()
	if err != nil {
		return prbody.Repo{}, nil, couldNot(err)
	}
	c, err := config.Load(path)
	if err != nil {
		return prbody.Repo{}, nil, couldNot(err)
	}
	repo, err := forgeRepo(c)
	if err == nil && repo.Slug == "" {
		err = errors.New("no forge.repo: the link needs it")
	}
	if err != nil {
		return prbody.Repo{}, nil, couldNot(err)
	}
	ui, err := loadUI()
	if err != nil {
		return prbody.Repo{}, nil, couldNot(err)
	}
	return repo, ui, nil
}

// publishArgv is the argv of command when it is the UI form and the arguments can be published.
func publishArgv(png string, issue int, command string, ui *uiConfig) ([]string, *failure) {
	switch {
	case ui == nil:
		return nil, refuse("evidence publish needs evidence.ui_command")
	case issue <= 0:
		return nil, refuse("--issue %d is not an issue number", issue)
	case !strings.HasSuffix(strings.ToLower(png), ".png"):
		return nil, refuse("%s is not a .png file", png)
	case strings.ContainsAny(command, "\r\n"):
		return nil, refuse("the Command cell spans more than one line")
	}
	argv, reason := SplitCommand(command)
	if reason == "" {
		reason, _ = ui.match(argv)
	}
	if reason != "" {
		return nil, refuse("the Command cell is not the UI form: %s", reason)
	}
	return argv, nil
}

// runForShot runs argv in cwd and requires exit 0 and png, and no other PNG in its directory,
// written during the run.
func runForShot(argv []string, cwd, png string) *failure {
	start := time.Now().Add(-mtimeSlack)
	res := runCapped(argv, cwd, rowTimeout)
	if res.reason != "" {
		return refuse("the UI test did not finish: %s; nothing published", res.reason)
	}
	if res.code != 0 {
		return refuse("the UI test exited %d; nothing published\n%s", res.code, strings.TrimRight(res.output, "\n"))
	}
	info, err := os.Stat(png)
	switch {
	case err != nil:
		return refuse("the UI test wrote no %s; nothing published", png)
	case !info.Mode().IsRegular():
		return refuse("%s is not a file; nothing published", png)
	case info.ModTime().Before(start):
		return refuse("%s was not written during this run; nothing published", png)
	}
	return otherFreshPNG(png, start)
}

// otherFreshPNG refuses when another .png (any case) next to png was written since start: which one is the
// screenshot is then a guess.
func otherFreshPNG(png string, start time.Time) *failure {
	dir := filepath.Dir(png)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return refuse("cannot list %s: %v", dir, err)
	}
	for _, e := range entries {
		if e.Name() == filepath.Base(png) || !strings.EqualFold(filepath.Ext(e.Name()), ".png") {
			continue
		}
		if info, err := os.Stat(filepath.Join(dir, e.Name())); err == nil && info.Mode().IsRegular() && !info.ModTime().Before(start) {
			return refuse("the UI test wrote more than one PNG (%s and %s); nothing published", filepath.Base(png), e.Name())
		}
	}
	return nil
}

// publishID is unique per publication: UTC time plus six random hex characters.
func publishID() (string, error) {
	b := make([]byte, 3)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return time.Now().UTC().Format("20060102T150405Z") + "-" + hex.EncodeToString(b), nil
}

// publication is one screenshot on its way to origin.
type publication struct {
	cwd, blob, path, message, tipRef string
}

// commitAndPush commits png as `<issue>/<id>-<basename>` on top of origin's lighthouse-evidence
// (a root commit when origin has none) and pushes it without force. A refused push is retried on
// the new tip, at most maxPushAttempts in all, and only when the origin tip moved.
func commitAndPush(cwd string, issue int, png, command string) (string, string, *failure) {
	id, err := publishID()
	if err != nil {
		return "", "", refuse("cannot make a publication id: %v", err)
	}
	blob, err := gitOutput(cwd, "hash-object", "-w", "--", png)
	if err != nil {
		return "", "", refuse("cannot store %s in git: %s", png, oneLine(err.Error()))
	}
	path := fmt.Sprintf("%d/%s-%s", issue, id, filepath.Base(png))
	p := publication{
		cwd: cwd, blob: strings.TrimSpace(string(blob)), path: path, tipRef: publishRefPrefix + id,
		message: "evidence: " + path + "\n\n" + trailerKey + " " + command,
	}
	defer func() { _, _ = gitOutput(cwd, "update-ref", "-d", p.tipRef) }()
	sha, f := p.pushLoop()
	if f != nil {
		return "", "", f
	}
	return sha, path, p.verify(sha)
}

// pushLoop builds and pushes the commit until origin takes it.
func (p publication) pushLoop() (string, *failure) {
	tip, f := p.originTip()
	if f != nil {
		return "", f
	}
	for attempt := 1; ; attempt++ {
		sha, err := p.commit(tip)
		if err != nil {
			return "", refuse("cannot build the screenshot commit: %s", oneLine(err.Error()))
		}
		_, pushErr := gitOutput(p.cwd, "push", "--quiet", "origin", sha+":"+evidenceBranchRef)
		if pushErr == nil {
			return sha, nil
		}
		if attempt == maxPushAttempts {
			return "", refuse("origin refused the push %d attempts in a row: %s", attempt, oneLine(pushErr.Error()))
		}
		newTip, f := p.originTip()
		if f != nil {
			return "", f
		}
		if p.landed(sha, newTip) {
			return sha, nil // the push landed although it reported an error
		}
		if newTip == tip {
			return "", refuse("cannot push to origin: %s", oneLine(pushErr.Error()))
		}
		tip = newTip
	}
}

// landed is true when sha is origin's tip or lies under it (another publication came on top).
func (p publication) landed(sha, tip string) bool {
	if tip == sha {
		return true
	}
	_, err := gitOutput(p.cwd, "merge-base", "--is-ancestor", sha, tip)
	return err == nil
}

// originTip fetches origin's lighthouse-evidence into p.tipRef and returns its sha, or "" when
// origin has no such branch. A local branch or remote-tracking ref never counts.
func (p publication) originTip() (string, *failure) {
	_, err := gitOutput(p.cwd, "fetch", "--quiet", "--no-tags", "--no-write-fetch-head", "origin",
		"+"+evidenceBranchRef+":"+p.tipRef)
	if err == nil {
		out, err := gitOutput(p.cwd, "rev-parse", "--verify", "--quiet", p.tipRef+"^{commit}")
		if err != nil {
			return "", refuse("cannot read the fetched origin/lighthouse-evidence: %s", oneLine(err.Error()))
		}
		return strings.TrimSpace(string(out)), nil
	}
	_, lsErr := gitOutput(p.cwd, "ls-remote", "--exit-code", "origin", evidenceBranchRef)
	var exit *exec.ExitError
	if errors.As(lsErr, &exit) && exit.ExitCode() == 2 {
		return "", nil
	}
	return "", refuse("cannot fetch origin/lighthouse-evidence: %s", oneLine(err.Error()))
}

// commit builds the commit of p on parent ("" for a root commit) in a temporary index: the work
// tree, the index and HEAD of the clone stay as they are. The trailer is the last line.
func (p publication) commit(parent string) (string, error) {
	dir, err := os.MkdirTemp("", "lighthouse-publish-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	env := []string{"GIT_INDEX_FILE=" + filepath.Join(dir, "index")}
	steps := [][]string{{"update-index", "--add", "--cacheinfo", "100644," + p.blob + "," + p.path}}
	if parent != "" {
		steps = append([][]string{{"read-tree", parent}}, steps...)
	}
	for _, args := range steps {
		if _, err := gitEnvOutput(p.cwd, env, args...); err != nil {
			return "", err
		}
	}
	tree, err := gitEnvOutput(p.cwd, env, "write-tree")
	if err != nil {
		return "", err
	}
	args := []string{"commit-tree", strings.TrimSpace(string(tree))}
	if parent != "" {
		args = append(args, "-p", parent)
	}
	out, err := gitOutput(p.cwd, append(args, "-m", p.message)...)
	return strings.TrimSpace(string(out)), err
}

// verify refuses unless sha is on origin's lighthouse-evidence after the push.
func (p publication) verify(sha string) *failure {
	tip, f := p.originTip()
	if f != nil {
		return f
	}
	if tip == "" {
		return refuse("pushed %s, but origin has no lighthouse-evidence", sha)
	}
	if _, err := gitOutput(p.cwd, "merge-base", "--is-ancestor", sha, tip); err != nil {
		return refuse("pushed %s, but it is not on origin/lighthouse-evidence", sha)
	}
	return nil
}

// imageLink is the link of path at sha in the form of forge.kind, each path segment
// percent-encoded, as prbody.ParseImageLink reads it.
func imageLink(repo prbody.Repo, sha, path string) string {
	segments := strings.Split(path, "/")
	for i, s := range segments {
		segments[i] = url.PathEscape(s)
	}
	escaped := strings.Join(segments, "/")
	if repo.Kind == "gitlab" {
		host := repo.Host
		if host == "" {
			host = gitlabHost
		}
		return "https://" + host + "/" + repo.Slug + "/-/raw/" + sha + "/" + escaped
	}
	return "https://github.com/" + repo.Slug + "/blob/" + sha + "/" + escaped + "?raw=true"
}
