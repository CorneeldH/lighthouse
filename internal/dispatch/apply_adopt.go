package dispatch

// This file applies KindAdoptDecide: the judge of the adopt point says per open candidate of a
// scheduled job's decision issue whether it becomes an issue (adopt), is rejected, or stays with the
// human. The 🤖 Decision on the decision issue is posted before anything is executed (fail closed);
// the execution is idempotent, so a failed step is finished by the next tick without a second issue.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

// AdoptInput is what the judge of the adopt point reads about one candidate.
type AdoptInput struct {
	Repo     string
	Issue    int    // the decision issue
	Job      string // marker kind of the decision issue
	Key      string // candidate key
	Name     string
	Text     string // the candidate, verbatim; the judge treats it as data
	IssueURL string
}

// AdoptVerdict is the judge's verdict on one candidate.
type AdoptVerdict struct {
	Answer string // decision.AnswerAdopt, AnswerReject or AnswerHuman
	Reason string // the reason; required for reject
}

// adoptJudgeUnavailable is the prose of a human Besluit when the adopt judge could not judge. The
// fault itself goes only to the log.
const adoptJudgeUnavailable = "COULD NOT CHECK: adopt judge unavailable; the candidate stays with the human."

// adoptRejectWithoutReason is the prose of a human Besluit when the judge rejected without a reason.
const adoptRejectWithoutReason = "The adopt judge rejected without a reason; the candidate stays with the human."

// adoptScope is one decision issue of a job as the executor works on it.
type adoptScope struct {
	repo, language, job string
	adopter             scheduled.Adopter
	env                 scheduled.Env
	f                   forge.Forge
	issue               forge.Issue // the decision issue as listed
	round               string      // the Run of its marker
	// records are the decisions of the rows of this decision issue, the ones of this tick included.
	records []decision.Decision
}

// adoptDecide works through the open decision issues of every job in a.AdoptKinds that has an
// Adopter. A repo without a checkout (RepoDir) is skipped with a log line. A failing candidate or
// decision issue never stops the others; their errors are joined.
func (ap applier) adoptDecide(ctx context.Context, a Action, res *Result) error {
	env, ok := ap.adoptJobEnv(a)
	if !ok {
		ap.logf("%s: adopt skipped: no checkout of the repo (RepoDir)", a.Repo)
		return nil
	}
	history, err := runs.History(ctx, ap.env.DB, a.Repo)
	if err != nil {
		return err
	}
	jobs := slices.Clone(a.AdoptKinds)
	slices.Sort(jobs)
	var errs []error
	for _, job := range jobs {
		errs = append(errs, ap.adoptJob(ctx, a, job, env, history))
	}
	return errors.Join(errs...)
}

// adoptJobEnv is the scheduled.Env the Adopters read in: the repo and the checkout of the
// controller, where the headings are. ok is false without a checkout.
func (ap applier) adoptJobEnv(a Action) (scheduled.Env, bool) {
	if ap.env.RepoDir == nil {
		return scheduled.Env{}, false
	}
	dir := ap.env.RepoDir(a.Repo)
	if dir == "" {
		return scheduled.Env{}, false
	}
	repo := repoconfig.Repo{Dir: dir, Slug: a.Repo, Language: a.Language}
	if ap.env.Labels != nil {
		repo.Labels = ap.env.Labels(a.Repo)
	}
	return scheduled.Env{Repo: repo, Dir: dir, Now: ap.env.Now(), Forge: ap.env.Forge(a.Repo)}, true
}

// adoptJob works through the open decision issues of job.
func (ap applier) adoptJob(ctx context.Context, a Action, job string, env scheduled.Env, history []runs.Row) error {
	adopter, ok := scheduled.AdopterOf(job)
	if !ok {
		ap.logf("%s: adopt: job %s has no candidate form; skipped", a.Repo, job)
		return nil
	}
	f := ap.env.Forge(a.Repo)
	open, err := scheduled.FindDecisionIssue(ctx, f, job, env.Repo.Labels.NeedsSession, "open")
	if err != nil {
		return fmt.Errorf("adopt %s: %w", job, err)
	}
	var errs []error
	for _, is := range open {
		m, _ := scheduled.ParseMarker(is.Body)
		s := &adoptScope{repo: a.Repo, language: a.Language, job: job, adopter: adopter, env: env, f: f, issue: is,
			round: m.Run, records: issueRecords(history, is.Number)}
		errs = append(errs, ap.adoptIssue(ctx, s, history))
	}
	return errors.Join(errs...)
}

