package designmetrics

import (
	"context"
	"strconv"
	"strings"
	"time"
)

// Status is how far an axis got in one measurement.
type Status string

const (
	StatusMeasured    Status = "gemeten"
	StatusNotMeasured Status = "niet gemeten"
	StatusNoContracts Status = "geen contracten"
)

// Score is one value of a measurement. A non-empty Period makes the period its subject.
type Score struct {
	Name, Dimension, Period string
	Value                   *float64
	Label                   string
}

// Result is what one axis found.
type Result struct {
	Axis   string
	Status Status
	Reason string
	Head   *float64 // the headline value the threshold works on; nil when there is none
	Scores []Score
	Detail []string
}

// Options is the input of a measurement.
type Options struct {
	Cfg        Config
	SearchDirs []string
	Now        time.Time
	Tree       Tree
	Git        Git
}

// Axis measures one design axis.
type Axis interface {
	Name() string
	Measure(ctx context.Context, o Options) (Result, error)
}

// formatNL formats v with a decimal comma and a space as thousands separator.
func formatNL(v float64, decimals int) string {
	s := strconv.FormatFloat(v, 'f', decimals, 64)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	whole, frac, hasFrac := strings.Cut(s, ".")
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
	}
	out := b.String()
	if hasFrac {
		out += "," + frac
	}
	if neg {
		out = "-" + out
	}
	return out
}
