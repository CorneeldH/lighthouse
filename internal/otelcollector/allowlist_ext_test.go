package otelcollector_test

import (
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/CorneeldH/lighthouse/internal/otelcollector"
	"github.com/CorneeldH/lighthouse/internal/telemetry/otel"
)

func TestAllowedAttributesCoverTranslate(t *testing.T) {
	out, err := otelcollector.Generate(otelcollector.Options{OtelDir: "/x"})
	if err != nil {
		t.Fatal(err)
	}
	// The generated keep patterns are the contract: each key the ingest reads must match one.
	var cfg struct {
		Processors struct {
			Strip struct {
				LogStatements []struct {
					Context    string   `yaml:"context"`
					Statements []string `yaml:"statements"`
				} `yaml:"log_statements"`
			} `yaml:"transform/strip"`
		} `yaml:"processors"`
	}
	if err := yaml.Unmarshal([]byte(out), &cfg); err != nil {
		t.Fatal(err)
	}
	keep := regexp.MustCompile(`^keep_matching_keys\(attributes, "(.*)"\)$`)
	var pats [][]string
	for _, ls := range cfg.Processors.Strip.LogStatements {
		for _, st := range ls.Statements {
			m := keep.FindStringSubmatch(st)
			if m == nil {
				t.Fatalf("statement %q is no keep_matching_keys", st)
			}
			pats = append(pats, m)
		}
	}
	if len(pats) != 2 {
		t.Fatalf("found %d keep patterns, want 2", len(pats))
	}
	for i, keys := range [][]string{otel.ReadLogAttributes, otel.ReadResourceAttributes} {
		re := regexp.MustCompile(strings.ReplaceAll(pats[i][1], `\\`, `\`)) // undo the OTTL string escape
		for _, k := range keys {
			if !re.MatchString(k) {
				t.Errorf("pattern %d does not keep %q", i, k)
			}
		}
	}
}
