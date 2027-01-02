package decision

import "strings"

// PRKind is the kind of an automatically created pull request.
type PRKind string

const (
	KindDependabot PRKind = "dependabot"
	KindRelease    PRKind = "release"
	KindScheduled  PRKind = "scheduled"
	KindPins       PRKind = "pins"
)

// Branch prefixes of the lanes that create automatic PRs. This package is a leaf and cannot
// import the lanes; a test in internal/dispatch compares them with the lane constants.
const (
	DependabotBranchPrefix = "dependabot/"
	ReleaseBranchPrefix    = "release-bot/"
	ScheduledBranchPrefix  = "scheduled/"
	PinsBranchPrefix       = "pins/"

	dependabotAuthor = "dependabot[bot]"
)

// BotIdentities are the forge logins a PR author is compared with: CIBot is the CI bot login
// configured for the repo (author of release and pins PRs), Operator the forge login of tick itself
// (author of scheduled PRs).
type BotIdentities struct {
	CIBot    string
	Operator string
}

// prRule is one way to recognise a kind: the author the PR must have (empty when the identity
// is not configured, then the rule never matches) and the prefix its branch must carry.
type prRule struct {
	kind   PRKind
	author string
	prefix string
}

// ClassifyPR returns the kind of an automatic PR. Author and branch prefix must both match; one
// alone is never enough. A PR from a fork, or one whose required identity is empty, has no kind.
func ClassifyPR(author, headRef string, fork bool, ids BotIdentities) (PRKind, bool) {
	if fork || author == "" {
		return "", false
	}
	rules := [...]prRule{
		{KindDependabot, dependabotAuthor, DependabotBranchPrefix},
		{KindRelease, ids.CIBot, ReleaseBranchPrefix},
		{KindPins, ids.CIBot, PinsBranchPrefix},
		{KindScheduled, ids.Operator, ScheduledBranchPrefix},
	}
	for _, r := range rules {
		if author == r.author && strings.HasPrefix(headRef, r.prefix) {
			return r.kind, true
		}
	}
	return "", false
}
