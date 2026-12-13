package mapreview

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

// config is the validated params of one schedule of job map-review.
type config struct {
	maxRuntime time.Duration
	maxItems   int
	tools      []string
}

// maxItemsLimit is the highest max_items a schedule may set.
const maxItemsLimit = 1000

func defaults() config {
	return config{
		maxRuntime: 30 * time.Minute,
		maxItems:   20,
		tools:      []string{"Read", "Edit", "Glob", "Grep", "Bash"},
	}
}

const (
	keyMaxRuntime = "max_runtime"
	keyMaxItems   = "max_items"
	keyTools      = "tools"
)

var knownKeys = []string{keyMaxRuntime, keyMaxItems, keyTools}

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

func (r *paramReader) maxItems(dst *int) {
	v, ok := r.params[keyMaxItems]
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
		r.bad(keyMaxItems, "must be a whole number")
		return
	}
	if n < 1 || n > maxItemsLimit {
		r.bad(keyMaxItems, "must be between 1 and %d", maxItemsLimit)
		return
	}
	*dst = int(n)
}

// strList reads a list of strings from a TOML list or one space-separated string.
func strList(v any) ([]string, bool) {
	switch x := v.(type) {
	case string:
		return strings.Fields(x), true
	case []string:
		return x, true
	case []any:
		out := make([]string, 0, len(x))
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
		*dst = tools
	}
}

// parse validates params over the defaults. It reports every problem; an unknown key is a
// problem (a typo would else run with the default silently).
func parse(params map[string]any) (config, error) {
	c := defaults()
	r := &paramReader{params: params}
	r.unknownKeys()
	r.maxRuntime(&c.maxRuntime)
	r.maxItems(&c.maxItems)
	r.tools(&c.tools)
	return c, errors.Join(r.errs...)
}
