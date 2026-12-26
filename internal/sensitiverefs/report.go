package sensitiverefs

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

// Finding is one hit: where, and which kind of rule or name. It never holds the value or the line.
type Finding struct {
	Path string
	Line int // 0 for a name in the path itself
	Kind string
	// PathHidden: the path holds a name, so String leaves it out.
	PathHidden bool
}

// String is "path:line: kind", or "(path hidden):line: kind" when the path holds a name.
func (f Finding) String() string {
	path := f.Path
	if f.PathHidden {
		path = "(path hidden)"
	}
	return fmt.Sprintf("%s:%d: %s", path, f.Line, f.Kind)
}

// reportEntry is the part of a gitleaks JSON finding lighthouse reads; Secret and Match are
// never decoded.
type reportEntry struct {
	RuleID    string
	File      string
	StartLine int
}

var errReportNotArray = errors.New("gitleaks report is not a JSON array")

// parseReport decodes a gitleaks JSON report. Only a JSON array counts: gitleaks writes "[]"
// when it finds nothing, so an empty file, null or an object means the scan did not finish.
// The error never repeats the report, which holds the secrets.
func parseReport(raw []byte) ([]reportEntry, error) {
	if !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("[")) {
		return nil, errReportNotArray
	}
	var entries []reportEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, errReportNotArray
	}
	return entries, nil
}
