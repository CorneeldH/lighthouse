// Package questionright holds the decision right per question kind: who answers a question of a
// given kind, the human (ask) or the agent itself (self).
package questionright

import (
	"fmt"

	"github.com/BurntSushi/toml"
)

// Kind is the kind of a question.
type Kind string

// Right says who answers a question of a kind.
type Right string

const (
	KindTechnical   Kind = "technical"
	KindInteraction Kind = "interaction"
	KindModel       Kind = "model"

	RightAsk  Right = "ask"
	RightSelf Right = "self"
)

var kinds = []Kind{KindTechnical, KindInteraction, KindModel}

// Settings is the [question_rights] table of lighthouse.toml. A kind with a fault is in Errs and
// not in Rights: one bad kind never hides the others.
type Settings struct {
	Rights map[Kind]Right
	Errs   map[Kind]error
}

// ParseSettings reads the [question_rights] table. Invalid TOML is an error for the whole file; a
// file without the table gives empty Settings.
func ParseSettings(data []byte) (Settings, error) {
	var doc struct {
		QuestionRights map[string]toml.Primitive `toml:"question_rights"`
	}
	md, err := toml.Decode(string(data), &doc)
	if err != nil {
		return Settings{}, fmt.Errorf("question_rights: %w", err)
	}
	s := Settings{Rights: map[Kind]Right{}, Errs: map[Kind]error{}}
	for name, prim := range doc.QuestionRights {
		k := Kind(name)
		if !validKind(k) {
			s.Errs[k] = fmt.Errorf("%s: unknown question kind", name)
			continue
		}
		var v string
		if err := md.PrimitiveDecode(prim, &v); err != nil {
			s.Errs[k] = fmt.Errorf("%s: %w", name, err)
			continue
		}
		switch r := Right(v); r {
		case RightAsk, RightSelf:
			s.Rights[k] = r
		default:
			s.Errs[k] = fmt.Errorf("%s: right %q is not one of [ask self]", name, v)
		}
	}
	return s, nil
}

func validKind(k Kind) bool {
	for _, c := range kinds {
		if c == k {
			return true
		}
	}
	return false
}

// Effective is the right for a kind. A fault or a missing setting gives RightAsk.
func (s Settings) Effective(k Kind) Right {
	if s.Errs[k] != nil {
		return RightAsk
	}
	if r, ok := s.Rights[k]; ok {
		return r
	}
	return RightAsk
}