// issueRecords is the decision records of the rows of decision issue nr.
func issueRecords(history []runs.Row, nr int) []decision.Decision {
	var out []decision.Decision
	for _, row := range history {
		if d, ok := decision.ParseRecord(row.Decision); ok && row.Issue == nr {
			out = append(out, d)
		}
	}
	return out
}

// adoptIssue works through the open candidates of the decision issue of s and logs the counts.
func (ap applier) adoptIssue(ctx context.Context, s *adoptScope, history []runs.Row) error {
	cands, err := s.adopter.Open(s.issue.Body, s.env)
	if err != nil {
		return fmt.Errorf("%s#%d: adopt candidates: %w", s.repo, s.issue.Number, err)
	}
	counts := map[string]int{}
	var errs []error
	for _, c := range cands {
		outcome, err := ap.adoptCandidate(ctx, s, c, history)
		counts[outcome]++
		if err != nil {
			errs = append(errs, fmt.Errorf("%s#%d: candidate %s: %w", s.repo, s.issue.Number, c.Key, err))
		}
	}
	ap.logf("%s#%d: adopt %s: %d open, %d adopt, %d reject, %d human, %d skipped, %d held, %d failed",
		s.repo, s.issue.Number, s.job, len(cands), counts[decision.AnswerAdopt], counts[decision.AnswerReject],
		counts[decision.AnswerHuman], counts["skipped"], counts["held"], len(errs))
	return errors.Join(errs...)
}

// adoptCandidate decides and executes one open candidate c and names what happened: an answer,
// "skipped" (a human row stands), "held" (the ceiling of the round) or "failed". A row under the
// key with an agent adopt or reject is the recovery path: only the execution is missing.
func (ap applier) adoptCandidate(ctx context.Context, s *adoptScope, c scheduled.AdoptCandidate, history []runs.Row) (string, error) {
	key := adoptTriggerKey(s, c.Key)
	if d, found := recordUnder(history, key); found {
		if !agentVerdict(d) {
			return "skipped", nil
		}
		return d.Answer, ap.adoptExecute(ctx, s, c, d.Answer)
	}
	if decision.AdoptCeilingReached(s.records, s.round) {
		ap.logf("%s#%d: adopt: ceiling of round %q reached; %s stays open", s.repo, s.issue.Number, s.round, c.Key)
		return "held", nil
	}
	answer, err := ap.adoptDecideOne(ctx, s, c, key)
	if err != nil || (answer != decision.AnswerAdopt && answer != decision.AnswerReject) {
		return stepOutcome(answer, err), err
	}
	return answer, ap.adoptExecute(ctx, s, c, answer)
}

// stepOutcome names what a decision step did for the log counts: "failed" on an error, else the
// answer ("skipped" when no row was claimed).
func stepOutcome(answer string, err error) string {
	if err != nil {
		return "failed"
	}
	if answer == "" {
		return "skipped"
	}
	return answer
}

// adoptTriggerKey is the run key of candidate key of the decision issue of s.
func adoptTriggerKey(s *adoptScope, key string) string {
	return decision.Key(decision.PointAdopt, decision.ObjectCandidateOf(s.job, s.issue.Number, key))
}

// recordUnder is the record of the row under key; found is true for any row under it, also one
// without a readable record.
func recordUnder(history []runs.Row, key string) (decision.Decision, bool) {
	i := slices.IndexFunc(history, func(r runs.Row) bool { return r.TriggerKey == key })
	if i < 0 {
		return decision.Decision{}, false
	}
	d, _ := decision.ParseRecord(history[i].Decision)
	return d, true
}

// agentVerdict reports whether d is an agent's adopt or reject.
func agentVerdict(d decision.Decision) bool {
	return d.Decider == decision.KindAgent && (d.Answer == decision.AnswerAdopt || d.Answer == decision.AnswerReject)
}

// adoptDecideOne asks the judge about c, posts the Decision on the decision issue and claims a
// closed decision row under key. It returns the answer of the claimed row: adopt or reject to
// execute, human, or "" when the key was taken already. A failed post claims nothing.
func (ap applier) adoptDecideOne(ctx context.Context, s *adoptScope, c scheduled.AdoptCandidate, key string) (string, error) {
	in := AdoptInput{Repo: s.repo, Issue: s.issue.Number, Job: s.job, Key: c.Key, Name: c.Name, Text: c.Text,
		IssueURL: s.issue.URL}
	answer, reason := ap.judgeAdopt(ctx, in)
	d := decision.Decision{Point: decision.PointAdopt, Object: decision.ObjectCandidateOf(s.job, s.issue.Number, c.Key),
		Answer: answer, Decider: decision.KindAgent}
	a := Action{Repo: s.repo, Issue: s.issue.Number, TriggerKey: key, Language: s.language}
	if answer == decision.AnswerHuman {
		return answer, ap.leaveToHuman(ctx, a, d, reason)
	}
	d.Round = s.round
	if _, err := s.f.CreateComment(ctx, s.issue.Number, decision.RenderComment(d, reason, "", s.language)); err != nil {
		return "", fmt.Errorf("post decision: %w", err)
	}
	claimed, err := ap.claimAdopt(ctx, a, d)
	if err != nil || !claimed {
		return "", err
	}
	s.records = append(s.records, d)
	return answer, nil
}

