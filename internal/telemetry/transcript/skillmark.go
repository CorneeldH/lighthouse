package transcript

import (
	"sort"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry/reading"
)

// boundary starts a skill window: a skill load starts one named after the skill, a real
// prompt ends the current one (name "").
type boundary struct {
	at    time.Time
	skill string
}

// windowsOf lists the window boundaries of the main file in order of time. A sidechain line
// or a line without a timestamp never opens or closes a window.
func windowsOf(entries []reading.Entry) []boundary {
	var bounds []boundary
	for _, e := range entries {
		if e.Agent != "" || e.Sidechain || e.At.IsZero() {
			continue
		}
		switch {
		case e.Skill != nil:
			bounds = append(bounds, boundary{e.At, e.Skill.Name})
		case e.Prompt:
			bounds = append(bounds, boundary{e.At, ""})
		}
	}
	sort.SliceStable(bounds, func(i, j int) bool { return bounds[i].at.Before(bounds[j].at) })
	return bounds
}

// skillAt is the skill of the window that covers t; "" outside every window or for a zero t.
func skillAt(bounds []boundary, t time.Time) string {
	if t.IsZero() {
		return ""
	}
	i := sort.Search(len(bounds), func(i int) bool { return bounds[i].at.After(t) })
	if i == 0 {
		return ""
	}
	return bounds[i-1].skill
}

// agentStarts maps each subagent file to its earliest non-zero At, so one unreadable
// timestamp cannot move the file elsewhere.
func agentStarts(r *builder) map[string]time.Time {
	start := map[string]time.Time{}
	note := func(agent string, t time.Time) {
		if agent == "" || t.IsZero() {
			return
		}
		if s, ok := start[agent]; !ok || t.Before(s) {
			start[agent] = t
		}
	}
	for _, e := range r.Entries {
		note(e.Agent, e.At)
	}
	for _, m := range r.Messages {
		note(m.Agent, m.At)
	}
	return start
}

// markSkills sets Message.Skill. Main-file messages take the window that covers their At;
// a subagent message takes the window that covers the earliest non-zero At of its file,
// so the whole subagent belongs to the skill it was started in. A slash command is a
// prompt (closes the window); its skill body arrives on the next line and opens the
// window, and no message falls in between. Only names are kept.
func (r *builder) markSkills() {
	bounds := windowsOf(r.Entries)
	start := agentStarts(r)
	for i := range r.Messages {
		m := &r.Messages[i]
		if m.Agent == "" {
			m.Skill = skillAt(bounds, m.At)
		} else {
			m.Skill = skillAt(bounds, start[m.Agent])
		}
	}
}
