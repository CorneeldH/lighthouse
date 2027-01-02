// Package questionstat measures how often the recommended choice of a question wins, per kind of
// question. This file reads the two sources: the AskUserQuestion calls in Claude Code transcripts
// and the controller Questions with the human answer below them.
package questionstat

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/protocol"
)

// Kind is the kind of a question. The values mirror the keys of `[question_rights]`; this package
// keeps its own type so it does not depend on the settings package.
type Kind string

const (
	KindTechnical   Kind = "technical"
	KindInteraction Kind = "interaction"
	KindModel       Kind = "model"
	// KindUnknown is a sub-question the classifier cannot place; it counts for no kind.
	KindUnknown Kind = "unknown"
)

// Where an Item comes from.
const (
	SourceTranscript = "transcript"
	SourceController = "controller"
)

// Item is one sub-question. Question and Options stay in memory (the classifier reads them); the
// output of the measurement never contains them.
type Item struct {
	Kind        Kind
	ID          string
	Question    string
	Options     []string
	Recommended []string
	// Answer is the chosen option text, or the literal answer when it is none of the options; nil
	// when there is no answer.
	Answer *string
	Source string
	// ByAgent is true when the answer comes recognisably from an agent (protocol.IsAgentComment):
	// Answer stays nil, so it never counts as the choice of a human.
	ByAgent bool
}

var recommendedSuffix = regexp.MustCompile(`(?i)\s*\((?:recommended|aanbevolen)\)\s*$`)

// stripRecommended is label without a recommended marker, and whether it had one.
func stripRecommended(label string) (string, bool) {
	clean := recommendedSuffix.ReplaceAllString(label, "")
	return strings.TrimSpace(clean), clean != label
}

type askOption struct {
	Label string `json:"label"`
}

type askQuestion struct {
	Question string      `json:"question"`
	Options  []askOption `json:"options"`
}

type contentBlock struct {
	Type      string `json:"type"`
	ID        string `json:"id"`
	Name      string `json:"name"`
	ToolUseID string `json:"tool_use_id"`
	Input     struct {
		Questions []askQuestion `json:"questions"`
	} `json:"input"`
}

type transcriptLine struct {
	Message struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
	ToolUseResult *struct {
		Answers map[string]string `json:"answers"`
	} `json:"toolUseResult"`
}

// ReadTranscripts reads root/*/*.jsonl (the layout of ~/.claude/projects) and returns one Item
// per sub-question of every AskUserQuestion call, paired with its toolUseResult.answers. The first occurrence of a tool_use id counts, across files and within one. A
// line that is not JSON, or a result without toolUseResult, is skipped; the question then has no answer.
func ReadTranscripts(root string) ([]Item, error) {
	files, err := TranscriptFiles(root)
	if err != nil {
		return nil, err
	}
	var items []Item
	seen := map[string]bool{}
	for _, f := range files {
		got, err := readTranscript(f, seen)
		if err != nil {
			return nil, FileError(f, err)
		}
		items = append(items, got...)
	}
	return items, nil
}

// TranscriptFiles lists root/*/*.jsonl in sorted order. It reads the directories itself instead of
// using filepath.Glob: Glob takes `\`, `[` and `*` in root for pattern syntax, so a root such as
// `lh link\x` matched nothing and the measurement silently saw no transcript.
func TranscriptFiles(root string) ([]string, error) {
	dirs, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		sub, err := os.ReadDir(filepath.Join(root, d.Name()))
		if err != nil {
			continue // an unreadable project directory holds no transcript we can count
		}
		for _, e := range sub {
			if strings.HasSuffix(e.Name(), ".jsonl") {
				files = append(files, filepath.Join(root, d.Name(), e.Name()))
			}
		}
	}
	slices.Sort(files)
	return files, nil
}

// FileError names the file by its base name only: the full path and the project directory of a
// transcript do not reach an error message. The path of an *fs.PathError is dropped too.
func FileError(path string, err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		err = pe.Err
	}
	return fmt.Errorf("%s: %w", filepath.Base(path), err)
}

