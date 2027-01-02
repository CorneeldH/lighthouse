package otel

import (
	"encoding/json"
	"strconv"
)

// The structures below are the part of OTLP/JSON that the translation reads:
// resourceLogs -> scopeLogs -> logRecords, with attributes as [{key, value}].

type otlpBatch struct {
	ResourceLogs    []resourceLogs  `json:"resourceLogs"`
	ResourceMetrics json.RawMessage `json:"resourceMetrics"`
	ResourceSpans   json.RawMessage `json:"resourceSpans"`
}

type resourceLogs struct {
	Resource  otlpResource `json:"resource"`
	ScopeLogs []scopeLogs  `json:"scopeLogs"`
}

type otlpResource struct {
	Attributes []keyValue `json:"attributes"`
}

type scopeLogs struct {
	LogRecords []logRecord `json:"logRecords"`
}

type logRecord struct {
	TimeUnixNano         json.Number `json:"timeUnixNano"`
	ObservedTimeUnixNano json.Number `json:"observedTimeUnixNano"`
	SpanID               string      `json:"spanId"`
	Body                 anyValue    `json:"body"`
	Attributes           []keyValue  `json:"attributes"`
}

type keyValue struct {
	Key   string   `json:"key"`
	Value anyValue `json:"value"`
}

// anyValue holds the scalar kinds the translation needs. intValue is a string in OTLP/JSON,
// a bare number is accepted too.
type anyValue struct {
	StringValue *string      `json:"stringValue"`
	IntValue    *json.Number `json:"intValue"`
	DoubleValue *float64     `json:"doubleValue"`
}

// attrs is a flattened attribute list, last key wins.
type attrs map[string]anyValue

func newAttrs(kvs []keyValue) attrs {
	a := make(attrs, len(kvs))
	for _, kv := range kvs {
		a[kv.Key] = kv.Value
	}
	return a
}

// str returns a string attribute, "" when absent or not a string.
func (a attrs) str(key string) string {
	if v := a[key].StringValue; v != nil {
		return *v
	}
	return ""
}

// int returns an integer attribute; a string value that holds an integer counts too.
func (a attrs) int(key string) (int64, bool) {
	v := a[key]
	var s string
	switch {
	case v.IntValue != nil:
		s = v.IntValue.String()
	case v.StringValue != nil:
		s = *v.StringValue
	default:
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return n, err == nil
}

// float returns a floating-point attribute, also when sent as an integer.
func (a attrs) float(key string) (float64, bool) {
	v := a[key]
	if v.DoubleValue != nil {
		return *v.DoubleValue, true
	}
	if n, ok := a.int(key); ok {
		return float64(n), true
	}
	return 0, false
}
