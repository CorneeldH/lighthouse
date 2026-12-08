package forge

import (
	"errors"
	"fmt"
	"slices"
)

// NewAdvisory is a private report to file. Severity is critical, high, medium or low.
type NewAdvisory struct{ Title, Body, Severity string }

// Advisory is a filed private report. ID is the GHSA id on GitHub and the issue number as text
// on GitLab; URL is where the forge shows it.
type Advisory struct{ ID, URL string }

// ErrAdvisoryDenied means the token may not create a private report. The error that wraps it
// names the right that is needed.
var ErrAdvisoryDenied = errors.New("no right to create a private report")

// ErrAdvisoryUnavailable means the repository has no private reports, or the forge hides that
// the right is missing behind the same answer.
var ErrAdvisoryUnavailable = errors.New("private reports are not available on this repository")

var severities = []string{"critical", "high", "medium", "low"}

// ValidSeverity reports whether s is critical, high, medium or low.
func ValidSeverity(s string) bool { return slices.Contains(severities, s) }

// checkAdvisory refuses an advisory the forge would not take, before a request is made.
func checkAdvisory(in NewAdvisory) error {
	if in.Title == "" {
		return errors.New("advisory: a title is required")
	}
	if !ValidSeverity(in.Severity) {
		return fmt.Errorf("advisory: severity %q is not one of %v", in.Severity, severities)
	}
	return nil
}

// checkVisibility accepts public, internal and private; any other value, "" included, is an
// error, so a forge that answers something unknown is never taken for public.
func checkVisibility(v string) (string, error) {
	switch v {
	case "public", "internal", "private":
		return v, nil
	}
	return "", fmt.Errorf("repository visibility %q is not public, internal or private", v)
}