func readTranscript(path string, seen map[string]bool) ([]Item, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	file := strings.TrimSuffix(filepath.Base(path), ".jsonl")
	var items []Item
	pending := map[string][]int{} // tool_use id -> indexes in items
	r := bufio.NewReaderSize(f, 1<<20)
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			items = readLine(line, file, items, pending, seen)
		}
		if err == io.EOF {
			return items, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

func readLine(line []byte, file string, items []Item, pending map[string][]int, seen map[string]bool) []Item {
	var l transcriptLine
	if json.Unmarshal(line, &l) != nil {
		return items
	}
	var blocks []contentBlock
	if json.Unmarshal(l.Message.Content, &blocks) != nil {
		return items // content is a plain string, or absent
	}
	for _, b := range blocks {
		if b.Type == "tool_use" && b.Name == "AskUserQuestion" {
			if seen[b.ID] {
				continue // a resumed session copies history: the first occurrence counts
			}
			seen[b.ID] = true
			items = addAsk(items, pending, file, b)
		} else if b.Type == "tool_result" && l.ToolUseResult != nil {
			applyAnswers(items, pending, b.ToolUseID, l.ToolUseResult.Answers)
		}
	}
	return items
}

// addAsk adds one Item per sub-question of an AskUserQuestion call and notes them as pending.
func addAsk(items []Item, pending map[string][]int, file string, b contentBlock) []Item {
	for i, q := range b.Input.Questions {
		items = append(items, newTranscriptItem(file, b.ID, i, q))
		pending[b.ID] = append(pending[b.ID], len(items)-1)
	}
	return items
}

// applyAnswers gives the pending Items of toolUseID their answer, looked up by question text.
func applyAnswers(items []Item, pending map[string][]int, toolUseID string, answers map[string]string) {
	for _, idx := range pending[toolUseID] {
		if a, ok := answers[items[idx].Question]; ok {
			clean, _ := stripRecommended(a)
			items[idx].Answer = &clean
		}
	}
	delete(pending, toolUseID)
}

func newTranscriptItem(file, toolUseID string, i int, q askQuestion) Item {
	it := Item{
		Kind:     KindUnknown,
		ID:       fmt.Sprintf("t:%s:%s:%d", file, toolUseID, i),
		Question: q.Question,
		Source:   SourceTranscript,
	}
	var marked []string
	for _, o := range q.Options {
		text, rec := stripRecommended(o.Label)
		it.Options = append(it.Options, text)
		if rec {
			marked = append(marked, text)
		}
	}
	if len(marked) == 1 { // none or several marked: no recommendation
		it.Recommended = marked
	}
	return it
}

// ControllerItemID is the canonical id of sub-question j (its index in the Question comment) of
// the Question comment commentID. Every writer of a question score uses it, so one Question is
// never scored twice.
func ControllerItemID(commentID int64, j int) string {
	return fmt.Sprintf("c:%d:%d", commentID, j)
}

// ScoreSourceID is the source_id of one question score: `<repo>:<itemID>:<score>`.
func ScoreSourceID(repo, itemID, score string) string {
	return repo + ":" + itemID + ":" + score
}

// ReadControllerQuestions returns one Item per sub-question (with options) of every 🤖 Question in
// comments, oldest first. The answer is the first answer comment below the question, unless
// another Question comes first; it is read with ParseAnswer.
func ReadControllerQuestions(comments []protocol.Comment) []Item {
	var items []Item
	for i, c := range comments {
		if fields, ok := protocol.ParseQuestion(c.Body); ok {
			items = append(items, questionItems(c.ID, fields.Questions, comments[i+1:])...)
		}
	}
	return items
}

// questionItems is the Items of one Question comment. Sub-questions without options keep their
// place in the numbering (an answer's `2b` counts them) but give no Item.
func questionItems(commentID int64, qs []protocol.Question, below []protocol.Comment) []Item {
	options, withOptions := subOptions(qs)
	if !withOptions {
		return nil
	}
	return itemsOf(commentID, qs, options, answerBelow(below, options))
}

// answeredItems is the Items of one Question comment answered by the text answer.
func answeredItems(commentID int64, qs []protocol.Question, answer string) []Item {
	options, withOptions := subOptions(qs)
	text := strings.TrimSpace(answer)
	if !withOptions || text == "" {
		return nil
	}
	return itemsOf(commentID, qs, options, &foundAnswer{text: text, choices: ParseAnswer(text, options), agent: protocol.IsAgentComment(text)})
}

// subOptions is the option texts of each sub-question, and whether any has options.
func subOptions(qs []protocol.Question) ([][]string, bool) {
	options := make([][]string, len(qs))
	withOptions := false
	for j, q := range qs {
		options[j] = optionTexts(q)
		withOptions = withOptions || len(q.Options) > 0
	}
	return options, withOptions
}

// itemsOf is the Items of the sub-questions qs with options, answered by found (nil: none).
func itemsOf(commentID int64, qs []protocol.Question, options [][]string, found *foundAnswer) []Item {
	var items []Item
	for j, q := range qs {
		if len(q.Options) == 0 {
			continue
		}
		it := Item{
			Kind:        KindUnknown,
			ID:          ControllerItemID(commentID, j),
			Question:    q.Question,
			Options:     options[j],
			Recommended: recommendedOf(q),
			Source:      SourceController,
		}
		if found != nil && found.agent {
			it.ByAgent = true
		} else if found != nil {
			it.Answer = answerText(found.choices[j], options[j], found.text)
		}
		items = append(items, it)
	}
	return items
}

func optionTexts(q protocol.Question) []string {
	texts := make([]string, len(q.Options))
	for i, o := range q.Options {
		texts[i] = o.Text
	}
	return texts
}

// recommendedOf is the one marked option; none or several marked give no recommendation.
func recommendedOf(q protocol.Question) []string {
	var marked []string
	for _, o := range q.Options {
		if o.Recommended {
			marked = append(marked, o.Text)
		}
	}
	if len(marked) != 1 {
		return nil
	}
	return marked
}

type foundAnswer struct {
	text    string
	choices []Choice
	agent   bool
}

func answerBelow(rest []protocol.Comment, options [][]string) *foundAnswer {
	for _, c := range rest {
		if _, isQuestion := protocol.ParseQuestion(c.Body); isQuestion {
			return nil
		}
		if protocol.IsAnswer(c.Body) {
			return &foundAnswer{text: strings.TrimSpace(c.Body), choices: ParseAnswer(c.Body, options), agent: protocol.IsAgentComment(c.Body)}
		}
	}
	return nil
}

func answerText(c Choice, options []string, literal string) *string {
	switch c.Kind {
	case ChoiceOption:
		text := options[c.Index]
		return &text
	case ChoiceOwnText:
		return &literal
	}
	return nil
}

// ChoiceKind says what an answer makes of one sub-question.
type ChoiceKind int

const (
	// ChoiceNone: the answer says nothing about this sub-question.
	ChoiceNone ChoiceKind = iota
	// ChoiceOption: the answer picks the option at Index.
	ChoiceOption
	// ChoiceOwnText: the answer is none of the recognised forms.
	ChoiceOwnText
)

// Choice is the reading of an answer for one sub-question.
type Choice struct {
	Kind  ChoiceKind
	Index int
}

var (
	uiLine      = regexp.MustCompile(`^(\d+)\.\s.*?→\s*(.+)$`)
	letterToken = regexp.MustCompile(`^(\d*)([a-fA-F])$`)
	// letterLead is a letter at the start of an answer with an explanation after it: `a) …`,
	// `**a)** …`, `2b: …`, `a. …`. A bare letter-word without the mark (`a lot`) does not match.
	letterLead   = regexp.MustCompile(`^\**(\d*)([a-fA-F])(?:\)\**|:\**|\.\**)(?:\s|$)`)
	tokenSplitRe = regexp.MustCompile(`[,;\s]+`)
)

// ParseAnswer reads the text of a human answer into one Choice per sub-question; options holds
// the option texts of each. Recognised, in this order:
//   - the UI form of protocol.RenderAnswer, one line `<n>. <question> → <option>` per sub-question;
//   - the bare option text, with one sub-question;
//   - letters: `b` with one sub-question, `1b`, `1b, 2a` with any number (`<question><letter>`);
//   - a letter with an explanation: `a) ja, want …`, `**a)** …`, `a: …`, `2b) …`.
//
// Anything else is ChoiceOwnText for every sub-question; an empty text is ChoiceNone. A form that
// names only some sub-questions leaves the others ChoiceNone.
func ParseAnswer(text string, options [][]string) []Choice {
	out := make([]Choice, len(options))
	text = strings.TrimSpace(text)
	if text == "" || len(options) == 0 {
		return out
	}
	if parseUIForm(text, options, out) || parseBareText(text, options, out) || parseLetters(text, options, out) || parseLetterLead(text, options, out) {
		return out
	}
	for i := range out {
		out[i] = Choice{Kind: ChoiceOwnText}
	}
	return out
}

func indexOfOption(opts []string, text string) int {
	text = strings.TrimSpace(text)
	return slices.IndexFunc(opts, func(o string) bool { return strings.EqualFold(strings.TrimSpace(o), text) })
}

func parseUIForm(text string, options [][]string, out []Choice) bool {
	got := make([]Choice, len(out))
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		m := uiLine.FindStringSubmatch(line)
		if m == nil {
			return false
		}
		n, _ := strconv.Atoi(m[1])
		if n < 1 || n > len(options) {
			return false
		}
		if idx := indexOfOption(options[n-1], m[2]); idx >= 0 {
			got[n-1] = Choice{Kind: ChoiceOption, Index: idx}
		} else {
			got[n-1] = Choice{Kind: ChoiceOwnText}
		}
	}
	copy(out, got)
	return true
}

