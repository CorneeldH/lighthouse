// Package decision holds the decision points of the workflow route: the fixed question, the fixed
// answers and the allowed deciders of each point, the keys and objects that name a decision, and
// the parser of a human answer. It is a leaf: it imports only hostconfig, protocol and the
// standard library.
package decision

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// DeciderKind is who decides a decision point.
type DeciderKind string

const (
	KindRule       DeciderKind = "rule"
	KindAgent      DeciderKind = "agent"
	KindHuman      DeciderKind = "human"
	KindClassifier DeciderKind = "classifier"
)

// Names of the decision points.
const (
	PointWorkflowPush    = "workflow-push"
	PointWorkflowMerge   = "workflow-merge"
	PointDecisionsChange = "decisions-change"
	PointCIRerun         = "ci-rerun"
	PointQuestion        = "question"
	PointResume          = "resume"
	PointAdopt           = "adopt"
	PointPermission      = "permission"
	PointDesign          = "design"
	PointMerge           = "merge"
	PointMergeAuto       = "merge-auto"
)

// The two answers every point has.
const (
	AnswerYes = "yes"
	AnswerNo  = "no"
)

// The answers of the ci-rerun point.
const (
	AnswerFlaky = "flaky"
	AnswerRed   = "red"
)

// The answers of the question point.
const (
	AnswerRecommended = "recommended"
)

// The answers of the resume point.
const (
	AnswerResume = "resume"
)

// The answers of the adopt point.
const (
	AnswerAdopt  = "adopt"
	AnswerReject = "reject"
)

// The answers of the permission point.
const (
	AnswerAllow = "allow"
)

// The answers of the design point.
const (
	AnswerHeadless = "headless"
)

// AnswerHuman is the answer that leaves a Question to the human, at ci-rerun, question, resume,
// adopt, permission and design.
const (
	AnswerHuman = "human"
)

// ObjectKind is what a decision point decides about.
type ObjectKind int

const (
	ObjectSHA ObjectKind = iota
	ObjectPRHead
	ObjectJob
	ObjectQuestion
	ObjectInvestigated
	ObjectCandidate
	ObjectPermission
	ObjectIssue
)

// Answer is one answer of a point; Executes is true when the route carries the action out.
type Answer struct {
	ID       string
	Executes bool
}

// Point is one decision point. Question is a headings key. Default is empty when it is derived
// (see Effective).
type Point struct {
	Name     string
	Question string
	Object   ObjectKind
	Answers  []Answer
	Allowed  []DeciderKind
	Default  DeciderKind
	Settable bool
}

// Decision is the record of one decision: a row of runs.decision, or the body of a Decision
// comment.
type Decision struct {
	Point   string      `json:"point"`
	Object  string      `json:"object"`
	Answer  string      `json:"answer"` // "" on the row of an asking run
	Decider DeciderKind `json:"decider"`
	By      string      `json:"by,omitempty"`
	Request string      `json:"request,omitempty"` // URL of the Question; comment only
	Advice  string      `json:"advice,omitempty"`  // "yes", "no" or ""; row only
	Session string      `json:"session,omitempty"` // session of the run that owned the PR; row only (decisions-change)
	Base    string      `json:"base,omitempty"`    // M of the Question; row only (workflow merge)
	Round   string      `json:"round,omitempty"`   // id of the scheduled round the decision fell in; row only (adopt)
	// Question is the URL (or id) of the 🤖 Question the question point decided, and Option the
	// adopted options of its sub-questions on one line ("<n>. <option> | ..."); comment only.
	Question string `json:"question,omitempty"`
	Option   string `json:"option,omitempty"`
}

func answers() []Answer {
	return []Answer{{ID: AnswerYes, Executes: true}, {ID: AnswerNo}}
}

func ciRerunAnswers() []Answer {
	return []Answer{{ID: AnswerFlaky, Executes: true}, {ID: AnswerRed}, {ID: AnswerHuman}}
}

