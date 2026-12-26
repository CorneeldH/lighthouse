package decision

import (
	"fmt"
	"slices"

	"github.com/BurntSushi/toml"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
)

// Settings is the [decisions] table of lighthouse.toml. A point with a fault is in Errs and not
// in Deciders: one bad point never hides the others.
type Settings struct {
	Deciders map[string]DeciderKind
	Errs     map[string]error
}

// ParseSettings reads the [decisions] table. Invalid TOML is an error for the whole file; a file
// without the table gives empty Settings.
func ParseSettings(data []byte) (Settings, error) {
	var doc struct {
		Decisions map[string]toml.Primitive `toml:"decisions"`
	}
	md, err := toml.Decode(string(data), &doc)
	if err != nil {
		return Settings{}, fmt.Errorf("decisions: %w", err)
	}
	s := Settings{Deciders: map[string]DeciderKind{}, Errs: map[string]error{}}
	for name, prim := range doc.Decisions {
		kind, err := parsePoint(md, name, prim)
		if err != nil {
			s.Errs[name] = err
			continue
		}
		s.Deciders[name] = kind
	}
	return s, nil
}

// parsePoint reads and validates the entry of one point.
func parsePoint(md toml.MetaData, name string, prim toml.Primitive) (DeciderKind, error) {
	point, ok := Lookup(name)
	if !ok {
		return "", fmt.Errorf("%s: unknown decision point", name)
	}
	if !point.Settable {
		return "", fmt.Errorf("%s: this point cannot be set", name)
	}
	var entry struct {
		Decider *string `toml:"decider"`
	}
	if err := md.PrimitiveDecode(prim, &entry); err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	if entry.Decider == nil {
		return "", fmt.Errorf("%s: decider is missing", name)
	}
	kind := DeciderKind(*entry.Decider)
	if !slices.Contains(point.Allowed, kind) {
		return "", fmt.Errorf("%s: decider %q is not one of %v", name, *entry.Decider, point.Allowed)
	}
	return kind, nil
}

// Effective is the decider of a point. A fault in the setting of the point (or an agent without
// reviewers, or a question agent without a judge) gives KindHuman and an error naming the point.
// Without a setting the default applies; for workflow-push it is derived from host.toml: agent
// under review=enforce, else human.
func Effective(point string, s Settings, host *hostconfig.WorkflowPush,
	judge *hostconfig.QuestionJudge) (DeciderKind, error) {
	p, ok := Lookup(point)
	if !ok {
		return KindHuman, fmt.Errorf("%s: unknown decision point", point)
	}
	if err := s.Errs[point]; err != nil {
		return KindHuman, err
	}
	if kind, set := s.Deciders[point]; set {
		if kind == KindAgent {
			if err := agentProvider(point, host, judge); err != nil {
				return KindHuman, err
			}
		}
		return kind, nil
	}
	if p.Default != "" {
		return p.Default, nil
	}
	if host != nil && host.Review == hostconfig.ReviewEnforce {
		return KindAgent, nil
	}
	return KindHuman, nil
}

// agentProvider checks that an agent decider of point has what runs it: the question judge for
// the question, resume and permission points, the reviewers of host.toml for every other point.
func agentProvider(point string, host *hostconfig.WorkflowPush, judge *hostconfig.QuestionJudge) error {
	if point == PointQuestion || point == PointResume || point == PointPermission {
		if judge == nil {
			return fmt.Errorf("%s: decider agent needs [dispatch.question_judge] in host.toml", point)
		}
		return nil
	}
	if host == nil || len(host.Reviewers) == 0 {
		return fmt.Errorf("%s: decider agent needs reviewers in host.toml", point)
	}
	return nil
}

// ReviewConflict reports a workflow-push setting that contradicts host.toml review=enforce, which
// would run the agent reviewers. The message names both sides.
func ReviewConflict(s Settings, host *hostconfig.WorkflowPush) (string, bool) {
	kind, set := s.Deciders[PointWorkflowPush]
	if !set || host == nil || host.Review != hostconfig.ReviewEnforce || kind == KindAgent {
		return "", false
	}
	return fmt.Sprintf("%s: lighthouse.toml says %s, host.toml review says %s",
		PointWorkflowPush, kind, hostconfig.ReviewEnforce), true
}
