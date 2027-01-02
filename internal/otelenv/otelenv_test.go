package otelenv

import (
	"reflect"
	"strings"
	"testing"
)

func TestMergeAttributes_keepsUserPairsVerbatim(t *testing.T) {
	got := MergeAttributes("team=a%2Cb,env=dev", "o/r")
	want := "team=a%2Cb,env=dev,lighthouse.repo=o/r"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestMergeAttributes_replacesOwnKey(t *testing.T) {
	got := MergeAttributes("lighthouse.repo=old,x=1", "o/r")
	want := "lighthouse.repo=o/r,x=1"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestMergeAttributes_emptyUser(t *testing.T) {
	if got := MergeAttributes("", "o/r"); got != "lighthouse.repo=o/r" {
		t.Fatalf("got %q", got)
	}
}

func TestSharedEnv_noUserValue(t *testing.T) {
	seen := map[string]string{}
	for _, p := range SharedEnv("o/r") {
		seen[p.Key] = p.Value
		if p.Key == KeyEndpoint {
			if p.Value != LocalEndpoint {
				t.Errorf("endpoint %q, want %q", p.Value, LocalEndpoint)
			}
			continue
		}
		if strings.Contains(p.Value, "@") || strings.Contains(p.Value, "://") {
			t.Errorf("%s carries %q", p.Key, p.Value)
		}
	}
	if seen[KeyAttributes] != "lighthouse.repo=o/r" {
		t.Errorf("attributes %q", seen[KeyAttributes])
	}
	if seen[KeyEnable] != "1" || seen[KeyProtocol] != "http/protobuf" {
		t.Errorf("unexpected env %v", seen)
	}
}

func TestSharedEnv_noRepo(t *testing.T) {
	for _, p := range SharedEnv("") {
		if p.Key == KeyAttributes {
			t.Fatalf("%s present without repo", KeyAttributes)
		}
	}
}

func TestFingerprint_stable(t *testing.T) {
	a, b := Fingerprint("x"), Fingerprint("x")
	if a != b {
		t.Fatal("not stable")
	}
	if !strings.HasPrefix(a, "sha256:") {
		t.Fatalf("prefix: %q", a)
	}
	if a == Fingerprint("y") {
		t.Fatal("different input, same output")
	}
}

func TestSharedEnv_exactPairs(t *testing.T) {
	base := []Pair{
		{"CLAUDE_CODE_ENABLE_TELEMETRY", "1"},
		{"OTEL_METRICS_EXPORTER", "otlp"},
		{"OTEL_LOGS_EXPORTER", "otlp"},
		{"OTEL_EXPORTER_OTLP_PROTOCOL", "http/protobuf"},
		{"OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318"},
		{"OTEL_LOG_TOOL_DETAILS", "1"},
	}
	withRepo := append(append([]Pair{}, base...), Pair{"OTEL_RESOURCE_ATTRIBUTES", "lighthouse.repo=o/r"})
	if got := SharedEnv("o/r"); !reflect.DeepEqual(got, withRepo) {
		t.Errorf("SharedEnv(o/r) = %v, want %v", got, withRepo)
	}
	if got := SharedEnv(""); !reflect.DeepEqual(got, base) {
		t.Errorf("SharedEnv(\"\") = %v, want %v", got, base)
	}
}

func TestMergeAttributes_edgeCases(t *testing.T) {
	cases := []struct{ name, user, want string }{
		{"empty parts", "a=1,,b=2,", "a=1,b=2,lighthouse.repo=o/r"},
		{"key only", "flag,a=1", "flag,a=1,lighthouse.repo=o/r"},
		{"prefix lookalike", "lighthouse.repository=x", "lighthouse.repository=x,lighthouse.repo=o/r"},
		{"repeated own key", "lighthouse.repo=a,x=1,lighthouse.repo=b", "lighthouse.repo=o/r,x=1"},
	}
	for _, c := range cases {
		if got := MergeAttributes(c.user, "o/r"); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestFingerprint_literal(t *testing.T) {
	const want = "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	if got := Fingerprint(""); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
