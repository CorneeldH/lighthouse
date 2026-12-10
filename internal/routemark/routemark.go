// Package routemark is `lighthouse route-mark`: it records the route start-issue chose as a triage marker comment.
//
// The marker is the one the triage comment carries (protocol.TriageMarker), so telemetry reads
// the route of an issue from it. A second call with the same gate is a no-op: only the newest
// marker comment of the forge login counts, and a stop marker never counts as the route.
//
// Output is one line starting with `route-mark: `. Exit 0 is written or skipped, exit 1 is a
// usage error or a forge error, exit 2 is a config or token error.
package routemark

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

const usage = "route-mark: usage: lighthouse route-mark <nr> <1|2|4a|4b|4c>"

var gates = []string{"1", "2", "4a", "4b", "4c"}

// Env is what Run needs from the outside: the opener of the repo's forge and the project language.
type Env struct {
	Forge    func(context.Context) (forge.Forge, error)
	Language func() (string, error)
}

// Body is the full comment body: the marker on line 1, a visible line on line 2.
func Body(nr int, gate, language string) string {
	h := func(key string) string { return protocol.Heading(key, language) }
	return protocol.RenderTriageMarker(protocol.TriageMarker{Gate: gate}) + "\n" +
		fmt.Sprintf("**%s** · #%d %s %s — %s", h("triage_title"), nr, h("gate_line"), gate, h("route_mark_source"))
}

// Marked reports whether the newest comment of login that carries a marker has the same gate and
// no stop. Comments of others, and comments without a marker, are ignored.
func Marked(cs []protocol.Comment, login, gate string) bool {
	var newest time.Time
	var found protocol.TriageMarker
	have := false
	for _, c := range cs {
		if c.Author != login {
			continue
		}
		m, ok := protocol.ParseTriageMarker(c.Body)
		if !ok {
			continue
		}
		at, err := time.Parse(time.RFC3339, c.CreatedAt)
		if err != nil || (have && at.Before(newest)) {
			continue
		}
		newest, found, have = at, m, true
	}
	return have && found.Gate == gate && !found.Stop
}

func oneLine(err error) string { return strings.ReplaceAll(err.Error(), "\n", "; ") }

// Run executes one route-mark with the raw arguments (`<nr> <gate>`), writes its one line to out
// and returns the exit code.
func Run(ctx context.Context, env Env, args []string, out io.Writer) int {
	var nr int
	ok := len(args) == 2 && slices.Contains(gates, args[1])
	if ok {
		var err error
		nr, err = strconv.Atoi(args[0])
		ok = err == nil && nr > 0 && strings.Trim(args[0], "0123456789") == ""
	}
	if !ok {
		_, _ = fmt.Fprintln(out, usage)
		return 1
	}
	gate := args[1]
	fail := func(code int, err error) int {
		_, _ = fmt.Fprintf(out, "route-mark: ERROR — %s\n", oneLine(err))
		return code
	}
	language, err := env.Language()
	if err != nil {
		return fail(2, err)
	}
	f, err := env.Forge(ctx)
	if err != nil {
		return fail(2, err)
	}
	login, err := f.Login(ctx)
	if err != nil {
		return fail(1, err)
	}
	cs, err := f.Comments(ctx, nr)
	if err != nil {
		return fail(1, err)
	}
	if Marked(cs, login, gate) {
		_, _ = fmt.Fprintf(out, "route-mark: #%d %s skipped — already marked\n", nr, gate)
		return 0
	}
	if _, err := f.CreateComment(ctx, nr, Body(nr, gate, language)); err != nil {
		return fail(1, err)
	}
	_, _ = fmt.Fprintf(out, "route-mark: #%d %s written\n", nr, gate)
	return 0
}
