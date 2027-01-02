package issuecontradictions

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

// allowedTools are the only tools the unattended agent may get. Never Bash and never Agent:
// with either it could write to a controlled issue, and only Finish may write to the forge.
var allowedTools = []string{"Read", "Glob", "Grep", "Write"}

// config is the validated params of one schedule of job issue-contradictions.
type config struct {
	command    string
	tools      []string
	maxRuntime time.Duration
	// labels are put on the decision issue next to the needs-session label of the repo.
	labels []string
}

func defaults() config {
	return config{
		command:    "/lighthouse-issue-contradictions",
		tools:      slices.Clone(allowedTools),
		maxRuntime: 30 * time.Minute,
	}
}

// The params keys.
const (
	keyCommand    = "command"
	keyTools      = "tools"
	keyMaxRuntime = "max_runtime"
	keyLabels     = "labels"
)

var knownKeys = []string{keyCommand, keyTools, keyMaxRuntime, keyLabels}

// strList reads a list of strings from a TOML list or one space-separated string.
func strList(v any) ([]string, bool) {
	switch x := v.(type) {
	case string:
		return strings.Fields(x), true
	case []string:
		return x, true
	case []any:
		var out []string
		for _, e := range x {
			s, ok := e.(string)
			if !ok {
				return nil, false
			}
			out = append(out, s)
		}
		return out, true
	}
	return nil, false
}

// paramReader reads the params map and collects every problem it finds.
type paramReader struct {
	params map[string]any
	errs   []error
}

func (r *paramReader) bad(key, format string, a ...any) {
	r.errs = append(r.errs, fmt.Errorf("params %s: %s", key, fmt.Sprintf(format, a...)))
}

func (r *paramReader) unknownKeys() {
	for k := range r.params {
		if !slices.Contains(knownKeys, k) {
			r.errs = append(r.errs, fmt.Errorf("params: unknown key %s", scheduled.ShowPath(k)))
		}
	}
}

func (r *paramReader) command(dst *string) {
	v, ok := r.params[keyCommand]
	if !ok {
		return
	}
	s, isStr := v.(string)
	switch {
	case !isStr:
		r.bad(keyCommand, "must be a string")
	case strings.ContainsAny(s, "\r\n"):
		r.bad(keyCommand, "must be one line")
	case strings.TrimSpace(s) == "":
		r.bad(keyCommand, "must not be empty")
	default:
		*dst = strings.TrimSpace(s)
	}
}

func (r *paramReader) maxRuntime(dst *time.Duration) {
	v, ok := r.params[keyMaxRuntime]
	if !ok {
		return
	}
	s, isStr := v.(string)
	d, err := time.ParseDuration(s)
	if !isStr || err != nil || d <= 0 {
		r.bad(keyMaxRuntime, "must be a positive duration such as \"30m\"")
		return
	}
	*dst = d
}

func (r *paramReader) tools(dst *[]string) {
	v, ok := r.params[keyTools]
	if !ok {
		return
	}
	tools, isList := strList(v)
	switch {
	case !isList:
		r.bad(keyTools, "must be a list of strings or one string")
	case len(tools) == 0:
		r.bad(keyTools, "must not be empty")
	default:
		for _, t := range tools {
			if !slices.Contains(allowedTools, t) {
				r.bad(keyTools, "%s is not allowed; only %s", scheduled.ShowPath(t), strings.Join(allowedTools, ", "))
			}
		}
		*dst = tools
	}
}

// blankLabel reports whether one label is empty or spans lines.
func blankLabel(l string) bool {
	return strings.TrimSpace(l) == "" || strings.ContainsAny(l, "\r\n")
}

func (r *paramReader) labels(dst *[]string) {
	v, ok := r.params[keyLabels]
	if !ok {
		return
	}
	labels, isList := strList(v)
	switch {
	case !isList:
		r.bad(keyLabels, "must be a list of strings")
	case slices.ContainsFunc(labels, blankLabel):
		r.bad(keyLabels, "must hold non-empty one-line labels")
	default:
		*dst = labels
	}
}

// parse validates params over the defaults. It reports every problem; an unknown key is a
// problem (a typo would else run with the default silently).
func parse(params map[string]any) (config, error) {
	c := defaults()
	r := &paramReader{params: params}
	r.unknownKeys()
	r.command(&c.command)
	r.maxRuntime(&c.maxRuntime)
	r.tools(&c.tools)
	r.labels(&c.labels)
	return c, errors.Join(r.errs...)
}
