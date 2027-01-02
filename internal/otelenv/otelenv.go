// Package otelenv holds the pure logic of the OTel block that init writes: the environment
// every contributor of a repo shares, and the merge of the user's own resource attributes.
// It does no I/O and imports no lighthouse package.
package otelenv

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// Environment keys the harness reads.
const (
	KeyEnable      = "CLAUDE_CODE_ENABLE_TELEMETRY"
	KeyMetrics     = "OTEL_METRICS_EXPORTER"
	KeyLogs        = "OTEL_LOGS_EXPORTER"
	KeyProtocol    = "OTEL_EXPORTER_OTLP_PROTOCOL"
	KeyEndpoint    = "OTEL_EXPORTER_OTLP_ENDPOINT"
	KeyToolDetails = "OTEL_LOG_TOOL_DETAILS"
	KeyAttributes  = "OTEL_RESOURCE_ATTRIBUTES"
)

// LocalEndpoint is the HTTP receiver of the local collector; it equals defaultHTTP in
// internal/otelcollector.
const LocalEndpoint = "http://127.0.0.1:4318"

const repoAttribute = "lighthouse.repo"

// Pair is one environment variable.
type Pair struct{ Key, Value string }

// SharedEnv is the environment that is the same for everyone in the repo, in a fixed order.
// KeyAttributes is present only when repo is not empty.
func SharedEnv(repo string) []Pair {
	env := []Pair{
		{KeyEnable, "1"},
		{KeyMetrics, "otlp"},
		{KeyLogs, "otlp"},
		{KeyProtocol, "http/protobuf"},
		{KeyEndpoint, LocalEndpoint},
		{KeyToolDetails, "1"},
	}
	if repo != "" {
		env = append(env, Pair{KeyAttributes, repoAttribute + "=" + repo})
	}
	return env
}

// MergeAttributes returns the value of OTEL_RESOURCE_ATTRIBUTES: the pairs of user in their
// original order, byte for byte, with lighthouse.repo=<repo> replaced in place or appended.
func MergeAttributes(user, repo string) string {
	own := repoAttribute + "=" + repo
	var out []string
	replaced := false
	for _, part := range strings.Split(user, ",") {
		if part == "" {
			continue
		}
		key, _, _ := strings.Cut(part, "=")
		if key == repoAttribute {
			if !replaced {
				out = append(out, own)
				replaced = true
			}
			continue
		}
		out = append(out, part)
	}
	if !replaced {
		out = append(out, own)
	}
	return strings.Join(out, ",")
}

// Fingerprint is "sha256:" plus the hex digest of value.
func Fingerprint(value string) string {
	sum := sha256.Sum256([]byte(value))
	return "sha256:" + hex.EncodeToString(sum[:])
}
