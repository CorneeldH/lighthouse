package decision

import "encoding/json"

// JSON is the record as stored in runs.decision.
func (d Decision) JSON() string {
	b, err := json.Marshal(d)
	if err != nil { // a struct of strings cannot fail
		return ""
	}
	return string(b)
}

// ParseRecord reads a record; ok is false for empty or malformed text.
func ParseRecord(s string) (Decision, bool) {
	var d Decision
	if s == "" || json.Unmarshal([]byte(s), &d) != nil || d.Point == "" {
		return Decision{}, false
	}
	return d, true
}
