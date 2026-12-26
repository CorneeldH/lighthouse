// Package mutation reads a gremlins mutation report and derives the score and
// the kill matrix from it.
package mutation

import (
	"encoding/json"
	"fmt"
	"io"
)

// Statuses of the pinned gremlins version (v0.10.2).
const (
	StatusKilled      = "KILLED"
	StatusLived       = "LIVED"
	StatusNotCovered  = "NOT COVERED"
	StatusNotViable   = "NOT VIABLE"
	StatusTimedOut    = "TIMED OUT"
	StatusRunTimedOut = "RUN TIMED OUT"
	StatusErrored     = "ERRORED"
	StatusFlaky       = "FLAKY"
	StatusSkipped     = "SKIPPED"
	StatusRunnable    = "RUNNABLE"
)

// countsInDenominator says per status whether a mutant is part of the
// efficacy denominator. Exactly like gremlins' test_efficacy, only KILLED and
// LIVED count (killed / (killed + lived)); every other status counts in
// neither numerator nor denominator: NOT COVERED, NOT VIABLE, TIMED OUT,
// RUN TIMED OUT, ERRORED, FLAKY, SKIPPED and RUNNABLE (dry run).
var countsInDenominator = map[string]bool{
	StatusKilled: true,
	StatusLived:  true,
}

// Mutant is one mutation from the report. KilledBy and TestsRun are
// omitempty in gremlins and are empty when absent. KilledBy is a lower bound:
// gremlins runs with -failfast, so it holds the first failing test.
type Mutant struct {
	File     string
	Line     int
	Column   int
	Type     string
	Status   string
	KilledBy []string
	TestsRun []string
}

// Key identifies the mutant as file:line:col:type. The file is a basename, so
// a report must cover one package for the key to be unique.
func (m Mutant) Key() string {
	return fmt.Sprintf("%s:%d:%d:%s", m.File, m.Line, m.Column, m.Type)
}

// Report is a parsed gremlins report. SchemaVersion is the report's own
// schema_version, so a caller can report which format it read.
type Report struct {
	SchemaVersion int
	Module        string
	Mutants       []Mutant
}

type rawReport struct {
	SchemaVersion int       `json:"schema_version"`
	GoModule      string    `json:"go_module"`
	Files         []rawFile `json:"files"`
}

type rawFile struct {
	FileName  string        `json:"file_name"`
	Mutations []rawMutation `json:"mutations"`
}

type rawMutation struct {
	Type     string   `json:"type"`
	Status   string   `json:"status"`
	Line     int      `json:"line"`
	Column   int      `json:"column"`
	TestsRun []string `json:"tests_run"`
	KilledBy []string `json:"killed_by"`
}

// ParseReport reads a gremlins JSON report. An unknown field is not an error;
// unreadable JSON is.
func ParseReport(r io.Reader) (Report, error) {
	var raw rawReport
	if err := json.NewDecoder(r).Decode(&raw); err != nil {
		return Report{}, fmt.Errorf("read gremlins report: %w", err)
	}
	rep := Report{SchemaVersion: raw.SchemaVersion, Module: raw.GoModule}
	for _, f := range raw.Files {
		for _, m := range f.Mutations {
			rep.Mutants = append(rep.Mutants, Mutant{
				File: f.FileName, Line: m.Line, Column: m.Column,
				Type: m.Type, Status: m.Status,
				KilledBy: m.KilledBy, TestsRun: m.TestsRun,
			})
		}
	}
	return rep, nil
}

// Efficacy is killed / (killed + lived), as gremlins computes test_efficacy.
// ok is false when the denominator is 0.
func (r Report) Efficacy() (score float64, ok bool) {
	killed, denom := 0, 0
	for _, m := range r.Mutants {
		if !countsInDenominator[m.Status] {
			continue
		}
		denom++
		if m.Status == StatusKilled {
			killed++
		}
	}
	if denom == 0 {
		return 0, false
	}
	return float64(killed) / float64(denom), true
}
