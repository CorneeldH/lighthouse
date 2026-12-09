package usage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const maxFailureError = 300 // bytes of the error line kept in the failure file

// Failure is the record of a failed measurement, next to the cache. The cache
// itself stays as it was.
func (p Paths) Failure() string { return filepath.Join(p.Dir, "usage-window.failure.json") }

// FailedEnvelope is the raw envelope of the last measurement that did not parse.
func (p Paths) FailedEnvelope() string {
	return filepath.Join(p.Dir, "usage-window.failed-envelope.json")
}

// Failure is the current run of failed measurements: Since is the first
// failure of the run, At the last, both UTC in timeLayout.
type Failure struct {
	Since string `json:"since"`
	At    string `json:"at"`
	Error string `json:"error"`
}

// ReadFailure reads the failure file. An absent or unreadable file, or an
// empty Error, counts as no failure.
func ReadFailure(path string) (Failure, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Failure{}, false
	}
	var f Failure
	if err := json.Unmarshal(b, &f); err != nil || f.Error == "" {
		return Failure{}, false
	}
	return f, true
}

// writeFailure records a failure at now. Since comes from a readable existing
// record, else it is now. Error is the first line of err, trimmed and cut to
// maxFailureError bytes.
func writeFailure(path string, now time.Time, err error) error {
	stamp := now.UTC().Format(timeLayout)
	line, _, _ := strings.Cut(err.Error(), "\n")
	line = strings.TrimSpace(line)
	if len(line) > maxFailureError {
		line = strings.ToValidUTF8(line[:maxFailureError], "")
	}
	f := Failure{Since: stamp, At: stamp, Error: line}
	if old, ok := ReadFailure(path); ok && old.Since != "" {
		f.Since = old.Since
	}
	b, merr := json.Marshal(f)
	if merr != nil {
		return merr
	}
	return writeAtomic(path, append(b, '\n'))
}

// Describe is "since 16:05: <error>", with the weekday when Since lies on
// another local day than now. An unparseable Since leaves only the error.
func (f Failure) Describe(now time.Time, loc *time.Location) string {
	since, err := time.Parse(timeLayout, f.Since)
	if err != nil {
		return f.Error
	}
	since = since.In(loc)
	at := since.Format("15:04")
	if sy, sm, sd := since.Date(); !sameDay(now.In(loc), sy, sm, sd) {
		at = weekdays[since.Weekday()] + " " + at
	}
	return "since " + at + ": " + f.Error
}

func sameDay(t time.Time, y int, m time.Month, d int) bool {
	ty, tm, td := t.Date()
	return ty == y && tm == m && td == d
}

// Failure is the recorded failure of the last measurements, if any.
func (m Meter) Failure() (Failure, bool) { return ReadFailure(m.Paths.Failure()) }
