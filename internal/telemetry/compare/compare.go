// Package compare holds the pure comparison of two readings of one session: the own
// transcript parser against agentsview. It does no I/O; a caller supplies both readings.
package compare

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
	"github.com/CorneeldH/lighthouse/internal/telemetry/reading"
)

const (
	fieldModels       = "models"
	fieldEfforts      = "efforts"
	fieldVersions     = "versions"
	fieldBranches     = "branches"
	fieldWrittenFiles = "written_files"
	fieldMessageCount = "message_count"
	tokensPrefix      = "tokens:"
	setSep            = ","
	tokenSep          = "/"
)

// Fingerprint maps a field key to its comparable value. Fields without a value are absent.
type Fingerprint map[string]string

// Diff is one field on which the two readings disagree. Explanation is empty for a
// difference with no known cause.
type Diff struct{ Field, Parser, Agentsview, Explanation string }

// FingerprintOf reduces a reading to the fields agentsview supplies: tokens per model
// (side chains included), the sets of models, efforts, versions, branches and written
// files, and the number of messages with usage. The result does not depend on order.
func FingerprintOf(rd reading.Reading) Fingerprint {
	return fingerprint(rd.Messages, rd.Entries)
}

func fingerprint(msgs []reading.Message, entries []reading.Entry) Fingerprint {
	fp := Fingerprint{}
	perModel := map[string]telemetry.Tokens{}
	for _, m := range msgs {
		perModel[m.Model] = addTokens(perModel[m.Model], m.Tokens)
	}
	models := make([]string, 0, len(perModel))
	for model, t := range perModel {
		fp[tokensPrefix+model] = formatTokens(t)
		models = append(models, model)
	}
	setField(fp, fieldModels, models)
	if len(msgs) > 0 {
		fp[fieldMessageCount] = fmt.Sprint(len(msgs))
	}
	entryFields(fp, entries)
	return fp
}

func entryFields(fp Fingerprint, entries []reading.Entry) {
	var efforts, versions, branches, files []string
	for _, e := range entries {
		efforts = append(efforts, e.Effort)
		versions = append(versions, e.Version)
		branches = append(branches, e.Branch)
		files = append(files, e.Writes...)
	}
	setField(fp, fieldEfforts, efforts)
	setField(fp, fieldVersions, versions)
	setField(fp, fieldBranches, branches)
	setField(fp, fieldWrittenFiles, files)
}

// setField stores the sorted, de-duplicated, non-empty values; nothing when none remain.
func setField(fp Fingerprint, key string, values []string) {
	set := slices.DeleteFunc(slices.Clone(values), func(v string) bool { return v == "" })
	sort.Strings(set)
	set = slices.Compact(set)
	if len(set) > 0 {
		fp[key] = strings.Join(set, setSep)
	}
}

func addTokens(a, b telemetry.Tokens) telemetry.Tokens {
	return telemetry.Tokens{
		Input: a.Input + b.Input, Output: a.Output + b.Output, CacheRead: a.CacheRead + b.CacheRead,
		CacheWrite5m: a.CacheWrite5m + b.CacheWrite5m, CacheWrite1h: a.CacheWrite1h + b.CacheWrite1h,
	}
}

// formatTokens writes input/output/cache_read/cache_write_5m/cache_write_1h.
func formatTokens(t telemetry.Tokens) string {
	return fmt.Sprintf("%d/%d/%d/%d/%d", t.Input, t.Output, t.CacheRead, t.CacheWrite5m, t.CacheWrite1h)
}

// Compare lists the fields on which parser and av differ, in key order, each with the
// explanation of its known cause (empty when there is none).
func Compare(parser, av reading.Reading) []Diff {
	pf, af := FingerprintOf(parser), FingerprintOf(av)
	mainOnly := mainFingerprint(parser)
	keys := make([]string, 0, len(pf)+len(af))
	for k := range pf {
		keys = append(keys, k)
	}
	for k := range af {
		if _, ok := pf[k]; !ok {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var out []Diff
	for _, k := range keys {
		if pf[k] == af[k] {
			continue
		}
		d := Diff{Field: k, Parser: pf[k], Agentsview: af[k], Explanation: Explain(k, pf[k], af[k])}
		if d.Explanation == "" && isSidechainField(k) && mainOnly[k] == af[k] {
			d.Explanation = "agentsview leaves out the subagent (sidechain) messages the parser counts"
		}
		out = append(out, d)
	}
	return out
}

func isSidechainField(key string) bool {
	return key == fieldMessageCount || strings.HasPrefix(key, tokensPrefix)
}

// mainFingerprint is the fingerprint of the parser's messages without side chains.
func mainFingerprint(rd reading.Reading) Fingerprint {
	var main []reading.Message
	for _, m := range rd.Messages {
		if !m.Sidechain {
			main = append(main, m)
		}
	}
	return fingerprint(main, nil)
}

// Explain names the known cause of a difference that shows from the two values alone,
// or "" when there is none: the 1h cache split, a version or branch kept per session (one
// agentsview value within the parser's), or a write tool agentsview does not know. An empty
// agentsview side is never explained.
func Explain(field, parser, av string) string {
	switch {
	case strings.HasPrefix(field, tokensPrefix):
		return explainTokens(parser, av)
	case field == fieldVersions || field == fieldBranches:
		if !strings.Contains(av, setSep) && isStrictSubset(av, parser) {
			return "agentsview keeps one version and branch per session, the parser one per line"
		}
	case field == fieldWrittenFiles:
		if isStrictSubset(av, parser) {
			return "the parser sees files written by tools outside agentsview's write tools"
		}
	}
	return ""
}

// isStrictSubset reports whether the non-empty set sub lies within super and differs from it.
func isStrictSubset(sub, super string) bool {
	if sub == "" || sub == super {
		return false
	}
	have := map[string]bool{}
	for _, v := range strings.Split(super, setSep) {
		have[v] = true
	}
	for _, v := range strings.Split(sub, setSep) {
		if v != "" && !have[v] {
			return false
		}
	}
	return true
}

// explainTokens recognises agentsview putting all cache creation into the 5m bucket:
// every other count and the cache-write total agree, only the 1h share moved.
func explainTokens(parser, av string) string {
	p, a := strings.Split(parser, tokenSep), strings.Split(av, tokenSep)
	if len(p) != 5 || len(a) != 5 || p[4] == "0" || a[4] != "0" {
		return ""
	}
	if !slices.Equal(p[:3], a[:3]) {
		return ""
	}
	var p5, p1, a5 int64
	if _, err := fmt.Sscan(p[3], &p5); err != nil {
		return ""
	}
	if _, err := fmt.Sscan(p[4], &p1); err != nil {
		return ""
	}
	if _, err := fmt.Sscan(a[3], &a5); err != nil || p5+p1 != a5 {
		return ""
	}
	return "agentsview counts the 1h cache writes as 5m"
}
