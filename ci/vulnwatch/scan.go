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

// parseScan reads one govulncheck -format json stream and keeps the advisories with a
// reachable function (symbol level).
func parseScan(target string, r io.Reader) ([]Finding, error) {
	dec := json.NewDecoder(r)
	configs := 0
	summaries := map[string]string{}
	found := map[string]*Finding{}
	for {
		var m scanMessage
		if err := dec.Decode(&m); err == io.EOF {
			break
		} else if err != nil {
			return nil, fmt.Errorf("read govulncheck output: %w", err)
		}
		switch {
		case m.Config != nil:
			configs++
			if m.Config.ScanLevel != "symbol" {
				return nil, fmt.Errorf("govulncheck scan_level is %q, want \"symbol\"", m.Config.ScanLevel)
			}
		case m.OSV != nil:
			summaries[m.OSV.ID] = m.OSV.Summary
		case m.Finding != nil:
			if len(m.Finding.Trace) == 0 || m.Finding.Trace[0].Function == "" {
				continue
			}
			t := m.Finding.Trace[0]
			f := found[m.Finding.OSV]
			if f == nil {
				f = &Finding{
					Target: target,
					ID:     m.Finding.OSV,
					Found:  strings.TrimPrefix(t.Version, "v"),
					Fixed:  strings.TrimPrefix(m.Finding.FixedVersion, "v"),
				}
				found[f.ID] = f
			}
			if t.Package != "" {
				f.Packages = appendUnique(f.Packages, t.Package)
			}
		}
	}
	if configs == 0 {
		return nil, errors.New("govulncheck output has no config message")
	}
	if configs > 1 {
		return nil, fmt.Errorf("govulncheck output has %d config messages, want 1", configs)
	}
	out := make([]Finding, 0, len(found))
	for _, f := range found {
		f.Summary = summaries[f.ID]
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
