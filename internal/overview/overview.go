// Package overview builds the lists of open questions and returned issues from the forge.
package overview

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"sync"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/issuestate"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// maxConcurrent caps the comment fetches that run at the same time.
const maxConcurrent = 8

// statusController is the board Status of an issue the controller works on.
const statusController = "Controller"

// Question is an open question on an issue.
type Question struct {
	// Repo is the slug of the repository the issue belongs to; set by BuildAll.
	Repo     string `json:"repo"`
	Number   int    `json:"number"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	Question string `json:"question"`
	// AnswerURL is the URL of the question comment, where the answer goes; the issue URL
	// when the comment has none.
	AnswerURL string `json:"answer_url"`
	// Need is how the human answers the question: protocol.NeedDecide (also when the header says
	// nothing or an old mind) or protocol.NeedDo (also for an old hands).
	Need string `json:"need"`
	// ID is the id of the question comment, which an answer from the UI names.
	ID int64 `json:"id"`
	// Options holds the option texts per sub-question, the index of a text is its choice; empty
	// when no sub-question has options (the answer is free text). Never nil.
	Options [][]string `json:"options"`
	// Rights is set only when an answer grants rights (protocol.GrantsRights).
	Rights *Rights `json:"rights,omitempty"`
}

// Rights names what an answer that grants rights grants them on: the commit (sha, else the
// head of a point question) and the PR, 0 when the question names none.
type Rights struct {
	SHA string `json:"sha"`
	PR  int    `json:"pr"`
}

// Returned is an issue that was handed back, with the reason from its header.
type Returned struct {
	// Repo is the slug of the repository the issue belongs to; set by BuildAll.
	Repo   string `json:"repo"`
	Number int    `json:"number"`
	Title  string `json:"title"`
	URL    string `json:"url"`
	Reason string `json:"reason"`
	// Needs is the key of the needs label the overview sees on the issue: "needs_session"
	// (which wins, as in Labels.NeedsName), "needs_action", or "" when it has neither.
	Needs string `json:"needs"`
}

// IssueStatus is the board Status of one issue; "" when it has none. OpenPR is true for an issue
// in Status Controller that has an open pull request on its issue branch.
type IssueStatus struct {
	Repo   string `json:"repo"`
	Issue  int    `json:"issue"`
	Status string `json:"status"`
	OpenPR bool   `json:"open_pr"`
}

// Overview holds the lists; none is ever nil.
type Overview struct {
	Questions []Question
	Returned  []Returned
	// Statuses is the board Status of every issue of the repos with Board set.
	Statuses []IssueStatus
}

// RepoSource is one repository for BuildAll: its slug and where its issues come from. Board
// reads the board once for the statuses; Controller, which needs Board, also narrows the
// questions and returned issues to the issues in Status Controller. A returned issue also counts
// on To do with a needs_* label of Labels: issuestate.Return moves it there (#448, #605).
// Without Controller every open issue counts, as without [dispatch].
type RepoSource struct {
	Slug       string
	Src        forge.Forge
	Board      bool
	Controller bool
	// Labels are the blocking label names of the repo, for the prioritisation view.
	Labels repoconfig.Labels
	// NewTrusted returns, per Build, a fresh check of whether a comment author may answer a
	// question. It is a factory because dispatch.Trust is not safe for concurrent use and
	// keeps the role of a login for as long as it lives. Nil trusts every author.
	NewTrusted func() Trusted
}

// Trusted reports whether login may steer the dispatcher; an error fails the overview.
type Trusted func(ctx context.Context, login string) (bool, error)

// BuildAll runs BuildRepo for every repo at once (EachRepo: each with its own deadline of
// RepoTimeout), joins them in the order given and sets Repo on every item. The first failure in
// time fails the whole overview, names its repo and cancels the other repos; with no repos it
// returns forge.ErrNotConfigured. The board is read once per repo with Board set. A failing read
// fails the overview only with Controller set: without it the overview never needed the board,
// so the repo just has no statuses.
func BuildAll(ctx context.Context, repos []RepoSource) (Overview, error) {
	if len(repos) == 0 {
		return Overview{}, forge.ErrNotConfigured
	}
	built, err := EachRepo(ctx, repos, BuildRepo)
	if err != nil {
		return Overview{}, err
	}
	all := Overview{Questions: []Question{}, Returned: []Returned{}, Statuses: []IssueStatus{}}
	for _, o := range built {
		all.Questions = append(all.Questions, o.Questions...)
		all.Returned = append(all.Returned, o.Returned...)
		all.Statuses = append(all.Statuses, o.Statuses...)
	}
	return all, nil
}

// BuildRepo is the overview of one repo, with Repo set on every question and returned issue. A
// failing board read is returned as is, a failing Build names the repo; BuildAll joins these.
func BuildRepo(ctx context.Context, r RepoSource) (Overview, error) {
	statuses, in, back, err := readBoard(ctx, r)
	if err != nil {
		return Overview{}, err
	}
	var trusted Trusted
	if r.NewTrusted != nil {
		trusted = r.NewTrusted()
	}
	o, err := Build(ctx, r.Src, in, back, r.Labels, trusted)
	if err != nil {
		return Overview{}, fmt.Errorf("%s: %w", r.Slug, err)
	}
	for k := range o.Questions {
		o.Questions[k].Repo = r.Slug
	}
	for k := range o.Returned {
		o.Returned[k].Repo = r.Slug
	}
	o.Statuses = statuses
	return o, nil
}

// QuestionsBody is the JSON body of the open questions; an empty list is [], never null.
type QuestionsBody struct {
	Questions []Question `json:"questions"`
}

// ReturnedBody is the JSON body of the returned issues; an empty list is [], never null.
type ReturnedBody struct {
	Returned []Returned `json:"returned"`
}

// QuestionsOf takes the questions of o, with a nil list replaced by an empty one.
func QuestionsOf(o Overview) QuestionsBody {
	if o.Questions == nil {
		return QuestionsBody{Questions: []Question{}}
	}
	return QuestionsBody{Questions: o.Questions}
}

// ReturnedOf takes the returned issues of o, with a nil list replaced by an empty one.
func ReturnedOf(o Overview) ReturnedBody {
	if o.Returned == nil {
		return ReturnedBody{Returned: []Returned{}}
	}
	return ReturnedBody{Returned: o.Returned}
}

// ReadQuestions is BuildAll reduced to the questions; it returns BuildAll's errors unchanged.
func ReadQuestions(ctx context.Context, repos []RepoSource) (QuestionsBody, error) {
	o, err := BuildAll(ctx, repos)
	if err != nil {
		return QuestionsBody{}, err
	}
	return QuestionsOf(o), nil
}

// ReadReturned is BuildAll reduced to the returned issues; it returns BuildAll's errors unchanged.
func ReadReturned(ctx context.Context, repos []RepoSource) (ReturnedBody, error) {
	o, err := BuildAll(ctx, repos)
	if err != nil {
		return ReturnedBody{}, err
	}
	return ReturnedOf(o), nil
}

// readBoard reads the board of r once, if r has one, and returns the statuses of its issues
// and, with Controller set, the issues in Status Controller (in) and on To do (back). A failing
// read fails only with Controller set; otherwise the repo just has no statuses.
func readBoard(ctx context.Context, r RepoSource) (statuses []IssueStatus, in, back map[int]bool, err error) {
	if !r.Board {
		return nil, nil, nil, nil
	}
	items, err := r.Src.BoardStatuses(ctx)
	if err != nil {
		if r.Controller {
			return nil, nil, nil, fmt.Errorf("%s: %w", r.Slug, err)
		}
		return nil, nil, nil, nil
	}
	if r.Controller {
		in, back = map[int]bool{}, map[int]bool{}
	}
	for _, it := range items {
		if it.Repo != r.Slug {
			continue
		}
		statuses = append(statuses, IssueStatus{Repo: r.Slug, Issue: it.Issue, Status: it.Status})
		switch {
		case !r.Controller:
		case it.Status == statusController:
			in[it.Issue] = true
		case it.Status == issuestate.ToDo:
			back[it.Issue] = true
		}
	}
	markOpenPRs(ctx, r.Src, statuses)
	return statuses, in, back, nil
}

// markOpenPRs sets OpenPR on the statuses in Status Controller that have an open PR on the branch
// of the issue (issuestate.OnIssueBranch). It reads the open PRs once, and only when such a status exists; a
// failing read leaves every OpenPR false, because a partial answer must not hide an issue.
func markOpenPRs(ctx context.Context, src forge.Forge, statuses []IssueStatus) {
	if !slices.ContainsFunc(statuses, func(s IssueStatus) bool { return s.Status == statusController }) {
		return
	}
	prs, err := src.OpenPRs(ctx)
	if err != nil {
		return
	}
	for k := range statuses {
		s := &statuses[k]
		s.OpenPR = s.Status == statusController && slices.ContainsFunc(prs, func(p forge.OpenPR) bool {
			return issuestate.OnIssueBranch(s.Issue, p.HeadRef)
		})
	}
}

// entry is one result with the sort key of the comment that put it on the list.
type entry[T any] struct {
	number    int
	createdAt string
	item      T
}

// Build lists the open questions and returned issues, oldest header comment first. With a
// non-nil in only the issues it names count, plus, for the returned list alone, the issues back
// names that carry a needs_* label of labels; no comments are read for the others. A question
// whose every answer is by an untrusted author stays open: the dispatcher ignores such an
// answer too, so the overview must still ask for one; a nil trusted trusts everyone. Any failure fails the whole build: a partial list would hide issues.
func Build(ctx context.Context, src forge.Forge, in, back map[int]bool, labels repoconfig.Labels, trusted Trusted) (Overview, error) {
	issues, err := src.OpenIssues(ctx)
	if err != nil {
		return Overview{}, err
	}
	issues, returnedOnly := keepIssues(issues, in, back, labels)
	statuses, handled, err := fetchStatuses(ctx, src, issues)
	if err != nil {
		return Overview{}, err
	}
	// After the goroutines of fetchStatuses: a Trusted caches and is not concurrency-safe.
	if err := dropUntrustedHandled(ctx, trusted, statuses, handled); err != nil {
		return Overview{}, err
	}
	if err := reopenUntrusted(ctx, trusted, statuses, returnedOnly); err != nil {
		return Overview{}, err
	}
	questions, returned := classify(issues, statuses, returnedOnly, labels)
	return Overview{Questions: sorted(questions), Returned: sorted(returned)}, nil
}

// keepIssues narrows issues to the ones in in, plus those of back that carry a needs_* label
// of labels; a nil in keeps all. returnedOnly marks the kept issues that count only for the
// returned list; it is nil when nothing is narrowed.
func keepIssues(issues []forge.Issue, in, back map[int]bool, labels repoconfig.Labels) (kept []forge.Issue, returnedOnly []bool) {
	if in == nil {
		return issues, nil
	}
	// A new slice: the source may keep the one it returned.
	kept = make([]forge.Issue, 0, len(issues))
	for _, issue := range issues {
		switch {
		case in[issue.Number]:
			kept, returnedOnly = append(kept, issue), append(returnedOnly, false)
		case back[issue.Number] && labels.NeedsName(issue.Labels) != "":
			kept, returnedOnly = append(kept, issue), append(returnedOnly, true)
		}
	}
	return kept, returnedOnly
}

// reopenUntrusted turns every answered question whose answers are all by untrusted authors back
// into a question; a nil trusted trusts everyone, and a returned-only issue is left alone.
func reopenUntrusted(ctx context.Context, trusted Trusted, statuses []protocol.Status, returnedOnly []bool) error {
	if trusted == nil {
		return nil
	}
	for i := range statuses {
		if statuses[i].State != protocol.StateOther || len(statuses[i].Answers) == 0 ||
			(returnedOnly != nil && returnedOnly[i]) {
			continue
		}
		ok, err := anyTrusted(ctx, trusted, statuses[i].Answers)
		if err != nil {
			return err
		}
		if !ok {
			statuses[i].State = protocol.StateQuestion
		}
	}
	return nil
}

// dropUntrustedHandled reclassifies every status whose last header is a Handled by an untrusted
// author without that comment, until the last Handled is trusted or gone: only a trusted author
// settles a return. comments holds the comments of the issues with a Handled, nil elsewhere; a
// nil trusted trusts everyone.
func dropUntrustedHandled(ctx context.Context, trusted Trusted, statuses []protocol.Status, comments [][]protocol.Comment) error {
	if trusted == nil {
		return nil
	}
	for i := range statuses {
		for statuses[i].Header.Kind == protocol.KindHandled {
			ok, err := trusted(ctx, statuses[i].Comment.Author)
			if err != nil {
				return err
			}
			if ok {
				break
			}
			comments[i] = slices.DeleteFunc(slices.Clone(comments[i]), func(c protocol.Comment) bool { return c == statuses[i].Comment })
			statuses[i] = protocol.Classify(comments[i])
		}
	}
	return nil
}

// classify sorts the issues into open questions and returned issues by their status.
func classify(issues []forge.Issue, statuses []protocol.Status, returnedOnly []bool, labels repoconfig.Labels) ([]entry[Question], []entry[Returned]) {
	var questions []entry[Question]
	var returned []entry[Returned]
	for i, issue := range issues {
		status := statuses[i]
		switch status.State {
		case protocol.StateQuestion:
			if returnedOnly != nil && returnedOnly[i] {
				continue
			}
			answerURL := status.Comment.URL
			if answerURL == "" {
				answerURL = issue.URL
			}
			fields, _ := protocol.ParseQuestion(status.Comment.Body)
			questions = append(questions, entry[Question]{issue.Number, status.Comment.CreatedAt, Question{
				Number:    issue.Number,
				Title:     issue.Title,
				URL:       issue.URL,
				Question:  protocol.QuestionText(status.Comment.Body),
				AnswerURL: answerURL,
				Need:      protocol.NeedOf(fields),
				ID:        status.Comment.ID,
				Options:   optionTexts(fields),
				Rights:    rightsOf(status.Header),
			}})
		case protocol.StateReturned:
			returned = append(returned, entry[Returned]{issue.Number, status.Comment.CreatedAt, Returned{
				Number: issue.Number,
				Title:  issue.Title,
				URL:    issue.URL,
				Reason: status.Header.Fields["reason"],
				Needs:  needsKey(labels, issue.Labels),
			}})
		}
	}
	return questions, returned
}

// optionTexts is the option texts of every sub-question of f, or an empty list when no
// sub-question has options.
func optionTexts(f protocol.QuestionFields) [][]string {
	out := make([][]string, 0, len(f.Questions))
	some := false
	for _, q := range f.Questions {
		texts := make([]string, 0, len(q.Options))
		for _, o := range q.Options {
			texts = append(texts, o.Text)
		}
		some = some || len(texts) > 0
		out = append(out, texts)
	}
	if !some {
		return [][]string{}
	}
	return out
}

// rightsOf is what an answer to h grants rights on, nil when it grants none.
func rightsOf(h protocol.Header) *Rights {
	if !protocol.GrantsRights(h) {
		return nil
	}
	pr, _ := strconv.Atoi(h.Fields["pr"])
	return &Rights{SHA: cmp.Or(h.Fields["sha"], h.Fields["head"]), PR: pr}
}

// needsKey is the key of the needs label of labels that issueLabels carries, "" for none.
func needsKey(labels repoconfig.Labels, issueLabels []string) string {
	switch labels.NeedsName(issueLabels) {
	case "":
		return ""
	case labels.NeedsSession:
		return "needs_session"
	default:
		return "needs_action"
	}
}

// anyTrusted reports whether one of the comments is by a trusted author.
func anyTrusted(ctx context.Context, trusted Trusted, comments []protocol.Comment) (bool, error) {
	for _, c := range comments {
		ok, err := trusted(ctx, c.Author)
		if err != nil {
			return false, err
		}
		if ok {
			return true, nil
		}
	}
	return false, nil
}

// sorted orders oldest comment first, lowest issue number on a tie, and never returns nil.
// RFC 3339 UTC timestamps, as GitHub sends them, sort correctly as strings.
func sorted[T any](entries []entry[T]) []T {
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.createdAt != b.createdAt {
			return a.createdAt < b.createdAt
		}
		return a.number < b.number
	})
	out := make([]T, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.item)
	}
	return out
}

// fetchStatuses classifies the comments of every issue that has any, at most maxConcurrent
// at a time. The first error cancels the rest and is the one returned. handled holds the comments
// of the issues whose last header is a Handled (nil for the others), for dropUntrustedHandled.
func fetchStatuses(ctx context.Context, src forge.Forge, issues []forge.Issue) (statuses []protocol.Status, handled [][]protocol.Comment, err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	statuses = make([]protocol.Status, len(issues))
	handled = make([][]protocol.Comment, len(issues))
	slots := make(chan struct{}, maxConcurrent)
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		firstErr error
	)
loop:
	for i, issue := range issues {
		if issue.Comments == 0 {
			continue
		}
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			break loop
		}
		wg.Go(func() {
			defer func() { <-slots }()
			comments, err := src.Comments(ctx, issue.Number)
			if err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
					cancel()
				}
				mu.Unlock()
				return
			}
			statuses[i], handled[i] = classifyKeepHandled(comments)
		})
	}
	wg.Wait()

	if firstErr != nil {
		return nil, nil, firstErr
	}
	// The caller's context ended before every issue was fetched.
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	return statuses, handled, nil
}

// classifyKeepHandled classifies comments and returns them again only when the last header is a
// Handled, which dropUntrustedHandled may have to reclassify.
func classifyKeepHandled(comments []protocol.Comment) (protocol.Status, []protocol.Comment) {
	status := protocol.Classify(comments)
	if status.Header.Kind != protocol.KindHandled {
		return status, nil
	}
	return status, comments
}
