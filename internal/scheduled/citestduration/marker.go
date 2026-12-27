package citestduration

import (
	"bytes"
	"encoding/json"
	"strings"
)

const (
	markerPrefix = "<!-- lighthouse: "
	markerSuffix = " -->"
	// markerVersion is the Version of the markers this job writes.
	markerVersion = 1
)

// Marker is the machine line on line 1 of a duration issue: which CI job it is about.
type Marker struct {
	Kind    string `json:"kind"`
	Version int    `json:"version"`
	Job     string `json:"job"`
}

// String is the HTML comment line, without a line break; the same form as scheduled.Marker.
func (m Marker) String() string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	// A struct of strings and ints always encodes.
	_ = enc.Encode(m)
	return markerPrefix + strings.TrimSuffix(buf.String(), "\n") + markerSuffix
}

// ParseMarker reads the marker from line 1 of body, and only there. It is not ok for a marker of
// another kind or without a job name.
func ParseMarker(body string) (Marker, bool) {
	line, _, _ := strings.Cut(body, "\n")
	line = strings.TrimSuffix(line, "\r")
	if !strings.HasPrefix(line, markerPrefix) || !strings.HasSuffix(line, markerSuffix) {
		return Marker{}, false
	}
	var m Marker
	raw := strings.TrimSuffix(strings.TrimPrefix(line, markerPrefix), markerSuffix)
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return Marker{}, false
	}
	if m.Kind != Name || m.Job == "" {
		return Marker{}, false
	}
	return m, true
}
