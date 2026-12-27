// Package waitdate reads and writes the date a blocked_external issue waits for.
package waitdate

import (
	"bytes"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/protocol"
)

// Form is how a wait date is meant.
type Form string

const (
	// FormUntil: the issue waits until the date.
	FormUntil Form = "until"
	// FormCheckOn: someone looks again on the date.
	FormCheckOn Form = "check_on"
	// FormNone: a later marker that clears the date.
	FormNone Form = "none"
)

// Wait is one wait marker. Date is YYYY-MM-DD, empty for FormNone.
type Wait struct {
	Form Form
	Date string
}

const dateLayout = "2006-01-02"

var markerLine = regexp.MustCompile(`^<!-- lighthouse: (\{.*\}) -->$`)

type markerJSON struct {
	Kind    string `json:"kind"`
	Version int    `json:"version"`
	Form    Form   `json:"form,omitempty"`
	Date    string `json:"date,omitempty"`
}

type firedJSON struct {
	Kind    string `json:"kind"`
	Version int    `json:"version"`
	Date    string `json:"date"`
}

func validDate(s string) bool {
	t, err := time.Parse(dateLayout, s)
	return err == nil && t.Format(dateLayout) == s
}

func encode(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v) // plain structs always encode
	return "<!-- lighthouse: " + strings.TrimSuffix(buf.String(), "\n") + " -->"
}

// firstLineJSON returns the JSON of the marker on the first line of body.
func firstLineJSON(body string) (string, bool) {
	first, _, _ := strings.Cut(strings.TrimSpace(body), "\n")
	sub := markerLine.FindStringSubmatch(strings.TrimSpace(first))
	if sub == nil {
		return "", false
	}
	return sub[1], true
}

// Render writes the marker line of w.
func Render(w Wait) string {
	return encode(markerJSON{Kind: "wait_date", Version: 1, Form: w.Form, Date: w.Date})
}

// Parse reads the wait marker on the first line of a comment body. It reports false for any
// other first line, kind, version or form, and for a date that is not a plain YYYY-MM-DD.
func Parse(body string) (Wait, bool) {
	raw, ok := firstLineJSON(body)
	if !ok {
		return Wait{}, false
	}
	var m markerJSON
	if json.Unmarshal([]byte(raw), &m) != nil || m.Kind != "wait_date" || m.Version != 1 {
		return Wait{}, false
	}
	switch m.Form {
	case FormUntil, FormCheckOn:
		if !validDate(m.Date) {
			return Wait{}, false
		}
	case FormNone:
		if m.Date != "" {
			return Wait{}, false
		}
	default:
		return Wait{}, false
	}
	return Wait{Form: m.Form, Date: m.Date}, true
}

// RenderFired writes the marker line that says the wait for date has been handled.
func RenderFired(date string) string {
	return encode(firedJSON{Kind: "wait_date_fired", Version: 1, Date: date})
}

// ParseFired reads the date of a fired marker on the first line of a comment body.
func ParseFired(body string) (string, bool) {
	raw, ok := firstLineJSON(body)
	if !ok {
		return "", false
	}
	var m firedJSON
	if json.Unmarshal([]byte(raw), &m) != nil || m.Kind != "wait_date_fired" || m.Version != 1 || !validDate(m.Date) {
		return "", false
	}
	return m.Date, true
}

// Current returns the newest wait marker among comments (oldest first) and its comment. A
// newest marker of FormNone clears the date: ok is false then, whatever came before.
func Current(trusted []protocol.Comment) (Wait, protocol.Comment, bool) {
	for _, c := range slices.Backward(trusted) {
		w, ok := Parse(c.Body)
		if !ok {
			continue
		}
		if w.Form == FormNone {
			return Wait{}, protocol.Comment{}, false
		}
		return w, c, true
	}
	return Wait{}, protocol.Comment{}, false
}