func parseBareText(text string, options [][]string, out []Choice) bool {
	if len(options) != 1 {
		return false
	}
	idx := indexOfOption(options[0], text)
	if idx < 0 {
		return false
	}
	out[0] = Choice{Kind: ChoiceOption, Index: idx}
	return true
}

func parseLetters(text string, options [][]string, out []Choice) bool {
	got := make([]Choice, len(out))
	for _, tok := range tokenSplitRe.Split(text, -1) {
		if tok == "" {
			continue
		}
		m := letterToken.FindStringSubmatch(tok)
		if m == nil {
			return false
		}
		q := 0
		if m[1] != "" {
			n, _ := strconv.Atoi(m[1])
			q = n - 1
		} else if len(options) != 1 {
			return false
		}
		opt := strings.IndexByte(protocol.Letters, strings.ToLower(m[2])[0])
		if q < 0 || q >= len(options) || opt < 0 || opt >= len(options[q]) {
			return false
		}
		got[q] = Choice{Kind: ChoiceOption, Index: opt}
	}
	copy(out, got)
	return true
}

// parseLetterLead reads the choices an answer gives as a letter and a mark, then an explanation,
// one per line: `a) …`, or `1a) …` and `2b) …` for several sub-questions. A letter without a
// number names the only sub-question and counts on the first line only. Sub-questions no line
// names stay ChoiceNone. False when no line opens so, or a letter names no option.
func parseLetterLead(text string, options [][]string, out []Choice) bool {
	got := make([]Choice, len(out))
	found := false
	for i, line := range strings.Split(text, "\n") {
		m := letterLead.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			if i == 0 {
				return false // the answer does not open with a choice
			}
			continue // a line of explanation
		}
		q, opt, ok := leadTarget(m, i == 0, options)
		if !ok {
			return false
		}
		got[q] = Choice{Kind: ChoiceOption, Index: opt}
		found = true
	}
	copy(out, got)
	return found
}

