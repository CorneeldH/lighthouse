package cron

import (
	"strings"
	"testing"
	"time"
	_ "time/tzdata" // DST tests must never skip for lack of zoneinfo
)

func ams(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		t.Fatalf("load location: %v", err)
	}
	return loc
}

func TestLast(t *testing.T) {
	loc := ams(t)
	d := func(y int, m time.Month, day, h, min int) time.Time {
		return time.Date(y, m, day, h, min, 0, 0, loc)
	}
	anchor := d(2026, 10, 12, 0, 0)
	biweekly := Filter{Weeks: 2, Anchor: anchor}

	tests := []struct {
		name   string
		expr   string
		filter Filter
		now    time.Time
		want   time.Time
		wantOK bool
	}{
		{"monthly", "0 4 1 * *", Filter{}, d(2026, 11, 16, 12, 0), d(2026, 11, 1, 4, 0), true},
		{"biweekly counting week", "0 1 * * MON", biweekly, d(2026, 11, 16, 12, 0), d(2026, 11, 9, 1, 0), true},
		{"biweekly odd week skipped, sunday", "0 1 * * MON", biweekly, d(2026, 11, 22, 12, 0), d(2026, 11, 9, 1, 0), true},
		{"biweekly next counting week", "0 1 * * MON", biweekly, d(2026, 11, 23, 1, 0), d(2026, 11, 23, 1, 0), true},
		{"biweekly anchor week itself counts", "0 1 * * MON", biweekly, d(2026, 10, 19, 12, 0), d(2026, 10, 12, 1, 0), true},
		{"now exactly on slot", "30 2 * * *", Filter{}, d(2026, 11, 16, 2, 30), d(2026, 11, 16, 2, 30), true},
		{"seconds after slot truncated", "30 2 * * *", Filter{}, d(2026, 11, 16, 2, 30).Add(59 * time.Second), d(2026, 11, 16, 2, 30), true},
		{"minute before slot", "30 2 * * *", Filter{}, d(2026, 11, 16, 2, 29), d(2026, 11, 15, 2, 30), true},
		{"spring skipped slot noon", "30 2 * * *", Filter{}, d(2026, 3, 29, 12, 0), d(2026, 3, 28, 2, 30), true},
		{"spring skipped slot evening", "30 2 * * *", Filter{}, d(2026, 3, 29, 23, 0), d(2026, 3, 28, 2, 30), true},
		{"spring day after", "30 2 * * *", Filter{}, d(2026, 3, 30, 12, 0), d(2026, 3, 30, 2, 30), true},
		{"vixie OR matches dow only", "0 0 14 * FRI", Filter{}, d(2026, 11, 13, 12, 0), d(2026, 11, 13, 0, 0), true},
		{"vixie OR matches dom only", "0 0 14 * FRI", Filter{}, d(2026, 11, 15, 12, 0), d(2026, 11, 14, 0, 0), true},
		{"dow only restricts", "0 0 * * 1-5", Filter{}, d(2026, 11, 15, 12, 0), d(2026, 11, 13, 0, 0), true},
		{"range ending in SUN", "0 0 * * FRI-SUN", Filter{}, d(2026, 11, 16, 12, 0), d(2026, 11, 15, 0, 0), true},
		{"range MON-SUN covers saturday", "0 0 * * MON-SUN", Filter{}, d(2026, 11, 14, 12, 0), d(2026, 11, 14, 0, 0), true},
		{"sunday as 0", "0 0 * * 0", Filter{}, d(2026, 11, 16, 12, 0), d(2026, 11, 15, 0, 0), true},
		{"before anchor week, odd negative index skipped", "0 1 * * MON", biweekly, d(2026, 10, 7, 12, 0), d(2026, 9, 28, 1, 0), true},
		{"before anchor week, even negative index counts", "0 1 * * MON", biweekly, d(2026, 10, 1, 12, 0), d(2026, 9, 28, 1, 0), true},
		{"sunday as 7", "0 0 * * 7", Filter{}, d(2026, 11, 16, 12, 0), d(2026, 11, 15, 0, 0), true},
		{"step", "*/15 * * * *", Filter{}, d(2026, 11, 16, 12, 44), d(2026, 11, 16, 12, 30), true},
		{"list", "0 0 1,15 * *", Filter{}, d(2026, 11, 16, 12, 0), d(2026, 11, 15, 0, 0), true},
		{"range with step", "0 8-18/5 * * *", Filter{}, d(2026, 11, 16, 17, 0), d(2026, 11, 16, 13, 0), true},
		{"month name", "0 0 1 JAN *", Filter{}, d(2026, 11, 16, 12, 0), d(2026, 1, 1, 0, 0), true},
		{"no slot within 400 days", "0 0 30 FEB *", Filter{}, d(2026, 11, 16, 12, 0), time.Time{}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e, err := Parse(tc.expr)
			if err != nil {
				t.Fatalf("Parse(%q): %v", tc.expr, err)
			}
			got, ok := e.Last(tc.now, tc.filter)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v (got %v)", ok, tc.wantOK, got)
			}
			if ok && !got.Equal(tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLastAutumnDuplicateHour(t *testing.T) {
	loc := ams(t)
	e, err := Parse("30 2 * * *")
	if err != nil {
		t.Fatal(err)
	}
	first := time.Date(2026, 10, 25, 0, 30, 0, 0, time.UTC) // 02:30 CEST
	second := first.Add(time.Hour)                          // 02:30 CET
	for _, now := range []time.Time{
		time.Date(2026, 10, 25, 12, 0, 0, 0, loc),
		second.In(loc),
	} {
		got, ok := e.Last(now, Filter{})
		if !ok || !got.Equal(first) {
			t.Fatalf("now %v: got %v ok=%v, want first occurrence %v", now, got, ok, first)
		}
	}
	// Between the two occurrences (first 02:30 already passed): still the first.
	got, _ := e.Last(first.Add(30*time.Minute).In(loc), Filter{})
	if !got.Equal(first) {
		t.Fatalf("got %v, want %v", got, first)
	}
	// Day after: previous slot is the first occurrence of 25 Oct, once.
	got, _ = e.Last(time.Date(2026, 10, 26, 1, 0, 0, 0, loc), Filter{})
	if !got.Equal(first) {
		t.Fatalf("got %v, want %v", got, first)
	}
}

func TestParseErrors(t *testing.T) {
	for _, expr := range []string{
		"0 4 1 *", "61 * * * *", "0 0 * * FUNDAG", "", "* * * * * *",
		"0 24 * * *", "0 0 0 * *", "0 0 * 13 *", "0 0 * * 8",
		"5-1 * * * *", "*/0 * * * *", "a * * * *", "1,,2 * * * *",
	} {
		if _, err := Parse(expr); err == nil {
			t.Errorf("Parse(%q): want error", expr)
		}
	}
}

func TestSlot(t *testing.T) {
	loc := ams(t)
	got := Slot(time.Date(2026, 3, 9, 4, 5, 33, 0, loc))
	if got != "20260309T0405" {
		t.Fatalf("Slot = %q", got)
	}
	// Location of t is used, not UTC.
	if got := Slot(time.Date(2026, 7, 1, 0, 30, 0, 0, loc)); got != "20260701T0030" {
		t.Fatalf("Slot = %q", got)
	}
}

func bitsOf(vs ...int) uint64 {
	var set uint64
	for _, v := range vs {
		set |= 1 << uint(v)
	}
	return set
}

func seq(from, to, step int) []int {
	var vs []int
	for v := from; v <= to; v += step {
		vs = append(vs, v)
	}
	return vs
}

// parseField per form: *, */n, a, a/n, a-b, a-b/n, lists, names, and what it refuses.
func TestParseField(t *testing.T) {
	tests := []struct {
		name    string
		field   string
		lo, hi  int
		names   map[string]int
		want    []int
		wantErr string
	}{
		{"star", "*", 0, 59, nil, seq(0, 59, 1), ""},
		{"star with step", "*/15", 0, 59, nil, []int{0, 15, 30, 45}, ""},
		{"star in day of week stops at saturday", "*", 0, 7, dowNames, seq(0, 6, 1), ""},
		{"star with step in day of week", "*/2", 0, 7, dowNames, []int{0, 2, 4, 6}, ""},
		{"single value", "5", 0, 59, nil, []int{5}, ""},
		{"single value with step runs to hi", "5/20", 0, 59, nil, []int{5, 25, 45}, ""},
		{"range", "3-6", 0, 59, nil, []int{3, 4, 5, 6}, ""},
		{"range with step", "8-18/5", 0, 23, nil, []int{8, 13, 18}, ""},
		{"list", "1,15", 1, 31, nil, []int{1, 15}, ""},
		{"list of range and value", "1-3,10", 1, 31, nil, []int{1, 2, 3, 10}, ""},
		{"name", "mar", 1, 12, monthNames, []int{3}, ""},
		{"range ending in SUN", "FRI-SUN", 0, 7, dowNames, []int{5, 6, 7}, ""},
		{"range ending in lowercase sun", "mon-sun", 0, 7, dowNames, seq(1, 7, 1), ""},
		{"value 7 in day of week", "7", 0, 7, dowNames, []int{7}, ""},
		{"SUN is no range end outside day of week", "1-SUN", 1, 31, nil, nil, `bad value "SUN"`},
		{"bad value", "x", 0, 59, nil, nil, `bad value "x"`},
		{"empty list part", "1,,2", 0, 59, nil, nil, `bad value ""`},
		{"bad range start", "x-5", 0, 59, nil, nil, `bad value "x"`},
		{"bad range end", "1-x", 0, 59, nil, nil, `bad value "x"`},
		{"negative value", "-1", 0, 59, nil, nil, `bad value ""`},
		{"bad step", "5/x", 0, 59, nil, nil, `bad step "x"`},
		{"zero step", "*/0", 0, 59, nil, nil, `bad step "0"`},
		{"negative step", "*/-2", 0, 59, nil, nil, `bad step "-2"`},
		{"below lo", "0", 1, 31, nil, nil, "value out of range 1-31"},
		{"above hi", "60", 0, 59, nil, nil, "value out of range 0-59"},
		{"range end above hi", "50-60", 0, 59, nil, nil, "value out of range 0-59"},
		{"reversed range", "5-1", 0, 59, nil, nil, "value out of range 0-59"},
		{"bad step in second list part", "1,2/0", 0, 59, nil, nil, `bad step "0"`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseField(tc.field, tc.lo, tc.hi, tc.names)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("parseField(%q) error = %v, want containing %q", tc.field, err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseField(%q): %v", tc.field, err)
			}
			if want := bitsOf(tc.want...); got != want {
				t.Fatalf("parseField(%q) = %b, want %b", tc.field, got, want)
			}
		})
	}
}
