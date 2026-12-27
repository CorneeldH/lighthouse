package otelcollector_test

import (
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/CorneeldH/lighthouse/internal/otelcollector"
	"github.com/CorneeldH/lighthouse/internal/telemetry/otel"
)

// keepRegexps returns the compiled keep patterns of the generated transform/strip: log
// attributes first, resource attributes second.
func keepRegexps(t *testing.T) []*regexp.Regexp {
	t.Helper()
	out, err := otelcollector.Generate(otelcollector.Options{OtelDir: "/x"})
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Processors struct {
			Strip struct {
				LogStatements []struct {
					Statements []string `yaml:"statements"`
				} `yaml:"log_statements"`
			} `yaml:"transform/strip"`
		} `yaml:"processors"`
	}
	if err := yaml.Unmarshal([]byte(out), &cfg); err != nil {
		t.Fatal(err)
	}
	keep := regexp.MustCompile(`^keep_matching_keys\(attributes, "(.*)"\)$`)
	var res []*regexp.Regexp
	for _, ls := range cfg.Processors.Strip.LogStatements {
		for _, st := range ls.Statements {
			m := keep.FindStringSubmatch(st)
			if m == nil {
				t.Fatalf("statement %q is no keep_matching_keys", st)
			}
			res = append(res, regexp.MustCompile(strings.ReplaceAll(m[1], `\\`, `\`))) // undo the OTTL string escape
		}
	}
	if len(res) != 2 {
		t.Fatalf("found %d keep patterns, want 2", len(res))
	}
	return res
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
