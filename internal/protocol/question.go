package protocol

import (
	"fmt"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"
)

// MaxQuestions is the most questions in one comment; Letters are the option letters.
const (
	MaxQuestions = 4
	Letters      = "abcdef"
)

// The values of the `need` header field of a `🤖 Question`: how the human answers, with a choice
// (decide) or by doing something and reporting it done (do).
const (
	NeedDecide = "decide"
	NeedDo     = "do"
)

// legacyNeed maps the old values of the need field, which questions on the forge still carry,
// to the new ones: mind is decide and hands is do. Reading history, no alias for new input.
var legacyNeed = map[string]string{"mind": NeedDecide, "hands": NeedDo}

// NeedOf is the need of a question: do, else decide (also for an empty or unknown value).
func NeedOf(f QuestionFields) string {
	if f.Need == NeedDo || legacyNeed[f.Need] == NeedDo {
		return NeedDo
	}
	return NeedDecide
}

// Option is one answer a question offers.
type Option struct {
	Text        string `json:"text"`
	Recommended bool   `json:"recommended"`
}

// Question is one question with its options.
type Question struct {
	Question string   `json:"question"`
	Options  []Option `json:"options"`
}

// QuestionFields is what the run-session classifies: the content of a `🤖 Question`.
type QuestionFields struct {
	Phase     string     `json:"phase"`
	Task      string     `json:"task"`
	Where     string     `json:"where"`
	What      string     `json:"what"`
	Commands  []string   `json:"commands"`
	Questions []Question `json:"questions"`
	// Need, Reason, Restart and Kind are header fields, read back by ParseQuestion; empty when
	// absent. ParseQuestion reads an old need (mind, hands) as the new value (decide, do).
	Need    string `json:"need,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Restart string `json:"restart,omitempty"`
	// Kind is the question kind (technical, interaction, model) or mixed.
	Kind string `json:"kind,omitempty"`
}

// QuestionMeta is what the controller adds around the fields.
type QuestionMeta struct {
	Issue      int    `json:"issue"`
	Title      string `json:"title"`
	IssueURL   string `json:"issue_url"`
	Session    string `json:"session"`
	Worktree   string `json:"worktree"`
	HandoffURL string `json:"handoff_url"`
	// Need is NeedDecide or NeedDo; decide and empty render nothing. Reason and Restart are
	// rendered only when set, as is Kind.
	Need    string `json:"need,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Restart string `json:"restart,omitempty"`
	Kind    string `json:"kind,omitempty"`
}

// CleanFields is f as RenderQuestion writes it and ParseQuestion reads it back: every text
// cleaned, an empty phase `?`, at most MaxQuestions questions and len(Letters) options each.
// The slices are never nil.
func CleanFields(f QuestionFields) QuestionFields {
	phase := f.Phase
	if phase == "" {
		phase = "?"
	}
	out := QuestionFields{
		Phase:     clean(phase),
		Task:      clean(f.Task),
		Where:     clean(f.Where),
		What:      clean(f.What),
		Commands:  []string{},
		Questions: []Question{},
	}
	for _, c := range f.Commands {
		if strings.TrimSpace(c) != "" {
			out.Commands = append(out.Commands, c)
		}
	}
	for _, q := range f.Questions[:min(len(f.Questions), MaxQuestions)] {
		cq := Question{Question: clean(q.Question), Options: []Option{}}
		for _, o := range q.Options[:min(len(q.Options), len(Letters))] {
			cq.Options = append(cq.Options, Option{Text: clean(o.Text), Recommended: o.Recommended})
		}
		out.Questions = append(out.Questions, cq)
	}
	return out
}

// runYourself is the run-yourself block: each command its own code block, empty without commands.
func runYourself(commands []string, language string) []string {
	var lines []string
	for _, command := range commands {
		if strings.TrimSpace(command) == "" {
			continue
		}
		if lines == nil {
			lines = []string{"", Heading("question_run_yourself", language)}
		}
		lines = append(lines, "")
		lines = append(lines, codeBlock(command)...)
	}
	if lines == nil {
		return nil
	}
	return append(lines, "")
}

