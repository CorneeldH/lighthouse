package maprefresh

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

// config is the validated params of one schedule of job map-refresh.
type config struct {
	command, fastArgs   string
	mapDir, publishDir  string // slash form, relative to the work tree; publishDir "" = no mirror
	documents           []string
	minLines            int
	driftPaths          []string
	driftLow, driftHigh int
	newDirWeight        int
	tools               []string
	maxFast, maxFull    time.Duration
}

func defaults() config {
	return config{
		command:      "/lighthouse-gsd-map-codebase",
		fastArgs:     "--fast --focus tech+arch",
		mapDir:       ".planning/codebase",
		documents:    []string{"STACK", "INTEGRATIONS", "ARCHITECTURE", "STRUCTURE", "CONVENTIONS", "TESTING", "CONCERNS"},
		minLines:     20,
		driftPaths:   []string{"src", "apps", "scripts", "deploy", "tests"},
		driftLow:     25,
		driftHigh:    150,
		newDirWeight: 10,
		tools:        []string{"Read", "Write", "Glob", "Grep", "Bash", "Agent"},
		maxFast:      45 * time.Minute,
		maxFull:      120 * time.Minute,
	}
}

var documentName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// paramReader reads the params map and collects every problem it finds.
type paramReader struct {
	params map[string]any
	errs   []error
}

var knownKeys = []string{"command", "fast_args", "map_dir", "publish_dir", "documents", "min_lines", "drift_paths",
	"drift_low", "drift_high", "new_dir_weight", "tools", "max_runtime_fast", "max_runtime_full"}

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

func (r *paramReader) str(key string, dst *string, allowEmpty bool) {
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
	case strings.TrimSpace(s) == "" && !allowEmpty:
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
	if n < int64(min) || n > 1_000_000 {
		r.bad(key, "must be between %d and 1000000", min)
		return
	}
	*dst = int(n)
}

func (r *paramReader) dur(key string, dst *time.Duration) {
	v, ok := r.params[key]
	if !ok {
		return
	}
	s, isStr := v.(string)
	if !isStr {
		r.bad(key, "must be a duration string such as \"45m\"")
		return
	}
	d, err := time.ParseDuration(s)
	if err != nil || d <= 0 {
		r.bad(key, "must be a positive duration such as \"45m\"")
		return
	}
	*dst = d
}

// stringList converts a []string or []any of strings; ok is false for any other shape.
func stringList(v any) (out []string, ok bool) {
	switch x := v.(type) {
	case []string:
		return x, true
	case []any:
		for _, e := range x {
			s, isStr := e.(string)
			if !isStr {
				return nil, false
			}
			out = append(out, s)
		}
		return out, true
	}
	return nil, false
}

func (r *paramReader) list(key string, dst *[]string) {
	v, ok := r.params[key]
	if !ok {
		return
	}
	out, isList := stringList(v)
	if !isList {
		r.bad(key, "must be a list of strings")
		return
	}
	if len(out) == 0 {
		r.bad(key, "must not be empty")
		return
	}
	*dst = out
}

// tools reads the tools as a list or as one space-separated string.
func (r *paramReader) tools(dst *[]string) {
	v, ok := r.params["tools"]
	if !ok {
		return
	}
	x, isStr := v.(string)
	if !isStr {
		r.list("tools", dst)
		return
	}
	*dst = strings.Fields(x)
	if len(*dst) == 0 {
		r.bad("tools", "must not be empty")
	}
}

// parse validates params over the defaults. It reports every problem; an unknown key is a
// problem (a typo would else run with the default silently).
func parse(params map[string]any) (config, error) {
	c := defaults()
	r := &paramReader{params: params}
	r.unknownKeys()
	r.str("command", &c.command, false)
	r.str("fast_args", &c.fastArgs, true)
	r.str("map_dir", &c.mapDir, false)
	r.str("publish_dir", &c.publishDir, true)
	r.list("documents", &c.documents)
	r.num("min_lines", &c.minLines, 1)
	r.list("drift_paths", &c.driftPaths)
	r.num("drift_low", &c.driftLow, 0)
	r.num("drift_high", &c.driftHigh, 0)
	r.num("new_dir_weight", &c.newDirWeight, 0)
	r.tools(&c.tools)
	r.dur("max_runtime_fast", &c.maxFast)
	r.dur("max_runtime_full", &c.maxFull)
	r.errs = append(r.errs, c.validate()...)
	return c, errors.Join(r.errs...)
}

// validate checks the values together: shapes of the paths and the names, the thresholds.
func (c config) validate() []error {
	var errs []error
	bad := func(format string, a ...any) { errs = append(errs, fmt.Errorf("params: "+format, a...)) }
	if c.driftLow > c.driftHigh {
		bad("drift_low %d is above drift_high %d", c.driftLow, c.driftHigh)
	}
	for _, d := range []struct{ key, p string }{{"map_dir", c.mapDir}, {"publish_dir", c.publishDir}} {
		if d.p != "" && !cleanDir(d.p) {
			bad("%s %s must be a clean relative path inside the repository, outside .git", d.key, scheduled.ShowPath(d.p))
		}
	}
	if c.publishDir != "" && cleanDir(c.mapDir) && cleanDir(c.publishDir) &&
		(c.mapDir == c.publishDir || strings.HasPrefix(c.mapDir, c.publishDir+"/") || strings.HasPrefix(c.publishDir, c.mapDir+"/")) {
		bad("map_dir and publish_dir must not be the same or inside one another")
	}
	for _, p := range c.driftPaths {
		if !cleanDir(p) {
			bad("drift_paths entry %s must be a clean relative path inside the repository", scheduled.ShowPath(p))
		}
	}
	seen := map[string]bool{}
	for _, n := range c.documents {
		switch {
		case !documentName.MatchString(n):
			bad("documents entry %s is not a file name stem", scheduled.ShowPath(n))
		case seen[n]:
			bad("documents entry %s is listed twice", scheduled.ShowPath(n))
		}
		seen[n] = true
	}
	return errs
}

// cleanDir reports whether p is a clean, local, slash-separated path that is not .git.
func cleanDir(p string) bool {
	return p != "" && p != "." && filepath.IsLocal(p) && path.Clean(p) == p && !strings.Contains(p, `\`) &&
		p != ".git" && !strings.HasPrefix(p, ".git/")
}