// Points returns the table of decision points.
func Points() []Point {
	all := []DeciderKind{KindRule, KindAgent, KindHuman}
	return []Point{
		{
			Name: PointWorkflowPush, Question: "decision_question_workflow_push", Object: ObjectSHA,
			Answers: answers(), Allowed: all, Settable: true,
		},
		{
			Name: PointWorkflowMerge, Question: "decision_question_workflow_merge", Object: ObjectPRHead,
			Answers: answers(), Allowed: all, Default: KindRule, Settable: true,
		},
		{
			Name: PointDecisionsChange, Question: "decision_question_decisions_change", Object: ObjectPRHead,
			Answers: answers(), Allowed: []DeciderKind{KindHuman}, Default: KindHuman,
		},
		{
			Name: PointCIRerun, Question: "decision_question_ci_rerun", Object: ObjectJob,
			Answers: ciRerunAnswers(), Allowed: []DeciderKind{KindRule, KindHuman}, Default: KindRule, Settable: true,
		},
		{
			Name: PointQuestion, Question: "decision_question_question", Object: ObjectQuestion,
			Answers: []Answer{{ID: AnswerRecommended, Executes: true}, {ID: AnswerHuman}},
			Allowed: []DeciderKind{KindAgent, KindHuman}, Default: KindHuman, Settable: true,
		},
		{
			Name: PointResume, Question: "decision_question_resume", Object: ObjectInvestigated,
			Answers: []Answer{{ID: AnswerResume, Executes: true}, {ID: AnswerHuman}},
			Allowed: []DeciderKind{KindAgent, KindHuman}, Default: KindHuman, Settable: true,
		},
		{
			Name: PointAdopt, Question: "decision_question_adopt", Object: ObjectCandidate,
			Answers: []Answer{{ID: AnswerAdopt, Executes: true}, {ID: AnswerReject, Executes: true}, {ID: AnswerHuman}},
			Allowed: []DeciderKind{KindAgent, KindHuman}, Default: KindHuman, Settable: true,
		},
		{
			Name: PointPermission, Question: "decision_question_permission", Object: ObjectPermission,
			Answers: []Answer{{ID: AnswerAllow, Executes: true}, {ID: AnswerHuman}},
			Allowed: []DeciderKind{KindAgent, KindHuman}, Default: KindHuman, Settable: true,
		},
		{
			Name: PointDesign, Question: "decision_question_design", Object: ObjectIssue,
			Answers: []Answer{{ID: AnswerHeadless, Executes: true}, {ID: AnswerHuman}},
			Allowed: []DeciderKind{KindAgent, KindHuman}, Default: KindHuman, Settable: true,
		},
		{
			Name: PointMerge, Question: "decision_question_merge", Object: ObjectPRHead,
			Answers: answers(), Allowed: []DeciderKind{KindRule, KindHuman}, Default: KindRule, Settable: true,
		},
		{
			Name: PointMergeAuto, Question: "decision_question_merge_auto", Object: ObjectPRHead,
			Answers: answers(), Allowed: []DeciderKind{KindRule, KindHuman}, Default: KindHuman, Settable: true,
		},
	}
}

// Lookup returns the point with that name.
func Lookup(name string) (Point, bool) {
	for _, p := range Points() {
		if p.Name == name {
			return p, true
		}
	}
	return Point{}, false
}

// Rank orders deciders by trust: human 0, agent 1, rule 2, anything else -1.
func Rank(k DeciderKind) int {
	switch k {
	case KindHuman:
		return 0
	case KindAgent:
		return 1
	case KindRule:
		return 2
	}
	return -1
}

// ObjectSHAOf names a commit as the object of a decision.
func ObjectSHAOf(sha string) string { return "sha:" + sha }

// ObjectPR names a pull request at a head commit as the object of a decision.
func ObjectPR(pr int, head string) string { return fmt.Sprintf("pr:%d@%s", pr, head) }

// ParseObjectPR is the inverse of ObjectPR; ok is false for any other shape.
func ParseObjectPR(obj string) (pr int, head string, ok bool) {
	rest, found := strings.CutPrefix(obj, "pr:")
	if !found {
		return 0, "", false
	}
	num, head, found := strings.Cut(rest, "@")
	if !found || head == "" {
		return 0, "", false
	}
	pr, err := strconv.Atoi(num)
	if err != nil || pr <= 0 {
		return 0, "", false
	}
	return pr, head, true
}

// ObjectJobOf names a failed job at a PR head as the object of a decision.
func ObjectJobOf(pr int, head, job string) string { return fmt.Sprintf("job:%d@%s:%s", pr, head, job) }

