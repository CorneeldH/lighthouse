package waitdate

import (
	"testing"
	"time"
)

func TestToday(t *testing.T) {
	now := time.Date(2027, 1, 13, 23, 30, 0, 0, time.UTC)
	cases := []struct {
		name string
		loc  *time.Location
		want string
	}{
		{"utc", time.UTC, "2027-01-13"},
		{"east of utc rolls over", time.FixedZone("east", 2*3600), "2027-01-14"},
		{"west of utc", time.FixedZone("west", -5*3600), "2027-01-13"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Today(now, c.loc); got != c.want {
				t.Errorf("Today = %q, want %q", got, c.want)
			}
		})
	}
}

func TestParseDate(t *testing.T) {
	const today = "2027-01-13"
	cases := []struct {
		name, in string
		want     string
		wantErr  bool
	}{
		{"today is valid", "2027-01-13", "2027-01-13", false},
		{"future is valid", "2027-02-01", "2027-02-01", false},
		{"past", "2027-01-12", "", true},
		{"wrong order", "13-01-2027", "", true},
		{"unpadded", "2027-1-3", "", true},
		{"empty", "", "", true},
		{"not a day", "2027-02-30", "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ParseDate(c.in, today)
			if (err != nil) != c.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, c.wantErr)
			}
			if got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestValidate(t *testing.T) {
	const today = "2027-01-13"
	cases := []struct {
		name               string
		until, checkOn     string
		untilSet, checkSet bool
		key                string
		want               Wait
		wantSet, wantErr   bool
	}{
		{"neither set", "", "", false, false, "blocked_external", Wait{}, false, false},
		{"neither set other key", "", "", false, false, "needs_session", Wait{}, false, false},
		{"until", "2027-02-01", "", true, false, "blocked_external", Wait{FormUntil, "2027-02-01"}, true, false},
		{"check-on", "", "2027-02-01", false, true, "blocked_external", Wait{FormCheckOn, "2027-02-01"}, true, false},
		{"today ok", "2027-01-13", "", true, false, "blocked_external", Wait{FormUntil, "2027-01-13"}, true, false},
		{"empty until set", "", "", true, false, "blocked_external", Wait{}, false, true},
		{"empty check-on set", "", "", false, true, "blocked_external", Wait{}, false, true},
		{"both", "2027-02-01", "2027-02-02", true, true, "blocked_external", Wait{}, false, true},
		{"needs_session with until", "2027-02-01", "", true, false, "needs_session", Wait{}, false, true},
		{"needs_session with check-on", "", "2027-02-01", false, true, "needs_session", Wait{}, false, true},
		{"past", "2027-01-12", "", true, false, "blocked_external", Wait{}, false, true},
		{"bad format", "13-01-2027", "", true, false, "blocked_external", Wait{}, false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w, set, err := Validate(c.until, c.checkOn, c.untilSet, c.checkSet, c.key, today)
			if (err != nil) != c.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, c.wantErr)
			}
			if set != c.wantSet || w != c.want {
				t.Errorf("got (%+v, %v), want (%+v, %v)", w, set, c.want, c.wantSet)
			}
		})
	}
}
