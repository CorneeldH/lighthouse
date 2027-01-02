package validation

import (
	"math"
	"testing"
)

func TestKappaWeighted(t *testing.T) {
	k, ok := Cells{TP: 80, FP: 20, FN: 30, TN: 270}.Kappa()
	if !ok || math.Abs(k-0.677419) > 1e-6 {
		t.Errorf("Kappa = %v, %v; want 0.677419", k, ok)
	}
}

func TestKappaUndefined(t *testing.T) {
	for _, c := range []Cells{{TN: 10}, {TP: 10}, {}} {
		if k, ok := c.Kappa(); ok {
			t.Errorf("%+v: Kappa = %v, want undefined", c, k)
		}
	}
}

func TestVerdict(t *testing.T) {
	cases := []struct {
		kappa, low, high float64
		want             string
		extra            int
	}{
		{0.9, 0.7, 1.0, "sufficient", 0},
		{0.8, 0.6, 1.0, "sufficient", 0},
		{0.2, 0.0, 0.5, "low", 0},
		{0.7, 0.5, 0.9, "undecided", 90},
		{0.805, 0.57, 0.96, "undecided", 10},
		{0.6, 0.4, 0.8, "undecided", 0},
		// Below the threshold the distance to the upper bound counts.
		{0.5, 0.1, 0.7, "undecided", 90},
		{0.9, 0.59, 1.0, "undecided", 3},
	}
	for _, c := range cases {
		got, extra := verdict(c.kappa, c.low, c.high, 30)
		if got != c.want || extra != c.extra {
			t.Errorf("verdict(%v, %v, %v) = %q, %d; want %q, %d", c.kappa, c.low, c.high, got, extra, c.want, c.extra)
		}
	}
}
