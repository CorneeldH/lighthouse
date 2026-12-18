package dependabotrepair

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

// Marker is the machine line on line 1 of a repair issue: which Dependabot PR it is about, the
// head commit the PR was red on and the PR's branch.
type Marker struct {
	Kind    string `json:"kind"`
	Version int    `json:"version"`
	PR      int    `json:"pr"`
	SHA     string `json:"sha"`
	Ref     string `json:"ref"`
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
// another kind, without a PR, or without a SHA or ref.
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
	if m.Kind != Name || m.PR <= 0 || m.SHA == "" || m.Ref == "" {
		return Marker{}, false
	}
	return m, true
}