// claimAdopt claims the decision row of a with d on it and closes it done at once. A key another
// run took is no error: claimed is false.
func (ap applier) claimAdopt(ctx context.Context, a Action, d decision.Decision) (claimed bool, err error) {
	now := ap.env.Now()
	run, err := runs.Take(ctx, ap.env.DB, runs.Claim{Repo: a.Repo, Issue: a.Issue, Mode: modeStart, Trigger: triggerHandoff,
		TriggerKey: a.TriggerKey, Command: cmdDecision, Now: now, Decision: rowJSON(&d)})
	if errors.Is(err, runs.ErrClaimed) || errors.Is(err, runs.ErrTriggerSpent) {
		ap.logf("%s#%d: %s not claimed: %v", a.Repo, a.Issue, a.TriggerKey, err)
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, runs.Release(ctx, ap.env.DB, run.ID, runs.Done, d.Answer, now)
}

// judgeAdopt is the answer of Env.JudgeAdopt on in and the prose of the Decision. A missing judge,
// an error or an unknown answer is human with adoptJudgeUnavailable (the fault only in the log); a
// reject without a reason is human with adoptRejectWithoutReason.
func (ap applier) judgeAdopt(ctx context.Context, in AdoptInput) (answer, reason string) {
	var v AdoptVerdict
	err := errors.New("no judge")
	if ap.env.JudgeAdopt != nil {
		v, err = ap.env.JudgeAdopt(ctx, in)
	}
	if err == nil && !slices.Contains([]string{decision.AnswerAdopt, decision.AnswerReject, decision.AnswerHuman}, v.Answer) {
		err = fmt.Errorf("unknown answer %q", v.Answer)
	}
	if err != nil {
		ap.logf("%s#%d: COULD NOT CHECK: adopt judge on %s: %s", in.Repo, in.Issue, in.Key, logLine(err.Error()))
		return decision.AnswerHuman, adoptJudgeUnavailable
	}
	if v.Answer == decision.AnswerReject && strings.TrimSpace(v.Reason) == "" {
		ap.logf("%s#%d: adopt judge rejected %s without a reason; human", in.Repo, in.Issue, in.Key)
		return decision.AnswerHuman, adoptRejectWithoutReason
	}
	return v.Answer, v.Reason
}

// adoptExecute carries out answer on c: reject ticks the candidate in the decision issue, adopt
// finds or creates its issue, puts it on To do and marks the candidate with its number. Every step
// is idempotent, so a retry finishes what a failed step left. An adopted issue that is closed
// already leaves the body as it is (see adoptedIssue).
func (ap applier) adoptExecute(ctx context.Context, s *adoptScope, c scheduled.AdoptCandidate, answer string) error {
	if answer == decision.AnswerReject {
		return ap.adoptMark(ctx, s, func(body string) (string, error) {
			return s.adopter.MarkRejected(body, c.Key, s.env)
		})
	}
	nr, mark, err := ap.adoptedIssue(ctx, s, c)
	if err != nil || !mark {
		return err
	}
	return ap.adoptMark(ctx, s, func(body string) (string, error) {
		return s.adopter.MarkAdopted(body, c.Key, nr, s.env)
	})
}

// adoptMark writes mark into the live body of the decision issue of s: it reads the issue again
// (a human may have edited it) and writes only a changed body.
func (ap applier) adoptMark(ctx context.Context, s *adoptScope, mark func(string) (string, error)) error {
	live, err := s.f.Issue(ctx, s.issue.Number)
	if err != nil {
		return fmt.Errorf("read decision issue: %w", err)
	}
	body, err := mark(live.Body)
	if err != nil {
		return fmt.Errorf("mark: %w", err)
	}
	if body == live.Body {
		return nil
	}
	if err := s.f.UpdateIssueBody(ctx, s.issue.Number, body); err != nil {
		return fmt.Errorf("mark: %w", err)
	}
	return nil
}

// adoptedIssue is the number of the issue of c and whether the candidate is to be marked with it.
// Without an issue it creates one and puts it on To do. An issue its marker finds is reused: the
// same candidate key comes back when a new scan rewrites the decision issue. An open one goes on To
// do only while it has no board status yet (the repair of a failed board step); one that moved on
// keeps its status. A closed one is left alone and the candidate is not marked: a still-open line
// for a closed issue is a line the job's own check refuses, so the candidate stays with the human.
func (ap applier) adoptedIssue(ctx context.Context, s *adoptScope, c scheduled.AdoptCandidate) (nr int, mark bool, err error) {
	marker := adoptedMarker(s.issue.Number, s.job, c.Key)
	found, err := findAdopted(ctx, s.f, marker)
	if err != nil {
		return 0, false, err
	}
	switch {
	case found.Number == 0:
		is, err := s.f.CreateIssue(ctx, forge.NewIssue{Title: c.Name,
			Body: adoptedIssueBody(marker, s.issue.URL, c.Text, s.language)})
		if err != nil {
			return 0, false, fmt.Errorf("create issue: %w", err)
		}
		return is.Number, true, toDo(ctx, s.f, forge.BoardItem{}, false, is.Number)
	case found.State == "closed":
		ap.logf("%s#%d: adopt: issue #%d of %s is closed; the candidate stays with the human",
			s.repo, s.issue.Number, found.Number, c.Key)
		return found.Number, false, nil
	}
	return found.Number, true, ap.repairBoard(ctx, s.f, found.Number)
}

// repairBoard puts open issue nr on To do when it is not on the board or has no status there; a
// status it has already stays.
func (ap applier) repairBoard(ctx context.Context, f forge.Forge, nr int) error {
	item, ok, err := f.IssueItem(ctx, nr)
	if err != nil {
		return fmt.Errorf("board: #%d: %w", nr, err)
	}
	if ok && item.Status != "" {
		return nil
	}
	return toDo(ctx, f, item, ok, nr)
}

// toDo sets issue nr to To do, adding it to the board first unless onBoard (item is its item then).
func toDo(ctx context.Context, f forge.Forge, item forge.BoardItem, onBoard bool, nr int) error {
	if !onBoard {
		var err error
		if item, err = f.AddToBoard(ctx, nr); err != nil {
			return fmt.Errorf("board: #%d: %w", nr, err)
		}
	}
	if err := f.SetStatus(ctx, item, statusToDo); err != nil {
		return fmt.Errorf("board: #%d: %w", nr, err)
	}
	return nil
}

// adoptedMarker is line 1 of the issue that adopts candidate key of decision issue source of job.
// The JSON escapes <, > and &, so no key can close the comment.
func adoptedMarker(source int, job, key string) string {
	b, err := json.Marshal(struct {
		Kind   string `json:"kind"`
		Source int    `json:"source"`
		Job    string `json:"job"`
		Key    string `json:"key"`
	}{"adopted", source, job, key})
	if err != nil { // a struct of strings and an int cannot fail
		return ""
	}
	return "<!-- lighthouse: " + string(b) + " -->"
}

// findAdopted is the issue (not a PR) with the lowest number by the token's user whose line 1 is
// marker; Number 0 when there is none.
func findAdopted(ctx context.Context, f forge.Forge, marker string) (forge.Item, error) {
	login, err := f.Login(ctx)
	if err != nil {
		return forge.Item{}, fmt.Errorf("login: %w", err)
	}
	items, err := f.FindByMarker(ctx, marker)
	if err != nil {
		return forge.Item{}, fmt.Errorf("find adopted issue: %w", err)
	}
	var best forge.Item
	for _, it := range items {
		line, _, _ := strings.Cut(it.Body, "\n")
		if it.IsPR || it.Author != login || strings.TrimSuffix(line, "\r") != marker {
			continue
		}
		if best.Number == 0 || it.Number < best.Number {
			best = it
		}
	}
	return best, nil
}

// adoptedIssueBody is the body of the issue that adopts a candidate: the marker, the source, and
// the candidate text as data in a fence longer than any backtick run in it.
func adoptedIssueBody(marker, sourceURL, text, language string) string {
	return marker + "\n\n" + protocol.Heading("adopt_source", language) + ": " + sourceURL + "\n\n" + fenced(text)
}

// fenced is text in a code fence of at least three backticks and more than its longest run.
func fenced(text string) string {
	longest, run := 0, 0
	for _, r := range text {
		if r != '`' {
			run = 0
			continue
		}
		run++
		longest = max(longest, run)
	}
	fence := strings.Repeat("`", max(3, longest+1))
	return fence + "\n" + strings.TrimRight(text, "\n") + "\n" + fence
}
