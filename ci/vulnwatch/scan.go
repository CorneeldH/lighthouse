// Command vulnwatch turns govulncheck results into issues.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
)

// Finding is one reachable advisory in one target, merged over its findings.
type Finding struct {
	Target   string // "main" or "release"
	ID       string // GO-2026-7052
	Summary  string
	Packages []string // sorted, unique
	Found    string   // version without "v": 1.26.10
	Fixed    string   // "" when there is no fix
}

// Key identifies the finding across scans: "main:GO-2026-7052".
func (f Finding) Key() string { return f.Target + ":" + f.ID }

type scanMessage struct {
	Config *struct {
		ScanLevel string `json:"scan_level"`
	} `json:"config"`
	OSV *struct {
		ID      string `json:"id"`
		Summary string `json:"summary"`
	} `json:"osv"`
	Finding *struct {
		OSV          string `json:"osv"`
		FixedVersion string `json:"fixed_version"`
		Trace        []struct {
			Version  string `json:"version"`
			Package  string `json:"package"`
			Function string `json:"function"`
		} `json:"trace"`
	} `json:"finding"`
}

// scanState collects what one govulncheck stream says.
type scanState struct {
	target    string
	configs   int
	summaries map[string]string
	found     map[string]*Finding
}

// parseScan reads one govulncheck -format json stream and keeps the advisories with a
// reachable function (symbol level).
func parseScan(target string, r io.Reader) ([]Finding, error) {
	st := &scanState{target: target, summaries: map[string]string{}, found: map[string]*Finding{}}
	dec := json.NewDecoder(r)
	for {
		var m scanMessage
		if err := dec.Decode(&m); err == io.EOF {
			break
		} else if err != nil {
			return nil, fmt.Errorf("read govulncheck output: %w", err)
		}
		if err := st.add(m); err != nil {
			return nil, err
		}
	}
	return st.result()
}

// add records one message of the stream.
func (st *scanState) add(m scanMessage) error {
	switch {
	case m.Config != nil:
		st.configs++
		if m.Config.ScanLevel != "symbol" {
			return fmt.Errorf("govulncheck scan_level is %q, want \"symbol\"", m.Config.ScanLevel)
		}
	case m.OSV != nil:
		st.summaries[m.OSV.ID] = m.OSV.Summary
	case m.Finding != nil:
		st.addFinding(m)
	}
	return nil
}

// addFinding records a finding with a reachable function; others are skipped.
func (st *scanState) addFinding(m scanMessage) {
	fd := m.Finding
	if fd.OSV == "" || len(fd.Trace) == 0 || fd.Trace[0].Function == "" {
		return
	}
	t := fd.Trace[0]
	f := st.found[fd.OSV]
	if f == nil {
		f = &Finding{
			Target: st.target,
			ID:     fd.OSV,
			Found:  strings.TrimPrefix(t.Version, "v"),
			Fixed:  strings.TrimPrefix(fd.FixedVersion, "v"),
		}
		st.found[f.ID] = f
	}
	if t.Package != "" {
		f.Packages = appendUnique(f.Packages, t.Package)
	}
}

// result checks the config count and returns the findings sorted by Key.
func (st *scanState) result() ([]Finding, error) {
	if st.configs == 0 {
		return nil, errors.New("govulncheck output has no config message")
	}
	if st.configs > 1 {
		return nil, fmt.Errorf("govulncheck output has %d config messages, want 1", st.configs)
	}
	out := make([]Finding, 0, len(st.found))
	for _, f := range st.found {
		f.Summary = st.summaries[f.ID]
		out = append(out, *f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key() < out[j].Key() })
	return out, nil
}

// merge joins findings with the same Key over scans (one per platform), sorted by Key.
func merge(scans ...[]Finding) []Finding {
	byKey := map[string]*Finding{}
	for _, scan := range scans {
		for _, f := range scan {
			got := byKey[f.Key()]
			if got == nil {
				c := f
				c.Packages = append([]string(nil), f.Packages...)
				byKey[f.Key()] = &c
				continue
			}
			for _, p := range f.Packages {
				got.Packages = appendUnique(got.Packages, p)
			}
		}
	}
	out := make([]Finding, 0, len(byKey))
	for _, f := range byKey {
		out = append(out, *f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key() < out[j].Key() })
	return out
}

// appendUnique adds s to a sorted slice when it is not in there yet, keeping it sorted.
func appendUnique(list []string, s string) []string {
	i := sort.SearchStrings(list, s)
	if i < len(list) && list[i] == s {
		return list
	}
	list = append(list, "")
	copy(list[i+1:], list[i:])
	list[i] = s
	return list
}
