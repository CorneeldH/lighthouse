package review

import (
	"path"
	"regexp"
	"strconv"
	"strings"
)

// Derivation is the outcome of deriving the trajectory of an old record: either a trajectory with
// the way it was found (LinkedBy), or a Reason it could not be linked. Reason != "" means
// unlinked, and Trajectory is then empty. Repo is the repo that was chosen (with its clone and
// default branch), empty when unlinked.
type Derivation struct {
	Trajectory Trajectory
	Repo       ServedRepo
	LinkedBy   string
	Reason     string
	// ran is set by linkOf when the derivation really ran, not when a link was kept or came
	// from the record.
	ran bool
}

// deriveInput is what derive reads from a record without a trajectory field. DocPath is the plan
// or spec path of the record, empty when it has none.
type deriveInput struct {
	Kind, ChainKey, ReviewedSHA, DocPath string
	IssueSpec                            *int
}

var subjectIssueRe = regexp.MustCompile(`\(#(\d+)\) \(#\d+\)$`)

var headIssueRe = regexp.MustCompile(`#(\d+)`)

// pathInHistory reports whether path occurs anywhere in the history of the clone in dir. A var so
// that tests can replace the git call.
var pathInHistory = func(dir, path string) bool {
	out, err := Git(dir, "log", "--all", "--format=%H", "-n1", "--", path)
	return err == nil && strings.TrimSpace(string(out)) != ""
}

// addCommit finds the oldest first-parent commit on origin/<defaultBranch> that added path, and
// returns its subject and the #<n> numbers in the first 15 lines of the file on that commit. A var
// so that tests can replace the git calls.
var addCommit = func(dir, defaultBranch, path string) (subject, headNumbers string, ok bool) {
	out, err := Git(dir, "log", "--first-parent", "--diff-filter=A", "--reverse", "--format=%H %s",
		"origin/"+defaultBranch, "--", path)
	if err != nil {
		return "", "", false
	}
	first, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	sha, subject, found := strings.Cut(first, " ")
	if !found || sha == "" {
		return "", "", false
	}
	show, err := Git(dir, "show", sha+":"+path)
	if err != nil {
		return "", "", false
	}
	lines := strings.SplitN(string(show), "\n", 16)
	if len(lines) > 15 {
		lines = lines[:15]
	}
	var nums []string
	for _, m := range headIssueRe.FindAllStringSubmatch(strings.Join(lines, "\n"), -1) {
		nums = append(nums, m[1])
	}
	return subject, strings.Join(nums, " "), true
}

// derive links a record without a trajectory field to a repo and an issue, from the sources the
// record and the served clones give; see the spec of #574, section 2. It is for the indexer only;
// Trace stays as it is.
var derive = func(in deriveInput, repos []ServedRepo) Derivation {
	if len(repos) == 0 {
		return Derivation{Reason: "no_repos"}
	}
	docPath := in.DocPath
	if docPath != "" && path.IsAbs(docPath) {
		docPath = ""
	}

	// Repo: the only clone with the reviewed sha, else the only one whose history has the path.
	repo, repoSource, ok := deriveRepo(in, docPath, repos)
	if !ok {
		return Derivation{Reason: "no_repo"}
	}

	// Issue: the record itself first, then the commit that added the document.
	issue, source, reason := deriveIssue(in, docPath, repo)
	if reason != "" {
		return Derivation{Reason: reason}
	}
	if issue == 0 {
		return Derivation{Reason: "no_issue"}
	}
	return Derivation{
		Trajectory: Trajectory{Repo: repo.Slug, Issue: issue},
		Repo:       *repo,
		LinkedBy:   source + "+" + repoSource,
	}
}

// deriveRepo is the repo of the record with how it was found: the only clone with the reviewed
// sha, else the only one whose history has docPath. ok is false when there is none, or when more
// than one clone qualifies.
func deriveRepo(in deriveInput, docPath string, repos []ServedRepo) (repo *ServedRepo, repoSource string, ok bool) {
	if in.ReviewedSHA != "" {
		r, ambiguous := uniqueRepo(repos, func(dir string) bool { return hasCommit(dir, in.ReviewedSHA) })
		if ambiguous {
			return nil, "", false
		}
		repo, repoSource = r, "reviewed_sha"
	}
	if repo == nil && docPath != "" {
		r, ambiguous := uniqueRepo(repos, func(dir string) bool { return pathInHistory(dir, docPath) })
		if ambiguous {
			return nil, "", false
		}
		repo, repoSource = r, "plan_path"
	}
	return repo, repoSource, repo != nil
}

// uniqueRepo is the only repo of repos whose clone has, nil when none has; ambiguous is true as
// soon as a second one has, without asking the rest.
func uniqueRepo(repos []ServedRepo, has func(dir string) bool) (repo *ServedRepo, ambiguous bool) {
	for i := range repos {
		if !has(repos[i].Dir) {
			continue
		}
		if repo != nil {
			return nil, true
		}
		repo = &repos[i]
	}
	return repo, false
}

// deriveIssue is the issue of the record with its source: the chain key, the issue spec, else the
// commit that added docPath to repo. reason is issue_conflict when sources disagree; issue 0
// without a reason means none was found.
func deriveIssue(in deriveInput, docPath string, repo *ServedRepo) (issue int, source, reason string) {
	chain, conflict := chainIssue(in.ChainKey)
	if conflict {
		return 0, "", "issue_conflict"
	}
	spec := 0
	if in.IssueSpec != nil && *in.IssueSpec >= 1 {
		spec = *in.IssueSpec
	}
	switch {
	case chain != 0 && spec != 0 && chain != spec:
		return 0, "", "issue_conflict"
	case chain != 0:
		return chain, "chain_key", ""
	case spec != 0:
		return spec, "issue_spec", ""
	case docPath != "":
		return commitSubjectIssue(repo, docPath)
	}
	return 0, "", ""
}

// commitSubjectIssue is the (#<n>) (#<pr>) issue in the subject of the commit that added docPath
// to repo's default branch; reason is issue_conflict when the head of the file names other
// numbers but not that one.
func commitSubjectIssue(repo *ServedRepo, docPath string) (issue int, source, reason string) {
	def := repo.DefaultBranch
	if def == "" {
		def = "main"
	}
	subject, head, ok := addCommit(repo.Dir, def, docPath)
	if !ok {
		return 0, "", ""
	}
	m := subjectIssueRe.FindStringSubmatch(subject)
	if m == nil {
		return 0, "", ""
	}
	n, err := strconv.Atoi(m[1])
	if err != nil || n < 1 {
		return 0, "", ""
	}
	if head != "" && !headNames(head, n) {
		return 0, "", "issue_conflict"
	}
	return n, "commit_subject", ""
}

// headNames reports whether the space-separated numbers include n.
func headNames(numbers string, n int) bool {
	for _, f := range strings.Fields(numbers) {
		if v, err := strconv.Atoi(f); err == nil && v == n {
			return true
		}
	}
	return false
}