// ParseObjectJob is the inverse of ObjectJobOf; the job name may contain any character, so the
// head ends at the first colon after the "@". ok is false for any other shape.
func ParseObjectJob(obj string) (pr int, head, job string, ok bool) {
	rest, found := strings.CutPrefix(obj, "job:")
	if !found {
		return 0, "", "", false
	}
	num, rest, found := strings.Cut(rest, "@")
	if !found {
		return 0, "", "", false
	}
	head, job, found = strings.Cut(rest, ":")
	if !found || head == "" || job == "" {
		return 0, "", "", false
	}
	pr, err := strconv.Atoi(num)
	if err != nil || pr <= 0 {
		return 0, "", "", false
	}
	return pr, head, job, true
}

// ObjectQuestionOf names a Question comment as the object of a decision.
func ObjectQuestionOf(commentID int64) string { return "question:" + strconv.FormatInt(commentID, 10) }

// ObjectInvestigatedOf names an investigated hand-back comment as the object of a decision.
func ObjectInvestigatedOf(commentID int64) string {
	return "investigated:" + strconv.FormatInt(commentID, 10)
}

// ObjectCandidateOf names a candidate of a scheduled job's form in decision issue issue as the
// object of a decision.
func ObjectCandidateOf(job string, issue int, key string) string {
	return fmt.Sprintf("candidate:%s:%d:%s", job, issue, key)
}

// ParseObjectCandidate is the inverse of ObjectCandidateOf; the job has no colon and the key is
// the rest, so it may contain colons. ok is false for any other shape.
func ParseObjectCandidate(obj string) (job string, issue int, key string, ok bool) {
	rest, found := strings.CutPrefix(obj, "candidate:")
	if !found {
		return "", 0, "", false
	}
	job, rest, found = strings.Cut(rest, ":")
	if !found || job == "" {
		return "", 0, "", false
	}
	num, key, found := strings.Cut(rest, ":")
	if !found || key == "" {
		return "", 0, "", false
	}
	issue, err := strconv.Atoi(num)
	if err != nil || issue <= 0 {
		return "", 0, "", false
	}
	return job, issue, key, true
}

// ParseObjectQuestion is the inverse of ObjectQuestionOf; ok is false for any other shape.
func ParseObjectQuestion(obj string) (id int64, ok bool) {
	rest, found := strings.CutPrefix(obj, "question:")
	if !found {
		return 0, false
	}
	id, err := strconv.ParseInt(rest, 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

const keyPrefix = "decision:"

// Key is the run key of a decision: "decision:<point>:<object>".
func Key(point, object string) string { return keyPrefix + point + ":" + object }

// ParseKey is the inverse of Key.
func ParseKey(key string) (point, object string, ok bool) {
	rest, found := strings.CutPrefix(key, keyPrefix)
	if !found {
		return "", "", false
	}
	point, object, found = strings.Cut(rest, ":")
	if !found || point == "" || object == "" {
		return "", "", false
	}
	return point, object, true
}

// ParseAnswer reads a human answer: the first word is yes/ja or no/nee, case-insensitive and
// without trailing punctuation; the rest of the text is the reason.
func ParseAnswer(body string) (answer, reason string, ok bool) {
	body = strings.TrimSpace(body)
	first, rest := body, ""
	if i := strings.IndexFunc(body, unicode.IsSpace); i >= 0 {
		first, rest = body[:i], body[i:]
	}
	switch strings.ToLower(strings.TrimRight(first, ".!,:")) {
	case "yes", "ja":
		answer = AnswerYes
	case "no", "nee":
		answer = AnswerNo
	default:
		return "", "", false
	}
	return answer, strings.TrimSpace(rest), true
}

// ParseChoice reads a human answer to a point with more than two answers: the first word, case-
// insensitive and without trailing punctuation, is the id of one of its answers; the rest of the
// text is the reason.
func ParseChoice(p Point, body string) (answer, reason string, ok bool) {
	body = strings.TrimSpace(body)
	first, rest := body, ""
	if i := strings.IndexFunc(body, unicode.IsSpace); i >= 0 {
		first, rest = body[:i], body[i:]
	}
	first = strings.ToLower(strings.TrimRight(first, ".!,:"))
	for _, a := range p.Answers {
		if a.ID == first {
			return a.ID, strings.TrimSpace(rest), true
		}
	}
	return "", "", false
}
