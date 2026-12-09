package vulnscan

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// Call says whether osv-scanner's call analysis found the vulnerable code to be called.
type Call int

const (
	// CallUnknown means the report holds no call analysis for the advisory.
	CallUnknown Call = iota
	Called
	NotCalled
)

func (c Call) String() string {
	switch c {
	case Called:
		return "called"
	case NotCalled:
		return "not called"
	}
	return "call unknown"
}

// Finding is one advisory group on one package of one lockfile. ID is the smallest ID of the
// group; Aliases holds every ID and alias of the group.
type Finding struct {
	Lockfile, Ecosystem, Package, Version, ID string
	Aliases                                   []string
	Call                                      Call
}

// Report is the parsed osv-scanner output.
type Report struct {
	Findings []Finding
}

type osvReport struct {
	Results []struct {
		Source   struct{ Path string } `json:"source"`
		Packages []struct {
			Package struct {
				Name, Version, Ecosystem string
			} `json:"package"`
			Groups []osvGroup `json:"groups"`
		} `json:"packages"`
	} `json:"results"`
}

type osvGroup struct {
	IDs      []string `json:"ids"`
	Aliases  []string `json:"aliases"`
	Analysis map[string]struct {
		Called bool `json:"called"`
	} `json:"experimental_analysis"`
}

// ParseReport reads osv-scanner --format json output. treeRoot is stripped from the absolute
// lockfile paths; a path outside it is an error. A Go stdlib package never counts.
func ParseReport(data []byte, treeRoot string) (Report, error) {
	var raw osvReport
	if err := json.Unmarshal(data, &raw); err != nil {
		return Report{}, fmt.Errorf("osv-scanner report: %w", err)
	}
	var rep Report
	for _, res := range raw.Results {
		rel, err := relativeTo(treeRoot, res.Source.Path)
		if err != nil {
			return Report{}, err
		}
		for _, p := range res.Packages {
			if p.Package.Name == "stdlib" && p.Package.Ecosystem == "Go" {
				continue
			}
			for _, g := range p.Groups {
				rep.Findings = append(rep.Findings, Finding{
					Lockfile: rel, Ecosystem: p.Package.Ecosystem, Package: p.Package.Name,
					Version: p.Package.Version, ID: groupID(g), Aliases: groupAliases(g), Call: g.call(),
				})
			}
		}
	}
	return rep, nil
}

func relativeTo(root, path string) (string, error) {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("osv-scanner report: path %s is outside %s", path, root)
	}
	return filepath.ToSlash(rel), nil
}

func groupID(g osvGroup) string {
	ids := append([]string(nil), g.IDs...)
	sort.Strings(ids)
	if len(ids) == 0 {
		return ""
	}
	return ids[0]
}

// groupAliases is the union of the group's ids and aliases, sorted.
func groupAliases(g osvGroup) []string {
	seen := map[string]bool{}
	var out []string
	for _, id := range append(append([]string(nil), g.IDs...), g.Aliases...) {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// call is Called when any advisory of the group is called, NotCalled when the analysis ran and
// none is, CallUnknown without analysis.
func (g osvGroup) call() Call {
	if len(g.Analysis) == 0 {
		return CallUnknown
	}
	for _, a := range g.Analysis {
		if a.Called {
			return Called
		}
	}
	return NotCalled
}
