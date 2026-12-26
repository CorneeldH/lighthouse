// Package waitsweep applies the wait dates of blocked_external issues on a tick: an until date
// that has passed releases the issue, a check_on date that has come asks for a look.
package waitsweep

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/issuestate"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/waitdate"
)

// Sweep applies the wait dates of the open issues that carry blocked_external. Lines are one per
// action or error; failed reports an error. A passing outage of the forge (forge.IsTransient) is
// only a line: the next tick reads the issue again. Each issue is handled alone: an error never
// stops the next.
func Sweep(ctx context.Context, f forge.Forge, l repoconfig.Labels, now time.Time) (lines []string, failed bool) {
	return sweep(ctx, f, l, now, time.Local)
}

// sweep is Sweep with the zone whose calendar date counts; tests pass a fixed one.
func sweep(ctx context.Context, f forge.Forge, l repoconfig.Labels, now time.Time, loc *time.Location) (lines []string, failed bool) {
	if l.BlockedExternal == "" {
		return nil, false
	}
	issues, err := f.ListIssues(ctx, forge.IssueFilter{State: "open", Label: l.BlockedExternal})
	if err != nil {
		return []string{fmt.Sprintf("issues met %s niet gelezen: %s", l.BlockedExternal, err)}, !forge.IsTransient(err)
	}
	s := &sweeper{ctx: ctx, f: f, l: l, today: waitdate.Today(now, loc), trust: waitdate.NewTrust(f)}
	for _, is := range issues {
		// The forge filters on the label; a forge that ignores the filter must not make us release others.
		if !hasLabel(is.Labels, l.BlockedExternal) {
			continue
		}
		line, err := s.handle(is)
		switch {
		case err != nil:
			lines = append(lines, fmt.Sprintf("#%d: %s", is.Number, err))
			failed = failed || !forge.IsTransient(err)
		case line != "":
			lines = append(lines, fmt.Sprintf("#%d: %s", is.Number, line))
		}
	}
	return lines, failed
}

// keyBlockedExternal is the label key the state command takes, whatever the label is named.
const keyBlockedExternal = "blocked_external"

type sweeper struct {
	ctx   context.Context
	f     forge.Forge
	l     repoconfig.Labels
	today string
	trust *waitdate.Trust
	login string
}

// handle applies the current wait marker of is. line is "" when nothing was done.
func (s *sweeper) handle(is forge.Issue) (line string, err error) {
	all, err := s.f.Comments(s.ctx, is.Number)
	if err != nil {
		return "", fmt.Errorf("comments niet gelezen: %w", err)
	}
	var trusted []protocol.Comment
	for _, c := range all {
		ok, err := s.trust.Trusted(s.ctx, c.Author)
		if err != nil {
			return "", err
		}
		if ok {
			trusted = append(trusted, c)
		}
	}
	w, marker, ok := waitdate.Current(trusted)
	if !ok {
		return "", nil
	}
	switch {
	case w.Form == waitdate.FormUntil && s.today > w.Date:
		return s.release(is.Number, w.Date)
	case w.Form == waitdate.FormCheckOn && s.today >= w.Date:
		return s.fire(is, w.Date, marker, all, trusted)
	}
	return "", nil
}

// release says the until date has passed, takes blocked_external off and gives back a saved action.
func (s *sweeper) release(nr int, date string) (string, error) {
	body := fmt.Sprintf("De wachtdatum %s is verstreken: het label `%s` gaat eraf.", date, s.l.BlockedExternal)
	if _, err := s.f.CreateComment(s.ctx, nr, body); err != nil {
		return "", fmt.Errorf("comment niet geplaatst: %w", err)
	}
	if _, err := s.f.EditIssue(s.ctx, nr, forge.IssueEdit{RemoveLabels: []string{s.l.BlockedExternal}}); err != nil {
		return "", fmt.Errorf("label niet weggehaald: %w", err)
	}
	restored, err := issuestate.Restore(s.ctx, s.f, nr, s.l)
	if err != nil {
		// The label is off, so the issue is no longer listed: only this hint recovers the action.
		// %v, not %w: a passing outage here is still red, since no next tick retries it.
		return "", fmt.Errorf("vrijgegeven na %s, maar needs_action niet teruggezet: %v; run `lighthouse state restore %d`", date, err, nr)
	}
	if restored {
		return fmt.Sprintf("vrijgegeven na %s, needs_action terug", date), nil
	}
	return "vrijgegeven na " + date, nil
}

// fire asks to look again on the check_on date, once per marker date.
func (s *sweeper) fire(is forge.Issue, date string, marker protocol.Comment, all, trusted []protocol.Comment) (string, error) {
	fired, err := s.alreadyFired(date, marker, all, trusted)
	if err != nil || fired {
		return "", err
	}
	if name := s.l.NeedsAction; name != "" && !slices.Contains(is.Labels, name) {
		if _, err := s.f.EditIssue(s.ctx, is.Number, forge.IssueEdit{AddLabels: []string{name}}); err != nil {
			return "", fmt.Errorf("label niet gezet: %w", err)
		}
	}
	if _, err := s.f.CreateComment(s.ctx, is.Number, s.firedBody(is.Number, date)); err != nil {
		return "", fmt.Errorf("comment niet geplaatst: %w", err)
	}
	return "controle gevraagd voor " + date, nil
}

// firedBody is the comment of a fire: the fired marker on line 1, then what the human does. Both
// labels are named, since the needs_action the fire set keeps the issue in the inbox.
func (s *sweeper) firedBody(nr int, date string) string {
	text := fmt.Sprintf("De controledatum %s is aangebroken. Kijk na hoe het ervoor staat: is de blokkade weg, haal dan `%s` weg; zo niet, zet een nieuwe datum met `lighthouse state label %d %s --until <JJJJ-MM-DD>` of `--check-on <JJJJ-MM-DD>`.",
		date, s.l.BlockedExternal, nr, keyBlockedExternal)
	if name := s.l.NeedsAction; name != "" {
		text += fmt.Sprintf(" `%s` staat erop zodat het issue in de inbox komt: haal het weg zodra je dit hebt afgehandeld (een nieuwe datum doet dat vanzelf).", name)
	}
	return waitdate.RenderFired(date) + "\n\n" + text
}

// alreadyFired reports whether a fired marker for date stands after the wait marker, written by
// a trusted author or by the tick login itself.
func (s *sweeper) alreadyFired(date string, marker protocol.Comment, all, trusted []protocol.Comment) (bool, error) {
	after := false
	for _, c := range all {
		if !after {
			after = c.ID == marker.ID
			continue
		}
		d, ok := waitdate.ParseFired(c.Body)
		if !ok || d != date {
			continue
		}
		own, err := s.own(c, trusted)
		if err != nil {
			return false, err
		}
		if own {
			return true, nil
		}
	}
	return false, nil
}

// own reports whether c is by the tick login or by a trusted author.
func (s *sweeper) own(c protocol.Comment, trusted []protocol.Comment) (bool, error) {
	if slices.ContainsFunc(trusted, func(t protocol.Comment) bool { return t.ID == c.ID }) {
		return true, nil
	}
	if s.login == "" {
		login, err := s.f.Login(s.ctx)
		if err != nil {
			return false, fmt.Errorf("login niet gelezen: %w", err)
		}
		s.login = login
	}
	return s.login != "" && c.Author == s.login, nil
}

// hasLabel reports whether names has label, without regard to case (as GitHub compares them).
func hasLabel(names []string, label string) bool {
	return slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(n, label) })
}
