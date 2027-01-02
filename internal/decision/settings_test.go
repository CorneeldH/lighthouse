package decision

import (
	"slices"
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
}

// Red when ci-rerun stops accepting decider agent, asks reviewers instead of a judge, or runs an
// agent without a judge.
func TestCIRerunAllowsAgent(t *testing.T) {
	s := mustSettings(t, "[decisions.ci-rerun]\ndecider = \"agent\"\n")
	if s.Errs[PointCIRerun] != nil {
		t.Fatalf("ParseSettings rejected agent for ci-rerun: %v", s.Errs[PointCIRerun])
	}
	got, err := Effective(PointCIRerun, s, hostWith(hostconfig.ReviewShadow, 1), nil)
	const fault = "ci-rerun: decider agent needs [dispatch.question_judge] or [dispatch.judges.ci-rerun] in host.toml"
	if got != KindHuman || err == nil || err.Error() != fault {
		t.Errorf("no judge: %s, %v; want human, %q", got, err, fault)
	}
	got, err = Effective(PointCIRerun, s, nil, &hostconfig.QuestionJudge{})
	if got != KindAgent || err != nil {
		t.Errorf("judge: %s, %v; want agent, nil", got, err)
	}
}

// Red when the question point checks the reviewers instead of the question judge, loses its
// fault line, or when workflow-push and workflow-merge stop needing reviewers.
func TestEffectiveQuestionAgentNeedsJudge(t *testing.T) {
	judge := &hostconfig.QuestionJudge{}
	const fault = "question: decider agent needs [dispatch.question_judge] or [dispatch.judges.question] in host.toml"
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
	const fault = "resume: decider agent needs [dispatch.question_judge] or [dispatch.judges.resume] in host.toml"
	if got != KindHuman || err == nil || err.Error() != fault {
		t.Errorf("no judge: %s, %v; want human, %q", got, err, fault)
	}
	got, err = Effective(PointResume, s, nil, &hostconfig.QuestionJudge{})
	if got != KindAgent || err != nil {
		t.Errorf("judge: %s, %v; want agent, nil", got, err)
	}
}

// Red when ParseSettings drops the kinds of adopt, keeps them unsorted or duplicated, or stops
// reading decider next to kinds.
func TestParseSettingsAdoptKinds(t *testing.T) {
	s := mustSettings(t, "[decisions.adopt]\ndecider = \"agent\"\nkinds = [\"reflect\", \"architecture-scan\", \"reflect\"]\n")
	if s.Deciders[PointAdopt] != KindAgent || s.Errs[PointAdopt] != nil {
		t.Fatalf("adopt = %v, %v; want agent, no error", s.Deciders[PointAdopt], s.Errs[PointAdopt])
	}
	if want := []string{"architecture-scan", "reflect"}; !slices.Equal(s.AdoptKinds, want) {
		t.Errorf("AdoptKinds = %v, want %v", s.AdoptKinds, want)
	}
}

// Red when a kinds fault goes unreported: an unknown job, kinds on another point, an agent
// without kinds. Kinds without decider agent stays valid.
func TestParseSettingsAdoptKindsInvalid(t *testing.T) {
	cases := []struct{ name, point, toml, want string }{
		{"unknown job", "adopt", "decider = \"agent\"\nkinds = [\"design-metrics\"]", "design-metrics"},
		{"allowed set named", "adopt", "decider = \"agent\"\nkinds = [\"design-metrics\"]", "architecture-scan"},
		{"other point", "resume", "decider = \"agent\"\nkinds = [\"reflect\"]", "kinds is only for adopt"},
		{"agent without kinds", "adopt", "decider = \"agent\"", "kinds is missing"},
		{"agent empty kinds", "adopt", "decider = \"agent\"\nkinds = []", "kinds is missing"},
	}
	for _, c := range cases {
		s := mustSettings(t, "[decisions."+c.point+"]\n"+c.toml+"\n")
		err := s.Errs[c.point]
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want it to contain %q", c.name, err, c.want)
		}
	}
	s := mustSettings(t, "[decisions.adopt]\ndecider = \"human\"\nkinds = [\"reflect\"]\n")
	if s.Errs[PointAdopt] != nil || !slices.Equal(s.AdoptKinds, []string{"reflect"}) {
		t.Errorf("human with kinds: %v, %v; want valid", s.Errs[PointAdopt], s.AdoptKinds)
	}
}

