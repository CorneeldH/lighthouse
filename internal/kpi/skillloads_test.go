package kpi

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func skillUse(name string) string {
	return `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Skill","input":{"skill":"` + name + `"}}]}}` + "\n"
}

func userPrompt(text string) string {
	return `{"type":"user","message":{"content":"` + text + `"}}` + "\n"
}

func writeSession(t *testing.T, dir, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "s.jsonl"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Classification: io/filesystem. Fails when a turn is counted per Skill call instead of per turn
// and name, or when a skill is dropped.
func TestSkillLoadsCountsTurns(t *testing.T) {
	dir := t.TempDir()
	writeSession(t, dir, userPrompt("een")+skillUse("lighthouse-start-issue")+skillUse("lighthouse-route-issue")+
		userPrompt("twee")+skillUse("lighthouse-start-issue")+skillUse("lighthouse-start-issue"))
	got, err := SkillLoads([]string{dir}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"lighthouse-start-issue": 2, "lighthouse-route-issue": 1}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

// Classification: io/filesystem. Fails when no directory existing is not reported as ErrNotExist.
func TestSkillLoadsMissingDir(t *testing.T) {
	_, err := SkillLoads([]string{filepath.Join(t.TempDir(), "absent")}, nil)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("err %v, want fs.ErrNotExist", err)
	}
}

// Classification: io/filesystem. Fails when a slash command prompt is not counted, or counted
// twice next to a Skill call of the same name in the same turn.
func TestSkillLoadsSlashCommand(t *testing.T) {
	dir := t.TempDir()
	cmd := `<command-name>/lighthouse-review-plan</command-name>`
	writeSession(t, dir, userPrompt(cmd)+
		userPrompt(cmd)+skillUse("lighthouse-review-plan"))
	got, err := SkillLoads([]string{dir}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"lighthouse-review-plan": 2}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

// Classification: io/filesystem. Fails when counts of the directories are not added, or an
// absent directory next to an existing one is an error.
func TestSkillLoadsTwoDirs(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	writeSession(t, a, userPrompt("x")+skillUse("lighthouse-start-issue"))
	writeSession(t, b, userPrompt("y")+skillUse("lighthouse-start-issue")+skillUse("lighthouse-write-pr"))
	got, err := SkillLoads([]string{a, filepath.Join(a, "absent"), b}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"lighthouse-start-issue": 2, "lighthouse-write-pr": 1}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}
