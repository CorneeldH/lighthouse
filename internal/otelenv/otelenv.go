// Package otelenv holds the pure logic of the OTel block that init writes: the environment of the
// user settings, the one every contributor of a repo shares, and the merge of the user's own
// resource attributes.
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

// UserEnv is the environment that turns the telemetry on and sends it to the local collector, in a
// fixed order. Claude Code ignores these keys in project and local settings, so they belong in the
// user settings; the values are the same for everyone.
func UserEnv() []Pair {
	return []Pair{
		{KeyEnable, "1"},
		{KeyMetrics, "otlp"},
		{KeyLogs, "otlp"},
		{KeyProtocol, "http/protobuf"},
		{KeyEndpoint, LocalEndpoint},
		{KeyToolDetails, "1"},
	}
}

// SharedEnv is the environment of the project settings, the same for everyone in the repo:
// KeyAttributes with lighthouse.repo=<repo>, nothing when repo is empty.
func SharedEnv(repo string) []Pair {
	if repo == "" {
		return nil
	}
	return []Pair{{KeyAttributes, repoAttribute + "=" + repo}}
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
