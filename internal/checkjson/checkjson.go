// Package checkjson holds the shared envelope for the JSON output of the checks.
package checkjson

import (
	"reflect"
	"strconv"
	"strings"
)

// Statuses of an Envelope.
const (
	StatusOK            = "ok"
	StatusFindings      = "findings"
	StatusCouldNotCheck = "could_not_check"
)

// Finding is one finding of a check.
type Finding struct {
	Key     string `json:"key"`
	Path    string `json:"path"`
	Line    int    `json:"line"`
	Message string `json:"message"`
}

// Envelope is the JSON output of a check.
type Envelope struct {
	Status   string    `json:"status"`
	Findings []Finding `json:"findings"`
	Details  any       `json:"details,omitempty"`
	Reason   string    `json:"reason,omitempty"`
}

// New returns an envelope with status ok or findings; Findings is never nil and a
// typed-nil details becomes nil, so omitempty omits it.
func New(findings []Finding, details any) Envelope {
	if findings == nil {
		findings = []Finding{}
	}
	if details != nil {
		switch v := reflect.ValueOf(details); v.Kind() {
		case reflect.Map, reflect.Slice, reflect.Ptr, reflect.Interface:
			if v.IsNil() {
				details = nil
			}
		}
	}
	status := StatusOK
	if len(findings) > 0 {
		status = StatusFindings
	}
	return Envelope{Status: status, Findings: findings, Details: details}
}

// CouldNotCheck returns an envelope for a check that could not run; the given
// findings are kept and Findings is never nil.
func CouldNotCheck(reason string, findings []Finding) Envelope {
	if findings == nil {
		findings = []Finding{}
	}
	return Envelope{Status: StatusCouldNotCheck, Findings: findings, Reason: reason}
}

// ParsePathLine parses "path:line: message", "path: message" or "message".
// Key stays empty; the caller sets it.
func ParsePathLine(s string) Finding {
	head, rest, ok := strings.Cut(s, ": ")
	if !ok || head == "" || strings.ContainsAny(head, " \t") {
		return Finding{Message: s}
	}
	if path, num, found := strings.Cut(head, ":"); found {
		if n, err := strconv.Atoi(num); err == nil && path != "" {
			return Finding{Path: path, Line: n, Message: rest}
		}
		return Finding{Message: s}
	}
	return Finding{Path: head, Message: rest}
}
