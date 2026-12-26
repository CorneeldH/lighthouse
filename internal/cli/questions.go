package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/automemory"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/questionright"
	"github.com/CorneeldH/lighthouse/internal/questionstat"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/store"
)

// questionsEnv is what `lighthouse questions measure|rights` takes from its surroundings, so a
// test can replace it.
type questionsEnv struct {
	Cwd    string // its git top holds lighthouse.toml
	Getenv func(string) string
	Home   string
	// Classifier nil is the claude classifier.
	Classifier questionstat.Classifier
	// IssueComments returns the comments of every issue of the repo at root, one slice per issue;
	// nil is the forge of lighthouse.toml.
	IssueComments func(ctx context.Context, root string) ([][]protocol.Comment, error)
	// OpenDB nil is the shared lighthouse.db of the state directory.
	OpenDB func(ctx context.Context) (*store.Store, error)
	Now    func() time.Time // nil is time.Now
}

func defaultQuestionsEnv() questionsEnv {
	cwd, _ := os.Getwd()
	home, _ := os.UserHomeDir()
	return questionsEnv{Cwd: cwd, Getenv: os.Getenv, Home: home}
}

func (e questionsEnv) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

func (e questionsEnv) openDB(ctx context.Context) (*store.Store, error) {
	if e.OpenDB != nil {
		return e.OpenDB(ctx)
	}
	path, err := store.DefaultPath()
	if err != nil {
		return nil, err
	}
	return store.OpenShared(ctx, path)
}

// measureFlags are the flags of `questions measure`.
type measureFlags struct {
	transcripts   string
	issueComments bool
	sample        int
	chatSample    int
	sampleFile    string
	writeScores   bool
}

// sampleSeed is the fixed seed of --sample: the same data give the same rows.
const sampleSeed = 877

func newQuestionsMeasureCommand(env questionsEnv) *cobra.Command {
	var f measureFlags
	cmd := &cobra.Command{
		Annotations: agentNotes(annJSON, "it prints counts per kind and outcome as plain text; the verdict is a word per kind; --write-scores writes only controller questions"),
		Use:         "measure [--transcripts DIR] [--issue-comments] [--sample N] [--chat-sample N] [--sample-file F] [--write-scores]",
		Short:       "Measure how often the recommended choice of a question wins, per kind of question",
		Example:     "  lighthouse questions measure --transcripts ~/.claude/projects --issue-comments --sample 20",
		Long: "Read the AskUserQuestion calls of Claude Code transcripts (--transcripts, default the projects\n" +
			"directory of the Claude config) and, with --issue-comments, the controller questions of the\n" +
			"issues of this repo with the answer below them. Each sub-question is placed in a kind\n" +
			"(technical, interaction, model, or unknown) by a claude call with a fixed prompt. Prints only\n" +
			"counts per kind and outcome, a verdict per kind, and row numbers: never a question, an\n" +
			"option or an answer. --sample N lists N own_text rows to check by hand; --sample-file F\n" +
			"holds the verdicts (`<id><TAB>agree|disagree`); --chat-sample N counts preference phrases in\n" +
			"N transcripts; --write-scores records the scores question.recommendation and question.answer\n" +
			"(idempotent; only controller questions, which belong to this repo, are written, never transcript\n" +
			"questions, which may belong to another repo).\n\n" +
			"Exit: 0 measured | 1 a read, forge or database error (a classifier error counts the item as unknown) | 2 wrong usage.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := runQuestionsMeasure(cmd.Context(), env, f, cmd.OutOrStdout()); err != nil {
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "questions measure: %v\n", err)
				return &exitError{code: 1}
			}
			return nil
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	fl := cmd.Flags()
	fl.StringVar(&f.transcripts, "transcripts", "", "directory of the transcripts (default <Claude config>/projects)")
	fl.BoolVar(&f.issueComments, "issue-comments", false, "also read the controller questions of the issues of this repo")
	fl.IntVar(&f.sample, "sample", 0, "list N own_text rows to check by hand")
	fl.IntVar(&f.chatSample, "chat-sample", 0, "count preference phrases in N transcripts")
	fl.StringVar(&f.sampleFile, "sample-file", "", "file with a verdict per own_text row")
	fl.BoolVar(&f.writeScores, "write-scores", false, "record the scores of the classified questions")
	return cmd
}

