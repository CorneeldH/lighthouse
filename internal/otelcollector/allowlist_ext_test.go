package otelcollector_test

import (
	"encoding/json"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/CorneeldH/lighthouse/internal/otelcollector"
	"github.com/CorneeldH/lighthouse/internal/telemetry/otel"
)

// processors are the two privacy processors of the generated configuration.
type processors struct {
	Filter struct {
		Logs struct {
			LogRecord []string `yaml:"log_record"`
		} `yaml:"logs"`
	} `yaml:"filter/lighthouse"`
	Strip struct {
		LogStatements []struct {
			Statements []string `yaml:"statements"`
		} `yaml:"log_statements"`
	} `yaml:"transform/strip"`
}

// generated returns the privacy processors of the default configuration.
func generated(t *testing.T) processors {
	t.Helper()
	out, err := otelcollector.Generate(otelcollector.Options{OtelDir: "/x"})
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Processors processors `yaml:"processors"`
	}
	if err := yaml.Unmarshal([]byte(out), &cfg); err != nil {
		t.Fatal(err)
	}
	return cfg.Processors
}

// ottlRegexp compiles a pattern from an OTTL string literal, undoing its backslash escape.
func ottlRegexp(literal string) *regexp.Regexp {
	return regexp.MustCompile(strings.ReplaceAll(literal, `\\`, `\`))
}

// keepRegexps returns the compiled keep patterns of the generated transform/strip: log
// attributes first, resource attributes second.
func keepRegexps(t *testing.T) []*regexp.Regexp {
	t.Helper()
	keep := regexp.MustCompile(`^keep_matching_keys\(attributes, "(.*)"\)$`)
	var res []*regexp.Regexp
	for _, ls := range generated(t).Strip.LogStatements {
		for _, st := range ls.Statements {
			m := keep.FindStringSubmatch(st)
			if m == nil {
				t.Fatalf("statement %q is no keep_matching_keys", st)
			}
			res = append(res, ottlRegexp(m[1]))
		}
	}
	if len(res) != 2 {
		t.Fatalf("found %d keep patterns, want 2", len(res))
	}
	return res
}

// keptByFilter returns what the generated filter/lighthouse keeps, from the literals in its
// condition: a name that matches the IsMatch pattern, or the one name with the one kind. It is
// no OTTL interpreter: the exact condition is pinned by TestGenerate_FilterGuardsNilAndNonString
// and runs for real in the TestProof_ tests.
func keptByFilter(t *testing.T) func(name, kind string) bool {
	t.Helper()
	cond := strings.Join(generated(t).Filter.Logs.LogRecord, "\n")
	literal := func(pattern string) string {
		m := regexp.MustCompile(pattern).FindStringSubmatch(cond)
		if m == nil {
			t.Fatalf("filter condition lacks %s: %s", pattern, cond)
		}
		return m[1]
	}
	match := ottlRegexp(literal(`IsMatch\(attributes\["event\.name"\], "([^"]*)"\)`))
	wantName := literal(`attributes\["event\.name"\] == "([^"]*)"`)
	wantKind := literal(`attributes\["event\.kind"\] == "([^"]*)"`)
	return func(name, kind string) bool { return match.MatchString(name) || (name == wantName && kind == wantKind) }
}

// object and list read one level of decoded JSON; an absent key is an empty value.
func object(v any, key string) map[string]any {
	m, _ := v.(map[string]any)
	o, _ := m[key].(map[string]any)
	return o
}

func list(v any, key string) []any {
	m, _ := v.(map[string]any)
	l, _ := m[key].([]any)
	return l
}

// attrValue is the string value of an attribute in an OTLP/JSON attribute list.
func attrValue(attributes []any, key string) string {
	for _, a := range attributes {
		if kv, _ := a.(map[string]any); kv["key"] == key {
			s, _ := object(a, "value")["stringValue"].(string)
			return s
		}
	}
	return ""
}

// keepKeys is the attribute list with only the keys that re matches.
func keepKeys(attributes []any, re *regexp.Regexp) []any {
	out := []any{}
	for _, a := range attributes {
		kv, _ := a.(map[string]any)
		if key, _ := kv["key"].(string); re.MatchString(key) {
			out = append(out, a)
		}
	}
	return out
}

// throughCollector applies the generated filter and allowlists to an OTLP/JSON logs body.
func throughCollector(t *testing.T, body []byte) []byte {
	t.Helper()
	keep, kept := keepRegexps(t), keptByFilter(t)
	var batch map[string]any
	if err := json.Unmarshal(body, &batch); err != nil {
		t.Fatal(err)
	}
	for _, rl := range list(batch, "resourceLogs") {
		res := object(rl, "resource")
		res["attributes"] = keepKeys(list(res, "attributes"), keep[1])
		for _, sl := range list(rl, "scopeLogs") {
			records := []any{}
			for _, r := range list(sl, "logRecords") {
				at := list(r, "attributes")
				if !kept(attrValue(at, "event.name"), attrValue(at, "event.kind")) {
					continue
				}
				r.(map[string]any)["attributes"] = keepKeys(at, keep[0])
				records = append(records, r)
			}
			sl.(map[string]any)["logRecords"] = records
		}
	}
	out, err := json.Marshal(batch)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// What the collector keeps must be enough for the translation: an attribute that one side
// renames and the other does not shows up here as a lost or changed event.
func TestFixturesSurviveCollectorThenTranslate(t *testing.T) {
	for _, fixture := range []string{claudeFixture, codexFixture} {
		raw := signals(t, fixture)[pathLogs]
		want, _, _, err := otel.Translate(raw)
		if err != nil || len(want) != 1 {
			t.Fatalf("%s: direct events=%+v err=%v, want one", fixture, want, err)
		}
		stripped := throughCollector(t, raw)
		got, bad, _, err := otel.Translate(stripped)
		if err != nil || bad != 0 || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: after the collector events=%+v untranslatable=%d err=%v, want %+v", fixture, got, bad, err, want)
		}
		for _, needle := range append(append([]string{}, personalKeys...), personalValues...) {
			if strings.Contains(string(stripped), needle) {
				t.Errorf("%s: %q survives the allowlist", fixture, needle)
			}
		}
	}
}

func TestAllowedAttributesCoverTranslate(t *testing.T) {
	res := keepRegexps(t)
	for i, keys := range [][]string{otel.ReadLogAttributes, otel.ReadResourceAttributes} {
		for _, k := range keys {
			if !res[i].MatchString(k) {
				t.Errorf("pattern %d does not keep %q", i, k)
			}
		}
	}
}

func TestKeepPatternsRejectUnknownKeys(t *testing.T) {
	unknown := []string{"user.phone", "user.email", "user.id", "organization.id", "event_name", "xevent.name", "event.name.x", "eventXname"}
	for i, re := range keepRegexps(t) {
		for _, k := range unknown {
			if re.MatchString(k) {
				t.Errorf("pattern %d keeps %q", i, k)
			}
		}
	}
}
