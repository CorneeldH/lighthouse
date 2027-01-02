package workplace

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
)

// lighthouseAttrPrefix is the namespace of our resource attributes.
const lighthouseAttrPrefix = "lighthouse."

// OtelSpec describes the OTLP settings a started run gets, so its telemetry
// carries the chain coupling (issue, repo, run, chain part, lane) at the source.
type OtelSpec struct {
	Endpoint          string
	Repo              string
	Issue             int
	RunID             int64
	ChainPart         string
	Lane              string
	UserResourceAttrs string
}

// SettingsJSON renders the settings file with the env block for the harness.
// It holds no headers and no token. The generic endpoint is repeated per
// signal, because signal-specific values in the user settings beat the generic one.
func (o OtelSpec) SettingsJSON() ([]byte, error) {
	ours := map[string]string{
		"lighthouse.repo":   o.Repo,
		"lighthouse.run_id": strconv.FormatInt(o.RunID, 10),
		"lighthouse.lane":   o.Lane,
	}
	if o.Issue > 0 {
		ours["lighthouse.issue"] = strconv.Itoa(o.Issue)
	}
	if o.ChainPart != "" {
		ours["lighthouse.chain_part"] = o.ChainPart
	}
	// Signal-specific endpoints are used as is by the exporter (no path is
	// appended), so they carry the signal path themselves.
	base := strings.TrimSuffix(o.Endpoint, "/")
	// A per-signal protocol in the user settings (say grpc) beats the generic
	// one, so each signal gets ours next to its HTTP endpoint.
	const protocol = "http/protobuf"
	env := map[string]string{
		"CLAUDE_CODE_ENABLE_TELEMETRY":        "1",
		"CLAUDE_CODE_ENHANCED_TELEMETRY_BETA": "1", // traces stay off without it
		"OTEL_LOGS_EXPORTER":                  "otlp",
		"OTEL_METRICS_EXPORTER":               "otlp",
		"OTEL_TRACES_EXPORTER":                "otlp",
		"OTEL_EXPORTER_OTLP_PROTOCOL":         protocol,
		"OTEL_EXPORTER_OTLP_LOGS_PROTOCOL":    protocol,
		"OTEL_EXPORTER_OTLP_METRICS_PROTOCOL": protocol,
		"OTEL_EXPORTER_OTLP_TRACES_PROTOCOL":  protocol,
		"OTEL_EXPORTER_OTLP_ENDPOINT":         o.Endpoint,
		"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT":    base + "/v1/logs",
		"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT": base + "/v1/metrics",
		"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT":  base + "/v1/traces",
		"OTEL_LOG_TOOL_DETAILS":               "1",
		"OTEL_RESOURCE_ATTRIBUTES":            MergeResourceAttributes(o.UserResourceAttrs, ours),
	}
	return json.MarshalIndent(map[string]map[string]string{"env": env}, "", "  ")
}

// MergeResourceAttributes merges a user OTEL_RESOURCE_ATTRIBUTES value with
// ours: user keys that are not ours keep their order, then our keys sorted.
// Every user key in the lighthouse namespace is dropped, also one ours omits,
// so a stale lighthouse.issue from the user's environment never survives.
// Empty entries and entries without "=" are dropped; values stay byte-for-byte.
func MergeResourceAttributes(user string, ours map[string]string) string {
	var parts []string
	for _, entry := range strings.Split(user, ",") {
		k, _, ok := strings.Cut(entry, "=")
		if !ok || k == "" {
			continue
		}
		if _, mine := ours[k]; mine || strings.HasPrefix(k, lighthouseAttrPrefix) {
			continue
		}
		parts = append(parts, entry)
	}
	keys := make([]string, 0, len(ours))
	for k := range ours {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		parts = append(parts, k+"="+ours[k])
	}
	return strings.Join(parts, ",")
}

// NewTraceparent reads a trace id (16 bytes) and a span id (8 bytes) from r and
// returns the trace id and a W3C traceparent. An all-zero id is invalid.
func NewTraceparent(r io.Reader) (traceID, traceparent string, err error) {
	var buf [24]byte
	if _, err := io.ReadFull(r, buf[:]); err != nil {
		return "", "", err
	}
	if allZero(buf[:16]) || allZero(buf[16:]) {
		return "", "", errors.New("traceparent: all-zero trace or span id is invalid")
	}
	traceID = hex.EncodeToString(buf[:16])
	return traceID, "00-" + traceID + "-" + hex.EncodeToString(buf[16:]) + "-01", nil
}

func allZero(b []byte) bool {
	for _, c := range b {
		if c != 0 {
			return false
		}
	}
	return true
}

// UserResourceAttributes returns the user's own OTEL_RESOURCE_ATTRIBUTES: the
// env of the Claude settings file wins, else the process environment. Any
// error gives "".
func UserResourceAttributes(claudeSettingsPath string, getenv func(string) string) string {
	if b, err := os.ReadFile(claudeSettingsPath); err == nil {
		var s struct {
			Env map[string]any `json:"env"`
		}
		if json.Unmarshal(b, &s) == nil {
			if v, ok := s.Env["OTEL_RESOURCE_ATTRIBUTES"].(string); ok {
				return v
			}
		}
	}
	return getenv("OTEL_RESOURCE_ATTRIBUTES")
}
