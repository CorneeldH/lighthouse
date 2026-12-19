package cron

import (
	"testing"
	"time"
)

// FuzzParse: Parse never panics, and an accepted expression has every field inside its range
// (each field non-empty) and yields a Last slot that is not after now, with or without a week filter.
// Red if Parse stops checking a field maximum (the seeds "60 * * * *" and "* 24 * * *" then set a
// bit outside the mask), accepts an empty field, or if Last returns a slot after now or panics.
func FuzzParse(f *testing.F) {
	for _, seed := range []string{
		"", "* * * * *", "*/0 * * * *", "99999999999 * * * *", "@daily", "\xff\xfe * * * *",
		"60 * * * *", "* 24 * * *",
		"0 4 1 *", "61 * * * *", "0 0 * * FUNDAG", "* * * * * *", "0 24 * * *", "0 0 0 * *",
		"0 0 * 13 *", "0 0 * * 8", "5-1 * * * *", "a * * * *", "1,,2 * * * *",
		"30 2 * * *", "0 1 * * MON", "0 0 14 * FRI", "0 0 * * FRI-SUN", "0 0 * * MON-SUN",
		"0 0 * * 7", "*/15 * * * *", "0 0 1,15 * *", "0 8-18/5 * * *", "0 0 1 JAN *", "0 0 30 FEB *",
	} {
		f.Add(seed, 0, int64(0))
	}
	f.Add("0 1 * * MON", 2, int64(1602460800))
	f.Add("0 1 * * MON", -3, int64(-1))
	loc, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		f.Fatalf("load location: %v", err)
	}
	now := time.Date(2026, 11, 16, 12, 0, 0, 0, loc)
	f.Fuzz(func(t *testing.T, expr string, weeks int, anchorSec int64) {
		e, err := Parse(expr)
		if err != nil {
			return
		}
		checkMasks(t, expr, e)
		anchor := time.Unix(anchorSec%(1<<40), 0).In(loc)
		for _, flt := range []Filter{{}, {Weeks: weeks, Anchor: anchor}} {
			checkLast(t, expr, e, now, flt)
		}
	})
}

// checkMasks fails when e has a bit outside the range of its field, or an empty field.
func checkMasks(t *testing.T, expr string, e Expr) {
	t.Helper()
	inRange := e.minute>>60 == 0 && e.hour>>24 == 0 && e.dom&1 == 0 && e.dom>>32 == 0 &&
		e.month&1 == 0 && e.month>>13 == 0 && e.dow>>8 == 0
	if !inRange {
		t.Fatalf("Parse(%q) set a bit outside a field range: %+v", expr, e)
	}
	for _, field := range []uint64{e.minute, e.hour, e.dom, e.month, e.dow} {
		if field == 0 {
			t.Fatalf("Parse(%q) accepted an empty field: %+v", expr, e)
		}
	}
}

// checkLast fails when Last returns a slot after now.
func checkLast(t *testing.T, expr string, e Expr, now time.Time, flt Filter) {
	t.Helper()
	if got, ok := e.Last(now, flt); ok && got.After(now) {
		t.Fatalf("Last(%q, %+v) = %v, after now %v", expr, flt, got, now)
	}
}
