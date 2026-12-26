package reflect

import (
	"errors"
	"fmt"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

func init() { scheduled.RegisterAdopter(Name, adopter{}) }

// adopter is the form of the reflect decision issue behind scheduled.Adopter. Only lessons take
// part: they carry a `→ #<nr>` and a checkbox. A skill candidate has no form for adopt and stays
// human work.
type adopter struct{}

// parseLessons reads body with the headings of env.Dir and fails on a body that is not a result.
func parseLessons(body string, env scheduled.Env) (Result, error) {
	h, err := loadHeadings(env)
	if err != nil {
		return Result{}, err
	}
	lb, err := loadLabels(h)
	if err != nil {
		return Result{}, err
	}
	res, errs := parseBody(body, lb)
	if len(errs) > 0 {
		return Result{}, fmt.Errorf("decision issue body: %w", errors.Join(errs...))
	}
	return res, nil
}

// Open lists the lessons nobody decided yet.
func (adopter) Open(body string, env scheduled.Env) ([]scheduled.AdoptCandidate, error) {
	res, err := parseLessons(body, env)
	if err != nil {
		return nil, err
	}
	var out []scheduled.AdoptCandidate
	for _, l := range res.Lessons {
		if !l.decided() {
			out = append(out, scheduled.AdoptCandidate{Key: l.Key, Name: l.Name, Text: l.Raw})
		}
	}
	return out, nil
}

// MarkAdopted sets `→ #<issue>` under the checkbox of the lesson; a decided lesson is left as is.
func (adopter) MarkAdopted(body, key string, issue int, env scheduled.Env) (string, error) {
	res, err := parseLessons(body, env)
	if err != nil {
		return "", err
	}
	l, ok := res.lesson(key)
	if !ok {
		return "", fmt.Errorf("no lesson with key %q", key)
	}
	if l.decided() {
		return body, nil
	}
	return res.rewrite(func(section, k, line string) string {
		if section == keyLessons && k == key && strings.HasPrefix(line, checkboxOpen) {
			return line + "\n→ #" + fmt.Sprint(issue)
		}
		return line
	}), nil
}

// MarkRejected ticks the checkbox of the lesson; a ticked box stays ticked.
func (adopter) MarkRejected(body, key string, env scheduled.Env) (string, error) {
	res, err := parseLessons(body, env)
	if err != nil {
		return "", err
	}
	if _, ok := res.lesson(key); !ok {
		return "", fmt.Errorf("no lesson with key %q", key)
	}
	return res.WithCheckboxes(nil, map[string]bool{key: true}), nil
}
