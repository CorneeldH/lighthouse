package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/questionright"
)

// kindMixed is the header kind of a bundle whose questions differ in kind; it is never a right
// and the measurement does not count it.
const kindMixed = "mixed"

// askKinds is the --kind of each question, "" when a question has none. A --kind before the
// first --question, a second one for the same question or a value that is no question kind is
// an error.
func askKinds(steps []askStep) ([]string, error) {
	var kinds []string
	for _, s := range steps {
		switch s.flag {
		case "question":
			kinds = append(kinds, "")
		case "kind":
			if len(kinds) == 0 {
				return nil, errors.New("--kind before the first --question")
			}
			n := len(kinds)
			if kinds[n-1] != "" {
				return nil, fmt.Errorf("question %d: --kind given twice", n)
			}
			if !validAskKind(s.value) {
				return nil, fmt.Errorf("question %d: --kind %q is none of technical, interaction, model", n, s.value)
			}
			kinds[n-1] = s.value
		}
	}
	return kinds, nil
}

func validAskKind(v string) bool { return slices.Contains(rightKinds, questionright.Kind(v)) }

// headerKind is the kind of the Question message: the kind the questions share, kindMixed when
// they differ, "" when none has one.
func headerKind(kinds []string) string {
	if len(kinds) == 0 {
		return ""
	}
	for _, k := range kinds[1:] {
		if k != kinds[0] {
			return kindMixed
		}
	}
	return kinds[0]
}

// loadRightSettings reads [question_rights] from lighthouse.toml at root. A missing file, bad
// TOML or a bad kind gives the default (ask) and a note on errOut, never a failure.
func loadRightSettings(root string, errOut io.Writer) questionright.Settings {
	data, err := os.ReadFile(filepath.Join(root, "lighthouse.toml"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		_, _ = fmt.Fprintf(errOut, "lighthouse ask: %v; every kind asks\n", err)
	}
	s, err := questionright.ParseSettings(data)
	if err != nil {
		_, _ = fmt.Fprintf(errOut, "lighthouse ask: %v; every kind asks\n", err)
	}
	for k, e := range s.Errs {
		_, _ = fmt.Fprintf(errOut, "lighthouse ask: question_rights %s: %v; asks\n", k, e)
	}
	return s
}

// checkAskRights refuses a call whose questions include a kind the agent decides itself.
func checkAskRights(kinds []string, s questionright.Settings) error {
	for _, k := range kinds {
		if k != "" && s.Effective(questionright.Kind(k)) == questionright.RightSelf {
			return fmt.Errorf("nothing posted: kind %s is decided by the agent; record it under \"Zelf beslist\" in the spec", k)
		}
	}
	return nil
}

// withKind sets the kind of the Question message on the fields as they read back.
func withKind(want protocol.QuestionFields, kind string) protocol.QuestionFields {
	want.Kind = strings.TrimSpace(kind)
	return want
}

// askPrepare builds the fields and the kind of each question from the flags and refuses a
// call that has a bad shape or a kind the agent decides itself. Every error ends in
// "nothing posted".
func askPrepare(in askInput, root string, errOut io.Writer) (protocol.QuestionFields, []string, error) {
	kinds, err := askKinds(in.steps)
	if err != nil {
		return protocol.QuestionFields{}, nil, fmt.Errorf("%w; nothing posted", err)
	}
	fields, err := askFields(in)
	if err != nil {
		return fields, nil, fmt.Errorf("%w; nothing posted", err)
	}
	return fields, kinds, checkAskRights(kinds, loadRightSettings(root, errOut))
}
