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

// ClassifyPR returns the kind of an automatic PR. Author and branch prefix must both match; one
// alone is never enough. A PR from a fork, or one whose required identity is empty, has no kind.
func ClassifyPR(author, headRef string, fork bool, ids BotIdentities) (PRKind, bool) {
	if fork || author == "" {
		return "", false
	}
	switch {
	case author == dependabotAuthor && strings.HasPrefix(headRef, DependabotBranchPrefix):
		return KindDependabot, true
	case author == ids.CIBot && strings.HasPrefix(headRef, ReleaseBranchPrefix):
		return KindRelease, true
	case author == ids.CIBot && strings.HasPrefix(headRef, PinsBranchPrefix):
		return KindPins, true
	case author == ids.Operator && strings.HasPrefix(headRef, ScheduledBranchPrefix):
		return KindScheduled, true
	}
	return "", false
}
