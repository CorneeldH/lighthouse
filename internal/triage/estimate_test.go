package triage

import "testing"

func TestBandsAreContiguous(t *testing.T) {
	assertBandNames(t)
	if len(Bands) != 5 {
		t.Fatalf("len(Bands) = %d, want 5", len(Bands))
	}
	if Bands[0].MinDays != 0 {
		t.Errorf("Bands[0].MinDays = %v, want 0", Bands[0].MinDays)
	}
	for i := 1; i < len(Bands); i++ {
		if Bands[i].MinDays != Bands[i-1].MaxDays {
			t.Errorf("Bands[%d].MinDays = %v, want %v", i, Bands[i].MinDays, Bands[i-1].MaxDays)
		}
	}
	if last := Bands[len(Bands)-1]; last.MaxDays != 0 {
		t.Errorf("last MaxDays = %v, want 0 (unbounded)", last.MaxDays)
	}
	for i, want := range map[int]float64{0: 1, 1: 2, 2: 4, 3: 6} {
		if Bands[i].MaxDays != want {
			t.Errorf("Bands[%d].MaxDays = %v, want %v", i, Bands[i].MaxDays, want)
		}
	}
}

// assertBandNames pins the size and the appetite of every band, and with that the order of Bands.
func assertBandNames(t *testing.T) {
	t.Helper()
	for i, want := range []struct {
		size     Size
		appetite string
	}{{SizeXS, "part of Small"}, {SizeS, "Small"}, {SizeM, "Medium"}, {SizeL, "Large"}, {SizeXL, "above Large"}} {
		if i >= len(Bands) || Bands[i].Size != want.size || Bands[i].Appetite != want.appetite {
			t.Errorf("Bands[%d] = %+v, want size %s appetite %q", i, Bands[i], want.size, want.appetite)
		}
	}
}

func TestParseSize(t *testing.T) {
	for s, want := range map[string]bool{"XS": true, "S": true, "M": true, "L": true, "XL": true, "unknown": true, "XXL": false, "m": false, "": false} {
		if _, ok := ParseSize(s); ok != want {
			t.Errorf("ParseSize(%q) ok = %v, want %v", s, ok, want)
		}
	}
	if got, _ := ParseSize("M"); got != SizeM {
		t.Errorf("ParseSize(M) = %q", got)
	}
}