func newQuestionsRightsCommand(env questionsEnv) *cobra.Command {
	return &cobra.Command{
		Annotations: agentNotes(annJSON, "it prints one `<kind> ask|self` line per kind; the line is the structure"),
		Use:         "rights",
		Short:       "Print who decides per kind of question: ask the human or self",
		Example:     "  lighthouse questions rights",
		Long: "Print `<kind> ask|self` per line for technical, interaction and model, from the\n" +
			"[question_rights] table of lighthouse.toml. A kind that is not set, or has an invalid value, is\n" +
			"ask; a note on stderr names the kind.\n\n" +
			"Exit: 0 printed, also when a value is invalid | 2 wrong usage.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runRights(env, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
}

var rightKinds = []questionright.Kind{questionright.KindTechnical, questionright.KindInteraction, questionright.KindModel}

func runRights(env questionsEnv, out, errOut io.Writer) error {
	data, err := os.ReadFile(filepath.Join(askRoot(env.Cwd), "lighthouse.toml"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		_, _ = fmt.Fprintf(errOut, "questions rights: %v; all kinds ask\n", err)
	}
	s, err := questionright.ParseSettings(data)
	if err != nil {
		_, _ = fmt.Fprintf(errOut, "questions rights: %v; all kinds ask\n", err)
	}
	for _, e := range s.Errs {
		_, _ = fmt.Fprintf(errOut, "questions rights: %v; ask\n", e)
	}
	for _, k := range rightKinds {
		if _, werr := fmt.Fprintf(out, "%s %s\n", k, s.Effective(k)); werr != nil {
			return werr
		}
	}
	return nil
}

// classifier is the classifier of env: claude with the user's judge settings by default.
func (e questionsEnv) classifier() (questionstat.Classifier, error) {
	if e.Classifier != nil {
		return e.Classifier, nil
	}
	cfg, err := loadJudgeConfig(judgeSettingsPath(e.Getenv))
	if err != nil {
		return nil, err
	}
	return newClaudeClassifier(cfg, tickEnv{Getenv: e.Getenv}.cleanJudgeEnv, nil), nil
}

func (e questionsEnv) transcriptsDir(f measureFlags) string {
	if f.transcripts != "" {
		return f.transcripts
	}
	return filepath.Join(automemory.ConfigDir(e.Getenv, e.Home), "projects")
}

// readItems reads the transcripts and, when asked, the controller questions.
func (e questionsEnv) readItems(ctx context.Context, f measureFlags) ([]questionstat.Item, error) {
	items, err := questionstat.ReadTranscripts(e.transcriptsDir(f))
	if err != nil {
		return nil, err
	}
	if !f.issueComments {
		return items, nil
	}
	read := e.IssueComments
	if read == nil {
		read = e.forgeIssueComments
	}
	perIssue, err := read(ctx, askRoot(e.Cwd))
	if err != nil {
		return nil, err
	}
	for _, comments := range perIssue {
		items = append(items, questionstat.ReadControllerQuestions(comments)...)
	}
	return items, nil
}

// forgeIssueComments reads the comments of every issue (open, and closed since the epoch) of the
// repo in root from its forge.
func (e questionsEnv) forgeIssueComments(ctx context.Context, root string) ([][]protocol.Comment, error) {
	repo, err := repoconfig.Load(root)
	if err != nil {
		return nil, err
	}
	rf, err := askOpener(askEnv{Getenv: e.Getenv, TokenFallback: forgeTokenFallback}).forRepo(ctx, repo)
	if err != nil {
		return nil, err
	}
	issues, err := rf.OpenIssues(ctx)
	if err != nil {
		return nil, err
	}
	closed, err := rf.ClosedIssues(ctx, time.Unix(0, 0), e.now())
	if err != nil {
		return nil, err
	}
	var out [][]protocol.Comment
	for _, is := range append(issues, closed...) {
		if is.Comments == 0 {
			continue
		}
		cs, err := rf.Comments(ctx, is.Number)
		if err != nil {
			return nil, err
		}
		out = append(out, cs)
	}
	return out, nil
}

func readSampleFile(path string) (map[string]bool, error) {
	if path == "" {
		return nil, nil
	}
	fh, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = fh.Close() }()
	return questionstat.ParseSampleFile(fh)
}

// memoClassifier answers from kinds, filled once per item before the aggregation.
type memoClassifier map[string]questionstat.Kind

func (m memoClassifier) Classify(_ context.Context, it questionstat.Item) (questionstat.Kind, error) {
	return m[it.ID], nil
}

// classifyAll classifies every item once; an error is unknown.
func classifyAll(ctx context.Context, c questionstat.Classifier, items []questionstat.Item) memoClassifier {
	kinds := memoClassifier{}
	for _, it := range items {
		k, err := c.Classify(ctx, it)
		if err != nil {
			k = questionstat.KindUnknown
		}
		kinds[it.ID] = k
	}
	return kinds
}

func runQuestionsMeasure(ctx context.Context, env questionsEnv, f measureFlags, out io.Writer) error {
	items, err := env.readItems(ctx, f)
	if err != nil {
		return err
	}
	sample, err := readSampleFile(f.sampleFile)
	if err != nil {
		return err
	}
	c, err := env.classifier()
	if err != nil {
		return err
	}
	kinds := classifyAll(ctx, c, items)
	report := questionstat.Aggregate(items, kinds, sample)
	if err := renderMeasure(out, report, items, f.sample); err != nil {
		return err
	}
	if f.chatSample > 0 {
		share, err := readChatShare(env.transcriptsDir(f), f.chatSample)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(out, "chat_sample: transcripts=%d messages=%d preference=%d share=%d%%\n",
			share.Transcripts, share.Messages, share.Preference, share.Percent())
	}
	if !f.writeScores {
		return nil
	}
	slug := repoconfig.LenientSlug(askRoot(env.Cwd))
	n, err := writeQuestionScores(ctx, env.openDB, slug, items, kinds, env.now())
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "scores_written: %d\n", n)
	return err
}