// RenderQuestion renders a `🤖 Question`. Several questions make a bundle: numbered, with one
// run-yourself block before question 1.
func RenderQuestion(m QuestionMeta, f QuestionFields, language string) string {
	h := func(key string) string { return Heading(key, language) }
	phase := f.Phase
	if phase == "" {
		phase = "?"
	}
	top := fmt.Sprintf("%s %s · #%d %s ([link](%s)) · %s %s",
		Robot, h("kind_question"), m.Issue, m.Title, m.IssueURL, h("question_phase"), clean(phase))
	if f.Task != "" {
		top += " · " + h("question_task") + " " + clean(f.Task)
	}
	if m.Need == NeedDo {
		top += "\nneed: " + NeedDo
	}
	if m.Reason != "" {
		top += "\nreason: " + strings.Join(strings.Fields(m.Reason), " ")
	}
	if m.Restart != "" {
		top += "\nrestart: " + strings.Join(strings.Fields(m.Restart), " ")
	}
	if m.Kind != "" {
		top += "\nkind: " + strings.Join(strings.Fields(m.Kind), " ")
	}
	questions := f.Questions[:min(len(f.Questions), MaxQuestions)]
	if len(questions) == 0 {
		questions = []Question{{}}
	}
	bundle := len(questions) > 1
	lines := []string{
		top,
		"",
		"**" + h("question_where") + ":** " + clean(f.Where),
		"**" + h("question_what") + ":** " + clean(f.What),
	}
	// One run-yourself block for the whole comment: with one question below the question
	// line, with a bundle before question 1.
	block := runYourself(f.Commands, language)
	if bundle {
		lines = append(lines, block...)
	}
	for i, q := range questions {
		prefix, label := "", h("question_label")
		if bundle {
			prefix = fmt.Sprint(i + 1)
			label += " " + prefix
			if i > 0 {
				// Without a blank line, question n continues the previous option.
				lines = append(lines, "")
			}
		}
		lines = append(lines, "**"+label+":** "+clean(q.Question))
		if !bundle {
			lines = append(lines, block...)
		}
		for j, o := range q.Options[:min(len(q.Options), len(Letters))] {
			line := "- **" + prefix + string(Letters[j]) + ")** " + clean(o.Text)
			if o.Recommended {
				line += " " + h("question_recommended")
			}
			lines = append(lines, line)
		}
	}
	lines = append(lines, "", h("question_close"))
	if bundle {
		lines = append(lines, h("question_bundle_hint"))
	}
	// A question without a session (a hands question that restarts by key) has no footer.
	if m.Session == "" {
		return strings.Join(lines, "\n")
	}
	handoff, worktree := "", ""
	if m.HandoffURL != "" {
		handoff = "handoff " + m.HandoffURL
	}
	if m.Worktree != "" {
		worktree = "worktree " + m.Worktree
	}
	lines = append(lines, Footer(m.Session, worktree, handoff))
	return strings.Join(lines, "\n")
}

var questionOption = regexp.MustCompile(`^- \*\*[1-4]?[a-f]\)\*\*(?: (.*))?$`)

func alternatives(key string) string {
	var parts []string
	for _, v := range Variants(key) {
		parts = append(parts, regexp.QuoteMeta(v))
	}
	return "(?:" + strings.Join(parts, "|") + ")"
}

// fieldLine matches `**<where|what|question label>[ n]:** text`; groups 1 and 2 are where and what.
var questionFieldLine = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`^\*\*(?:(` + alternatives("question_where") + `)|(` +
		alternatives("question_what") + `)|` + alternatives("question_label") +
		`(?: [1-4])?):\*\*(?: (.*))?$`)
})

var questionTop = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`^.* · ` + alternatives("question_phase") + ` (.*?)(?: · ` +
		alternatives("question_task") + ` (.*))?$`)
})

type piece struct {
	name  string
	parts []string
}

