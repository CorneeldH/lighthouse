package usage

import (
	"fmt"
	"time"
)

const (
	weekMinutes       = 7 * 24 * 60
	weekSlack         = weekMinutes / 20 // a reported duration may be rounded
	maxSessionMinutes = 24 * 60          // a session window is shorter than a day
)

// rawCodexWindow is a window as Codex reports it, from the app-server or the session log. A nil
// field is a missing value, never a zero.
type rawCodexWindow struct {
	UsedPercent, ResetsAt, Minutes *float64
}

// codexSlot is one of the two places of an answer; window is nil when Codex reports none there.
type codexSlot struct {
	name   string // "primary" or "secondary"
	window *rawCodexWindow
}

// codexFound collects the windows of one answer; nil is not found.
type codexFound struct {
	session, week *CodexWindow
	weekTimed     bool // the week was recognised by its duration
}

// codexWindows finds the session and the week window. The duration of a window says which one it
// is, because a plan without a session window reports its week as primary; without a duration the
// place counts (primary is the session, secondary the week). The week is required. The session is
// nil when the plan has none, and that is only known when the week carries its duration.
func codexWindows(primary, secondary *rawCodexWindow) (session *CodexWindow, week CodexWindow, err error) {
	var found codexFound
	for _, slot := range []codexSlot{{"primary", primary}, {"secondary", secondary}} {
		if err := found.add(slot); err != nil {
			return nil, CodexWindow{}, err
		}
	}
	if found.week == nil || (found.session == nil && !found.weekTimed) {
		missing := "secondary"
		if primary == nil {
			missing = "primary"
		}
		return nil, CodexWindow{}, fmt.Errorf("window %s missing", missing)
	}
	return found.session, *found.week, nil
}

// add reads the window of a slot into its place; an empty slot adds nothing.
func (f *codexFound) add(slot codexSlot) error {
	if slot.window == nil {
		return nil
	}
	isWeek, err := slot.isWeek()
	if err != nil {
		return err
	}
	w, err := slot.state()
	if err != nil {
		return err
	}
	target, kind := &f.session, "session"
	if isWeek {
		target, kind = &f.week, "week"
		f.weekTimed = slot.window.Minutes != nil
	}
	if *target != nil {
		return fmt.Errorf("windows primary and secondary are both the %s", kind)
	}
	*target = &w
	return nil
}

// isWeek says whether the window is the week: by its duration, else by its place.
func (s codexSlot) isWeek() (bool, error) {
	if s.window.Minutes == nil {
		return s.name == "secondary", nil
	}
	switch m := *s.window.Minutes; {
	case m > 0 && m < maxSessionMinutes:
		return false, nil
	case m >= weekMinutes-weekSlack && m <= weekMinutes+weekSlack:
		return true, nil
	default:
		return false, fmt.Errorf("window %s has an unknown duration of %v minutes", s.name, m)
	}
}

func (s codexSlot) state() (CodexWindow, error) {
	if s.window.UsedPercent == nil || s.window.ResetsAt == nil {
		return CodexWindow{}, fmt.Errorf("window %s unreadable: the percentage or the reset time is missing", s.name)
	}
	return CodexWindow{
		Pct:     int(*s.window.UsedPercent),
		ResetAt: time.Unix(int64(*s.window.ResetsAt), 0).UTC().Format(timeLayout),
	}, nil
}
