package decision

import (
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
)

func hostWith(review string, reviewers int) *hostconfig.WorkflowPush {
	h := &hostconfig.WorkflowPush{Review: review}
	for range reviewers {
		h.Reviewers = append(h.Reviewers, hostconfig.Reviewer{Topic: "secrets"})
	}
	return h
}

func mustSettings(t *testing.T, toml string) Settings {
	t.Helper()
	s, err := ParseSettings([]byte(toml))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// Red when a default changes: the derived push default, merge rule, decisions-change human.
func TestEffectiveDefaults(t *testing.T) {
	var s Settings
	cases := []struct {
		point string
		host  *hostconfig.WorkflowPush
		want  DeciderKind
	}{
		{PointWorkflowPush, hostWith(hostconfig.ReviewShadow, 1), KindHuman},
		{PointWorkflowPush, hostWith(hostconfig.ReviewEnforce, 1), KindAgent},
		{PointWorkflowPush, nil, KindHuman},
		{PointWorkflowMerge, nil, KindRule},
		{PointDecisionsChange, nil, KindHuman},
	}
	for _, c := range cases {
		got, err := Effective(c.point, s, c.host, nil)
		if got != c.want || err != nil {
			t.Errorf("Effective(%s) = %s, %v; want %s", c.point, got, err, c.want)
		}
	}
}

// Red when Effective lets host.toml review win over the setting, or ReviewConflict stops naming both.
func TestEffectiveSettingWins(t *testing.T) {
	s := mustSettings(t, "[decisions.workflow-push]\ndecider = \"rule\"\n")
	host := hostWith(hostconfig.ReviewEnforce, 1)
	if got, err := Effective(PointWorkflowPush, s, host, nil); got != KindRule || err != nil {
		t.Errorf("Effective = %s, %v; want rule", got, err)
	}
	msg, ok := ReviewConflict(s, host)
	if !ok || msg != "workflow-push: lighthouse.toml says rule, host.toml review says enforce" {
		t.Errorf("ReviewConflict = %q, %v", msg, ok)
	}
	if _, ok := ReviewConflict(Settings{}, host); ok {
		t.Error("conflict without a setting")
	}
	if _, ok := ReviewConflict(s, hostWith(hostconfig.ReviewShadow, 1)); ok {
		t.Error("conflict under shadow")
	}
}

// Red when a fault in a point falls back to its default instead of human, or loses the point name.
func TestEffectivePointErrorFallsBackToHuman(t *testing.T) {
	cases := map[string]struct {
		toml, point string
		host        *hostconfig.WorkflowPush
	}{
		"classifier":      {"[decisions.workflow-merge]\ndecider = \"classifier\"\n", PointWorkflowMerge, nil},
		"unknown decider": {"[decisions.workflow-merge]\ndecider = \"robot\"\n", PointWorkflowMerge, nil},
		"no decider":      {"[decisions.workflow-merge]\n", PointWorkflowMerge, nil},
		"agent no reviewers": {"[decisions.workflow-merge]\ndecider = \"agent\"\n", PointWorkflowMerge,
			hostWith(hostconfig.ReviewShadow, 0)},
		"not settable":  {"[decisions.decisions-change]\ndecider = \"rule\"\n", PointDecisionsChange, nil},
		"unknown point": {"[decisions.unknown]\ndecider = \"rule\"\n", "unknown", nil},
	}
	for name, c := range cases {
		got, err := Effective(c.point, mustSettings(t, c.toml), c.host, nil)
		if got != KindHuman || err == nil || !strings.Contains(err.Error(), c.point) {
			t.Errorf("%s: Effective = %s, %v; want human and an error naming %s", name, got, err, c.point)
		}
	}
	// One bad point must not hide a good one.
	s := mustSettings(t, "[decisions.workflow-merge]\ndecider = \"robot\"\n[decisions.workflow-push]\ndecider = \"rule\"\n")
	if got, err := Effective(PointWorkflowPush, s, nil, nil); got != KindRule || err != nil {
		t.Errorf("good point = %s, %v", got, err)
	}
}

// Red when ParseSettings tolerates invalid TOML or errors on a file without [decisions].
func TestParseSettingsBadToml(t *testing.T) {
	if _, err := ParseSettings([]byte("[decisions")); err == nil {
		t.Error("bad TOML gave no error")
	}
	s, err := ParseSettings([]byte("[project]\nlanguage = \"nl\"\n"))
	if err != nil || len(s.Deciders) != 0 || len(s.Errs) != 0 {
		t.Errorf("no [decisions] = %+v, %v", s, err)
	}
}

// Red when Effective rejects a valid explicit agent (with reviewers) or human, or rewrites it.
func TestEffectiveExplicitDecider(t *testing.T) {
	agent := mustSettings(t, "[decisions.workflow-merge]\ndecider = \"agent\"\n")
	if got, err := Effective(PointWorkflowMerge, agent, hostWith(hostconfig.ReviewShadow, 1), nil); got != KindAgent || err != nil {
		t.Errorf("agent = %s, %v", got, err)
	}
	human := mustSettings(t, "[decisions.workflow-merge]\ndecider = \"human\"\n")
	if got, err := Effective(PointWorkflowMerge, human, nil, nil); got != KindHuman || err != nil {
		t.Errorf("human = %s, %v", got, err)
	}
}

// Red when ci-rerun stops defaulting to rule, or a fault in it stops falling back to human (a Question is the safe side).
func TestEffectiveCIRerun(t *testing.T) {
	if got, err := Effective(PointCIRerun, Settings{}, nil, nil); got != KindRule || err != nil {
		t.Errorf("default = %s, %v; want rule", got, err)
	}
	s := mustSettings(t, "[decisions.ci-rerun]\ndecider = \"human\"\n")
	if got, err := Effective(PointCIRerun, s, nil, nil); got != KindHuman || err != nil {
		t.Errorf("human = %s, %v", got, err)
	}
	s = mustSettings(t, "[decisions.ci-rerun]\ndecider = \"agent\"\n")
	if s.Errs[PointCIRerun] == nil {
		t.Error("ParseSettings accepted agent for ci-rerun")
	}
	got, err := Effective(PointCIRerun, s, nil, nil)
	if got != KindHuman || err == nil || !strings.Contains(err.Error(), PointCIRerun) {
		t.Errorf("agent = %s, %v; want human and an error naming ci-rerun", got, err)
	}
}

// Red when the question point checks the reviewers instead of the question judge, loses its
// fault line, or when workflow-push and workflow-merge stop needing reviewers.
func TestEffectiveQuestionAgentNeedsJudge(t *testing.T) {
	judge := &hostconfig.QuestionJudge{}
	const fault = "question: decider agent needs [dispatch.question_judge] in host.toml"
	cases := []struct {
		name, point, toml string
		host              *hostconfig.WorkflowPush
		judge             *hostconfig.QuestionJudge
		want              DeciderKind
		wantErr           string // "" means no error; "any" means some error
	}{
		{"with judge", PointQuestion, "question", hostWith(hostconfig.ReviewShadow, 0), judge, KindAgent, ""},
		{"nil host no judge", PointQuestion, "question", nil, nil, KindHuman, fault},
		{"reviewers only", PointQuestion, "question", hostWith(hostconfig.ReviewShadow, 1), nil, KindHuman, fault},
		{"push with only a judge", PointWorkflowPush, "workflow-push", nil, judge, KindHuman, "any"},
		{"merge with only a judge", PointWorkflowMerge, "workflow-merge", nil, judge, KindHuman, "any"},
		{"no setting", PointQuestion, "", nil, nil, KindHuman, ""},
	}
	for _, c := range cases {
		var s Settings
		if c.toml != "" {
			s = mustSettings(t, "[decisions."+c.toml+"]\ndecider = \"agent\"\n")
		}
		got, err := Effective(c.point, s, c.host, c.judge)
		bad := got != c.want || (c.wantErr == "") != (err == nil) ||
			(c.wantErr != "" && c.wantErr != "any" && err.Error() != c.wantErr)
		if bad {
			t.Errorf("%s: Effective = %s, %v; want %s, error %q", c.name, got, err, c.want, c.wantErr)
		}
	}
}

// Red when an unset resume point stops being human.
func TestResumeEffectiveWithoutSettingIsHuman(t *testing.T) {
	if got, err := Effective(PointResume, Settings{}, nil, nil); got != KindHuman || err != nil {
		t.Errorf("Effective = %s, %v; want human, nil", got, err)
	}
}

// Red when the resume point checks the reviewers instead of the question judge.
func TestResumeAgentNeedsQuestionJudge(t *testing.T) {
	s := mustSettings(t, "[decisions.resume]\ndecider = \"agent\"\n")
	got, err := Effective(PointResume, s, hostWith(hostconfig.ReviewShadow, 1), nil)
	const fault = "resume: decider agent needs [dispatch.question_judge] in host.toml"
	if got != KindHuman || err == nil || err.Error() != fault {
		t.Errorf("no judge: %s, %v; want human, %q", got, err, fault)
	}
	got, err = Effective(PointResume, s, nil, &hostconfig.QuestionJudge{})
	if got != KindAgent || err != nil {
		t.Errorf("judge: %s, %v; want agent, nil", got, err)
	}
}

// Red when the permission point checks the reviewers instead of the question judge.
func TestPermissionAgentNeedsQuestionJudge(t *testing.T) {
	s := mustSettings(t, "[decisions.permission]\ndecider = \"agent\"\n")
	got, err := Effective(PointPermission, s, hostWith(hostconfig.ReviewShadow, 1), nil)
	const fault = "permission: decider agent needs [dispatch.question_judge] in host.toml"
	if got != KindHuman || err == nil || err.Error() != fault {
		t.Errorf("no judge: %s, %v; want human, %q", got, err, fault)
	}
	if got, err := Effective(PointPermission, Settings{}, nil, nil); got != KindHuman || err != nil {
		t.Errorf("unset: %s, %v; want human, nil", got, err)
	}
	if got, err := Effective(PointPermission, s, nil, &hostconfig.QuestionJudge{}); got != KindAgent || err != nil {
		t.Errorf("judge: %s, %v; want agent, nil", got, err)
	}
}

// Red when the permission point accepts a rule decider.
func TestPermissionRuleDeciderIsRefused(t *testing.T) {
	s := mustSettings(t, "[decisions.permission]\ndecider = \"rule\"\n")
	got, err := Effective(PointPermission, s, nil, &hostconfig.QuestionJudge{})
	if got != KindHuman || err == nil || !strings.Contains(err.Error(), "permission: decider \"rule\" is not one of") {
		t.Errorf("rule: %s, %v; want human and a refusal", got, err)
	}
}
