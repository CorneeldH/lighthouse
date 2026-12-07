package reflect

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

// config is the validated params of one schedule of job reflect.
type config struct {
	command              string
	outputDir            string // slash form, relative to the work tree
	minSessions          int
	windowMin, windowMax int // days
	minLines             int
	maxCorpus            int // bytes
	maxPrompt            int // runes
	tools                []string
	maxRuntime           time.Duration
}

func defaults() config {
	return config{
		command:     "/paia-reflect-skills",
		outputDir:   "docs/developer/reflect",
		minSessions: 20,
		windowMin:   14,
		windowMax:   90,
		minLines:    20,
		maxCorpus:   400000,
		maxPrompt:   400,
		tools:       []string{"Read", "Glob", "Grep", "Write"},
		maxRuntime:  60 * time.Minute,
	}
}

// paramReader reads the params map and collects every problem it finds.
type paramReader struct {
	params map[string]any
	errs   []error
}

var knownKeys = []string{"command", "output_dir", "min_sessions", "window_min_days", "window_max_days", "min_lines",
	"max_corpus_bytes", "max_prompt_chars", "tools", "max_runtime"}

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
func (r *paramReader) toolList(v any) []string {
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
				r.bad("tools", "must be a list of strings")
				return nil
			}
			tools = append(tools, s)
		}
		return tools
	}
	r.bad("tools", "must be a list of strings or one string")
	return nil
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
	if !cleanDir(c.outputDir) {
		r.errs = append(r.errs, fmt.Errorf("params: output_dir %s must be a clean relative path inside the repository, outside .git", scheduled.ShowPath(c.outputDir)))
	}
}

// parse validates params over the defaults. It reports every problem; an unknown key is a
// problem (a typo would else run with the default silently).
func parse(params map[string]any) (config, error) {
	c := defaults()
	r := &paramReader{params: params}
	r.unknownKeys()
	r.str("command", &c.command)
	r.str("output_dir", &c.outputDir)
	r.num("min_sessions", &c.minSessions, 1)
	r.num("window_min_days", &c.windowMin, 1)
	r.num("window_max_days", &c.windowMax, 1)
	r.num("min_lines", &c.minLines, 1)
	r.num("max_corpus_bytes", &c.maxCorpus, 1000)
	r.num("max_prompt_chars", &c.maxPrompt, 1)
	r.maxRuntime(&c.maxRuntime)
	r.tools(&c.tools)
	r.validate(c)
	return c, errors.Join(r.errs...)
}

// cleanDir reports whether p is a clean, local, slash-separated path that is not .git.
func cleanDir(p string) bool {
	return p != "" && p != "." && filepath.IsLocal(p) && path.Clean(p) == p && !strings.Contains(p, `\`) &&
		p != ".git" && !strings.HasPrefix(p, ".git/")
}