// Red when adopt checks the reviewers instead of the judge, or loses the fault line.
func TestEffectiveAdoptAgentNeedsJudge(t *testing.T) {
	s := mustSettings(t, "[decisions.adopt]\ndecider = \"agent\"\nkinds = [\"reflect\"]\n")
	got, err := Effective(PointAdopt, s, hostWith(hostconfig.ReviewShadow, 1), nil)
	if got != KindHuman || err == nil ||
		!strings.Contains(err.Error(), "[dispatch.judges.adopt]") || !strings.Contains(err.Error(), "[dispatch.question_judge]") {
		t.Errorf("no judge: %s, %v; want human and an error naming [dispatch.judges.adopt] and [dispatch.question_judge]", got, err)
	}
	got, err = Effective(PointAdopt, s, nil, &hostconfig.QuestionJudge{})
	if got != KindAgent || err != nil {
		t.Errorf("judge: %s, %v; want agent, nil", got, err)
	}
}

// Red when the permission point checks the reviewers instead of the question judge.
func TestPermissionAgentNeedsQuestionJudge(t *testing.T) {
	s := mustSettings(t, "[decisions.permission]\ndecider = \"agent\"\n")
	got, err := Effective(PointPermission, s, hostWith(hostconfig.ReviewShadow, 1), nil)
	const fault = "permission: decider agent needs [dispatch.question_judge] or [dispatch.judges.permission] in host.toml"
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

// Red when the design point defaults to anything but human, also under review=enforce.
func TestEffectiveDesignDefaultsHuman(t *testing.T) {
	got, err := Effective(PointDesign, Settings{}, hostWith(hostconfig.ReviewEnforce, 1), nil)
	if got != KindHuman || err != nil {
		t.Errorf("enforce: %s, %v; want human, nil", got, err)
	}
}

// Red when the design point checks the reviewers instead of the question judge.
func TestEffectiveDesignAgentNeedsJudge(t *testing.T) {
	s := mustSettings(t, "[decisions.design]\ndecider = \"agent\"\n")
	got, err := Effective(PointDesign, s, hostWith(hostconfig.ReviewShadow, 1), nil)
	const fault = "design: decider agent needs [dispatch.question_judge] or [dispatch.judges.design] in host.toml"
	if got != KindHuman || err == nil || err.Error() != fault {
		t.Errorf("no judge: %s, %v; want human, %q", got, err, fault)
	}
	if got, err := Effective(PointDesign, s, nil, &hostconfig.QuestionJudge{}); got != KindAgent || err != nil {
		t.Errorf("judge: %s, %v; want agent, nil", got, err)
	}
}

func parseOrFatal(t *testing.T, text string) Settings {
	t.Helper()
	s, err := ParseSettings([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// Red when merge loses its rule default: a green own PR must keep merging without a setting.
func TestMergeDefaultsToRule(t *testing.T) {
	got, err := Effective(PointMerge, parseOrFatal(t, ""), nil, nil)
	if err != nil || got != KindRule {
		t.Errorf("Effective(merge) = %v, %v, want rule", got, err)
	}
}

// Red when a human setting of merge is not read.
func TestMergeHumanSetting(t *testing.T) {
	s := parseOrFatal(t, "[decisions.merge]\ndecider = \"human\"\n")
	if got, err := Effective(PointMerge, s, nil, nil); err != nil || got != KindHuman {
		t.Errorf("Effective(merge) = %v, %v, want human", got, err)
	}
}

// Red when a kind without a setting is anything but human.
func TestMergeAutoDefaultsToHumanPerKind(t *testing.T) {
	s := parseOrFatal(t, "[decisions.merge-auto.release]\ndecider = \"rule\"\n")
	for kind, want := range map[PRKind]DeciderKind{
		KindDependabot: KindHuman, KindScheduled: KindHuman, KindPins: KindHuman, KindRelease: KindRule,
	} {
		if got, err := EffectiveKind(s, kind); err != nil || got != want {
			t.Errorf("EffectiveKind(%s) = %v, %v, want %v", kind, got, err, want)
		}
	}
}

// Red when agent, classifier, rule for pins or an unknown kind is accepted or falls back silently.
func TestMergeAutoRejectsClassifierAgentAndPinsRule(t *testing.T) {
	for _, body := range []string{
		"[decisions.merge-auto.dependabot]\ndecider = \"agent\"\n",
		"[decisions.merge-auto.scheduled]\ndecider = \"classifier\"\n",
		"[decisions.merge-auto.pins]\ndecider = \"rule\"\n",
		"[decisions.merge-auto.nope]\ndecider = \"human\"\n",
		"[decisions.merge-auto.release]\n",
		"[decisions.merge-auto]\ndecider = \"rule\"\n",
		"[decisions.merge]\ndecider = \"agent\"\n",
	} {
		s := parseOrFatal(t, body)
		if len(s.Errs) != 1 {
			t.Errorf("%q: Errs = %v, want one", body, s.Errs)
		}
		if _, err := EffectiveKind(s, KindDependabot); strings.Contains(body, "merge-auto") && err == nil {
			t.Errorf("%q: EffectiveKind has no error", body)
		}
	}
}

// Red when rule is refused for release.
func TestMergeAutoRuleAllowedForRelease(t *testing.T) {
	s := parseOrFatal(t, "[decisions.merge-auto.release]\ndecider = \"rule\"\n")
	if len(s.Errs) != 0 || s.MergeAuto[KindRelease] != KindRule {
		t.Errorf("Errs = %v, MergeAuto = %v, want rule for release", s.Errs, s.MergeAuto)
	}
}

// Red when a release PR without its own setting is anything but human, also next to a rule for
// another kind: release is the only kind with a parallel merger (chore-merge.yml).
func TestReleaseKindDefaultHuman(t *testing.T) {
	for name, body := range map[string]string{
		"empty":              "",
		"other kind is rule": "[decisions.merge-auto.dependabot]\ndecider = \"rule\"\n",
	} {
		s := parseOrFatal(t, body)
		if got, err := EffectiveKind(s, KindRelease); err != nil || got != KindHuman {
			t.Errorf("%s: EffectiveKind(release) = %v, %v, want human", name, got, err)
		}
		if _, set := s.MergeAuto[KindRelease]; set {
			t.Errorf("%s: MergeAuto holds release without a setting", name)
		}
	}
}

// Red when rule for pins parses, or the fault leaves any other kind's rule in force.
func TestPinsKindRejectsRule(t *testing.T) {
	s := parseOrFatal(t, "[decisions.merge-auto.pins]\ndecider = \"rule\"\n[decisions.merge-auto.dependabot]\ndecider = \"rule\"\n")
	if len(s.Errs) != 1 || s.Errs[PointMergeAuto] == nil {
		t.Fatalf("Errs = %v, want one fault on merge-auto", s.Errs)
	}
	for _, kind := range []PRKind{KindPins, KindDependabot} {
		if got, err := EffectiveKind(s, kind); err == nil || got != KindHuman {
			t.Errorf("EffectiveKind(%s) = %v, %v, want human with the fault", kind, got, err)
		}
	}
	if ok := parseOrFatal(t, "[decisions.merge-auto.pins]\ndecider = \"human\"\n"); ok.MergeAuto[KindPins] != KindHuman {
		t.Errorf("human for pins = %v, want accepted", ok.MergeAuto)
	}
}