// questionPieces cuts the lines between header and close into pieces per field or option, and
// apart the commands: the content of each code block under the run-yourself line, literally.
// Inside a code block no line starts a new piece, not even one that looks like an option.
func questionPieces(lines []string) ([]piece, []string) {
	runYourselfLines := Variants("question_run_yourself")
	pieces := []piece{}
	commands := []string{}
	inFence := false
	var fence string
	var block []string
	for _, line := range lines {
		if inFence {
			if line == fence {
				commands = append(commands, strings.Join(block, "\n"))
				inFence, block = false, nil
			} else {
				block = append(block, line)
			}
			continue
		}
		open := fenceOpen.FindStringSubmatch(line)
		field := questionFieldLine().FindStringSubmatch(line)
		option := questionOption.FindStringSubmatch(line)
		switch {
		case contains(runYourselfLines, line):
			pieces = append(pieces, piece{name: "commands"})
		case open != nil && len(pieces) > 0 && pieces[len(pieces)-1].name == "commands":
			inFence, fence = true, open[1]
		case field != nil:
			name := "question"
			if field[1] != "" {
				name = "where"
			} else if field[2] != "" {
				name = "what"
			}
			pieces = append(pieces, piece{name: name, parts: []string{field[3]}})
		case option != nil:
			pieces = append(pieces, piece{name: "option", parts: []string{option[1]}})
		case len(pieces) > 0:
			last := &pieces[len(pieces)-1]
			last.parts = append(last.parts, line)
		}
	}
	return pieces, commands
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// addOption adds an option to the last question; without one, to an empty question.
func addOption(questions *[]Question, text string) {
	if len(*questions) == 0 {
		*questions = append(*questions, Question{Options: []Option{}})
	}
	recommended := false
	for _, v := range Variants("question_recommended") {
		if text == v || strings.HasSuffix(text, " "+v) {
			text = strings.TrimSpace(strings.TrimSuffix(text, v))
			recommended = true
			break
		}
	}
	last := &(*questions)[len(*questions)-1]
	last.Options = append(last.Options, Option{Text: text, Recommended: recommended})
}

// ParseQuestion is the inverse of RenderQuestion: the fields as they went in, cleaned. The
// second result is false when the comment is no `🤖 Question`. The block runs from the blank
// line after the header to the LAST close line; a blank line in free text belongs to the
// running piece, only the opening lines of a field or option start a new piece.
func ParseQuestion(body string) (QuestionFields, bool) {
	header, ok := ParseHeader(body)
	if !ok || header.Kind != KindQuestion {
		return QuestionFields{}, false
	}
	lines := strings.Split(strings.ReplaceAll(strings.TrimSpace(body), "\r\n", "\n"), "\n")
	fields := QuestionFields{Commands: []string{}, Questions: []Question{}}
	if top := questionTop().FindStringSubmatch(lines[0]); top != nil {
		fields.Phase, fields.Task = strings.TrimSpace(top[1]), strings.TrimSpace(top[2])
	}
	fields.Need, fields.Reason, fields.Restart = header.Fields["need"], header.Fields["reason"], header.Fields["restart"]
	fields.Kind = header.Fields["kind"]
	if need, old := legacyNeed[fields.Need]; old {
		fields.Need = need
	}
	closeLines := Variants("question_close")
	end := len(lines)
	for i, line := range lines {
		if contains(closeLines, strings.TrimSpace(line)) {
			end = i
		}
	}
	pieces, commands := questionPieces(lines[1:end])
	fields.Commands = commands
	for _, p := range pieces {
		text := strings.TrimSpace(strings.Join(p.parts, "\n"))
		switch p.name {
		case "commands":
		case "option":
			addOption(&fields.Questions, text)
		case "question":
			fields.Questions = append(fields.Questions, Question{Question: text, Options: []Option{}})
		case "where":
			fields.Where = text
		case "what":
			fields.What = text
		}
	}
	return fields, true
}

// PromptLimit is the largest resume prompt, in bytes, that lighthouse sends. kenn-forge refuses a
// message of more than 64 KiB after line-ending normalization ("message must not exceed 64 KiB
// after line-ending normalization", HTTP 400 validationError); the margin below it is for what
// the workplace adds around the prompt. The one place this boundary lives.
const PromptLimit = 64*1024 - 4*1024

// answerHeadMax is the most of a too-large answer that still goes into the prompt, as its begin.
const answerHeadMax = 2000

// AnswerPrompt is the resume prompt: the question as posted, then the answer literally. The
// option letters are in the posted text; footer and close lines are for the human and stay out.
// An answer that would bring the prompt over PromptLimit goes in as its begin only, followed by
// a pointer to the comment (answerRef: its URL or id) that holds it whole.
func AnswerPrompt(question, answer, answerRef string) string {
	head := postedQuestion(question) + "\n\nThe user's answer:\n\n"
	answer = strings.TrimSpace(answer)
	if len(head)+len(answer) <= PromptLimit {
		return head + answer
	}
	const pointer = "\n\n[The answer is too large for this prompt and is cut off here. Read the full answer in comment %s with `lighthouse forge issue view <nr> --comments` before you go on.]"
	room := PromptLimit - len(head) - len(pointer) - len(answerRef)
	room = min(room, answerHeadMax)
	return head + truncateUTF8(answer, max(room, 0)) + fmt.Sprintf(pointer, answerRef)
}

// AgentAnswerPrompt is the resume prompt after the controller's agent answered the question: the
// question as posted, then the 🤖 Decision of the agent as the answer, with the recommended options
// it adopted (taken, one line per sub-question).
func AgentAnswerPrompt(question, taken string) string {
	return postedQuestion(question) + "\n\nNo human answered it. The controller's agent adopted the " +
		"recommended option of every sub-question, in a 🤖 Decision on the issue (answer: recommended). " +
		"That Decision is your answer:\n\n" + strings.TrimSpace(taken)
}

// postedQuestion is the head of a resume prompt: the question as posted, without the footer and
// the close lines, which are for the human.
func postedQuestion(question string) string {
	forHuman := append(Variants("question_close"), Variants("question_bundle_hint")...)
	var kept []string
	for _, line := range strings.Split(strings.TrimSpace(question), "\n") {
		if strings.HasPrefix(line, "<sub>") || contains(forHuman, strings.TrimSpace(line)) {
			continue
		}
		kept = append(kept, line)
	}
	return "Your question stands on the issue like this; the controller added the option letters:\n\n" +
		strings.TrimSpace(strings.Join(kept, "\n"))
}

// truncateUTF8 cuts s to at most n bytes without splitting a rune.
func truncateUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// The `point` values of a 🤖 Question that the dispatcher answers without a session. They repeat
// decision.PointWorkflowMerge, decision.PointDecisionsChange and decision.PointCIRerun, which
// protocol cannot import (decision imports protocol); a guard test in package protocol_test keeps
// them equal.
const (
	PointWorkflowMerge   = "workflow-merge"
	PointDecisionsChange = "decisions-change"
	PointCIRerun         = "ci-rerun"
)

// pointQuestion reports whether h is a 🤖 Question on point about a PR on a head.
func pointQuestion(h Header, point string) bool {
	return h.Kind == KindQuestion && h.Fields["point"] == point && h.Fields["pr"] != "" && h.Fields["head"] != ""
}

// IsPointQuestion reports whether h is a 🤖 Question on a point the dispatcher answers itself:
// workflow-merge, decisions-change or ci-rerun (which also names the red job).
func IsPointQuestion(h Header) bool {
	return pointQuestion(h, PointWorkflowMerge) || pointQuestion(h, PointDecisionsChange) ||
		(pointQuestion(h, PointCIRerun) && h.Fields["job"] != "")
}

// GrantsRights reports whether an answer to h carries rights: the pusher's Question (a sha and no
// session) and the Questions on workflow-merge and decisions-change. Only a human may answer those.
func GrantsRights(h Header) bool {
	pusher := h.Kind == KindQuestion && h.Session == "" && h.Fields["sha"] != ""
	return pusher || pointQuestion(h, PointWorkflowMerge) || pointQuestion(h, PointDecisionsChange)
}

// RenderAnswer is the text of an answer given from the UI. With options, choice holds one option
// index per sub-question and the text is one line per sub-question, "<n>. <question> → <option>";
// with a single sub-question it is the bare option text, the form tick reads on a hands Question
// (`gedaan`, `geef terug`) and the pusher's Question (`push`). Without options free is the answer.
// The result must pass IsAnswer, otherwise it is an error.
func RenderAnswer(f QuestionFields, choice []int, free string) (string, error) {
	var text string
	if hasOptions(f) {
		if len(choice) != len(f.Questions) {
			return "", fmt.Errorf("%d choices for %d questions", len(choice), len(f.Questions))
		}
		lines := make([]string, 0, len(f.Questions))
		for i, q := range f.Questions {
			c := choice[i]
			if c < 0 || c >= len(q.Options) {
				return "", fmt.Errorf("choice %d of question %d is out of range", c, i+1)
			}
			lines = append(lines, fmt.Sprintf("%d. %s → %s", i+1, q.Question, q.Options[c].Text))
		}
		text = strings.Join(lines, "\n")
		if len(f.Questions) == 1 {
			text = f.Questions[0].Options[choice[0]].Text
		}
	} else {
		text = strings.TrimSpace(free)
		if text == "" {
			return "", fmt.Errorf("an answer without options needs text")
		}
	}
	if !IsAnswer(text) {
		return "", fmt.Errorf("the answer cannot be posted as an answer: %q", text)
	}
	return text, nil
}

// hasOptions reports whether any sub-question of f offers options.
func hasOptions(f QuestionFields) bool {
	for _, q := range f.Questions {
		if len(q.Options) > 0 {
			return true
		}
	}
	return false
}
