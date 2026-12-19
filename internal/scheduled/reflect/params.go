package reflect

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

// config is the validated params of one schedule of job reflect.
type config struct {
	command              string
	minSessions          int
	minFindings          int
	minTrajectories      int
	windowMin, windowMax int // days
	maxCorpus            int // bytes
	maxPrompt            int // runes
	maxFindingsBytes     int
	maxFindingChars      int // runes
	labels               []string
	tools                []string
	maxRuntime           time.Duration
}

func defaults() config {
	return config{
		command:          "/lighthouse-reflect",
		minSessions:      20,
		minFindings:      30,
		minTrajectories:  3,
		windowMin:        14,
		windowMax:        90,
		maxCorpus:        400000,
		maxPrompt:        400,
		maxFindingsBytes: 600000,
		maxFindingChars:  400,
		tools:            []string{"Read", "Glob", "Grep", "Write"},
		maxRuntime:       60 * time.Minute,
	}
}

// paramReader reads the params map and collects every problem it finds.
type paramReader struct {
	params map[string]any
	errs   []error
}

var knownKeys = []string{"command", "min_sessions", "min_findings", "min_trajectories", "window_min_days",
	"window_max_days", "max_corpus_bytes", "max_prompt_chars", "max_findings_bytes", "max_finding_chars", "labels", "tools", "max_runtime"}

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

func (r *paramReader) str(key string, dst *string) {
	v, ok := r.params[key]
	if !ok {
		return
	}
	s, isStr := v.(string)
	switch {
	case !isStr:
		r.bad(key, "must be a string")
	case strings.ContainsAny(s, "\r\n"):
		r.bad(key, "must be one line")
	case strings.TrimSpace(s) == "":
		r.bad(key, "must not be empty")
	default:
		*dst = strings.TrimSpace(s)
	}
}

func (r *paramReader) num(key string, dst *int, min int) {
	v, ok := r.params[key]
	if !ok {
		return
	}
	var n int64
	switch x := v.(type) {
	case int64:
		n = x
	case int:
		n = int64(x)
	default:
		r.bad(key, "must be a whole number")
		return
	}
	if n < int64(min) || n > 100_000_000 {
		r.bad(key, "must be between %d and 100000000", min)
		return
	}
	*dst = int(n)
}

func (r *paramReader) maxRuntime(dst *time.Duration) {
	v, ok := r.params["max_runtime"]
	if !ok {
		return
	}
	s, isStr := v.(string)
	d, err := time.ParseDuration(s)
	if !isStr || err != nil || d <= 0 {
		r.bad("max_runtime", "must be a positive duration such as \"60m\"")
		return
	}
	*dst = d
}

// toolList reads a list of strings from a TOML list or one space-separated string; a wrong
// shape is reported and gives no tools.
func (r *paramReader) toolList(v any) []string { return r.toolListOf("tools", v) }

func (r *paramReader) toolListOf(key string, v any) []string {
	switch x := v.(type) {
	case string:
		return strings.Fields(x)
	case []string:
		return x
	case []any:
		var tools []string
		for _, e := range x {
			s, isStr := e.(string)
			if !isStr {
				r.bad(key, "must be a list of strings")
				return nil
			}
			tools = append(tools, s)
		}
		return tools
	}
	r.bad(key, "must be a list of strings or one string")
	return nil
}

func (r *paramReader) labels(dst *[]string) {
	v, ok := r.params["labels"]
	if !ok {
		return
	}
	labels := r.toolListOf("labels", v)
	if labels == nil {
		return
	}
	if slices.ContainsFunc(labels, func(l string) bool { return strings.TrimSpace(l) == "" || strings.ContainsAny(l, "\r\n") }) {
		r.bad("labels", "must hold non-empty one-line labels")
		return
	}
	*dst = labels
}

func (r *paramReader) tools(dst *[]string) {
	v, ok := r.params["tools"]
	if !ok {
		return
	}
	tools := r.toolList(v)
	if len(tools) == 0 {
		r.bad("tools", "must not be empty")
		return
	}
	*dst = tools
}

// validate checks the values together.
func (r *paramReader) validate(c config) {
	if c.windowMin > c.windowMax {
		r.errs = append(r.errs, fmt.Errorf("params: window_min_days %d is above window_max_days %d", c.windowMin, c.windowMax))
	}
}

// parse validates params over the defaults. It reports every problem; an unknown key is a
// problem (a typo would else run with the default silently).
func parse(params map[string]any) (config, error) {
	c := defaults()
	r := &paramReader{params: params}
	r.unknownKeys()
	r.str("command", &c.command)
	r.num("min_sessions", &c.minSessions, 1)
	r.num("min_findings", &c.minFindings, 1)
	r.num("min_trajectories", &c.minTrajectories, 1)
	r.num("window_min_days", &c.windowMin, 1)
	r.num("window_max_days", &c.windowMax, 1)
	r.num("max_corpus_bytes", &c.maxCorpus, 1000)
	r.num("max_prompt_chars", &c.maxPrompt, 1)
	r.num("max_findings_bytes", &c.maxFindingsBytes, 1000)
	r.num("max_finding_chars", &c.maxFindingChars, 1)
	r.labels(&c.labels)
	r.maxRuntime(&c.maxRuntime)
	r.tools(&c.tools)
	r.validate(c)
	return c, errors.Join(r.errs...)
}