// leadTarget is the sub-question and option index a letterLead match names. A match without a
// number only names the only sub-question, and only on the first line.
func leadTarget(m []string, first bool, options [][]string) (q, opt int, ok bool) {
	if m[1] != "" {
		n, _ := strconv.Atoi(m[1])
		q = n - 1
	} else if len(options) != 1 || !first {
		return 0, 0, false
	}
	opt = strings.IndexByte(protocol.Letters, strings.ToLower(m[2])[0])
	if q < 0 || q >= len(options) || opt < 0 || opt >= len(options[q]) {
		return 0, 0, false
	}
	return q, opt, true
}

// SampleIndexes is n of the indexes 0..total-1, chosen at random with a fixed seed, ascending. n at
// or above total gives all of them.
func SampleIndexes(total, n int, seed int64) []int {
	if n >= total {
		idx := make([]int, total)
		for i := range idx {
			idx[i] = i
		}
		return idx
	}
	if n <= 0 {
		return nil
	}
	rng := rand.New(rand.NewPCG(uint64(seed), 0))
	idx := rng.Perm(total)[:n]
	slices.Sort(idx)
	return idx
}

// ChatSample is n items chosen at random, with a fixed seed, in their original order: the sample
// the human checks by hand. n at or above len(items) gives all of them; items is not changed.
func ChatSample(items []Item, n int, seed int64) []Item {
	if n >= len(items) {
		return slices.Clone(items)
	}
	idx := SampleIndexes(len(items), n, seed)
	if len(idx) == 0 {
		return nil
	}
	out := make([]Item, len(idx))
	for i, j := range idx {
		out[i] = items[j]
	}
	return out
}

// ParseSampleFile reads the --sample-file: one verdict per line, `<Item.ID>\tagree` or
// `<Item.ID>\tdisagree`. Empty lines and lines starting with # are skipped. The map holds true
// for agree (the human reads the own text as agreeing with the recommendation). An id twice, or
// any other verdict, is an error.
func ParseSampleFile(r io.Reader) (map[string]bool, error) {
	out := map[string]bool{}
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		id, verdict, ok := strings.Cut(line, "\t")
		verdict = strings.TrimSpace(verdict)
		if !ok || id == "" || (verdict != "agree" && verdict != "disagree") {
			return nil, fmt.Errorf("sample file line %d: want <id><TAB>agree|disagree", n)
		}
		if _, dup := out[id]; dup {
			return nil, fmt.Errorf("sample file line %d: id given twice", n)
		}
		out[id] = verdict == "agree"
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
