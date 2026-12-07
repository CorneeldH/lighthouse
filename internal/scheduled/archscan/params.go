package archscan

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

// allowedTools are the only tools the unattended agent may get: no Bash, no Agent.
var allowedTools = []string{"Read", "Glob", "Grep", "Write"}

// config is the validated params of one schedule of job architecture-scan.
type config struct {
	command    string
	window     string
	labels     []string
	tools      []string
	maxRuntime time.Duration
}

func defaults() config {
	return config{
		command:    "/lighthouse-architecture-scan",
		window:     "3 months",
		tools:      slices.Clone(allowedTools),
		maxRuntime: 60 * time.Minute,
	}
}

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

var knownKeys = []string{"command", "window", "labels", "tools", "max_runtime"}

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

// blankLabel reports whether one label is empty or spans lines.
func blankLabel(l string) bool {
	return strings.TrimSpace(l) == "" || strings.ContainsAny(l, "\r\n")
}

func (r *paramReader) labels(dst *[]string) {
	v, ok := r.params["labels"]
	if !ok {
		return
	}
	labels, isList := strList(v)
	if !isList {
		r.bad("labels", "must be a list of strings")
	}
	if slices.ContainsFunc(labels, blankLabel) {
		r.bad("labels", "must hold non-empty one-line labels")
	}
	if isList {
		*dst = labels
	}
}

func (r *paramReader) tools(dst *[]string) {
	v, ok := r.params["tools"]
	if !ok {
		return
	}
	tools, isList := strList(v)
	switch {
	case !isList:
		r.bad("tools", "must be a list of strings or one string")
	case len(tools) == 0:
		r.bad("tools", "must not be empty")
	default:
		for _, t := range tools {
			if !slices.Contains(allowedTools, t) {
				r.bad("tools", "%s is not allowed; only %s", scheduled.ShowPath(t), strings.Join(allowedTools, ", "))
			}
		}
		*dst = tools
	}
}

// parse validates params over the defaults. It reports every problem; an unknown key is a
// problem (a typo would else run with the default silently).
func parse(params map[string]any) (config, error) {
	c := defaults()
	r := &paramReader{params: params}
	r.unknownKeys()
	r.str("command", &c.command)
	r.str("window", &c.window)
	r.maxRuntime(&c.maxRuntime)
	r.labels(&c.labels)
	r.tools(&c.tools)
	return c, errors.Join(r.errs...)
}
