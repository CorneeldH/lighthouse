package report

import (
	"strings"
	"testing"
	"time"
)

// originSession inserts an unlinked session of repo that started at start, with one usage row per
// usage source and one otel_events row per offset (minutes after start). It returns the session id.
func (f *fixture) originSession(repo string, start time.Time, usageSources []string, eventOffsets ...int) int64 {
	f.t.Helper()
	key := f.sourceID()
	id := f.exec(`INSERT INTO sessions (source, source_id, recorded_at, repo, harness, session_key,
		transcript_path, unlinked_reason, started_at, ended_at)
		VALUES ('transcript', ?, ?, ?, 'claude-code', ?, '/t.jsonl', 'main_only', ?, ?)`,
		f.sourceID(), stampOf(start), repo, key, stampOf(start), stampOf(start.Add(time.Hour)))
	for i, src := range usageSources {
		f.exec(`INSERT INTO usage (source, source_id, recorded_at, session_id, model, input_tokens)
			VALUES (?, ?, ?, ?, ?, 10)`, src, f.sourceID(), stampOf(start), id, "m"+string(rune('a'+i)))
	}
	for _, off := range eventOffsets {
		f.exec(`INSERT INTO otel_events (source_id, harness, session_key, at, model)
			VALUES (?, 'claude-code', ?, ?, 'm')`, f.sourceID(), key, stampOf(start.Add(time.Duration(off)*time.Minute)))
	}
	return id
}

func wantReason(t *testing.T, r CoverageReport, key, want string) {
	t.Helper()
	if got := lineOf(t, r, key).Reason; got != want {
		t.Errorf("%s reason = %q; want %q", key, got, want)
	}
}

// Red when a session is counted under the wrong origin, when a session without usage counts,
// when the repo filter does not narrow, when an OTel session whose first event lies more than the
// tolerance after its start is not counted as incomplete, when a month without OTel events gets a
// count instead of not measured, or when a partly measured month does not say over how many.
func TestOriginCoveragePerMonth(t *testing.T) {
	db, f := newFixture(t)
	dec := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	otel, transcript := []string{"otel"}, []string{"transcript"}
	f.originSession("o/a", dec, otel, 1)                            // (a) OTel, first event within the tolerance
	f.originSession("o/a", dec, transcript)                         // (b) fallback only
	f.originSession("o/a", dec, []string{"otel", "agentsview"}, 10) // (c) OTel, incomplete
	f.originSession("o/a", dec, otel, 0)                            // (d) OTel, event at the start
	f.originSession("o/a", dec, nil)                                // (e) no usage
	f.originSession("o/b", dec, otel, 10)                           // (f) other repo, incomplete

	nov := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	f.originSession("o/a", nov, otel) // (g) OTel without events: the hub shape

	oct := time.Date(2026, 10, 5, 9, 0, 0, 0, time.UTC)
	f.originSession("o/a", oct, otel, 5) // (h) two with events, both incomplete
	f.originSession("o/a", oct, otel, 30)
	for range 3 {
		f.originSession("o/a", oct, otel)
	}
	f.originSession("o/a", time.Date(2026, 9, 1, 9, 0, 0, 0, time.UTC), nil)        // month without usage
	f.originSession("o/a", time.Date(2026, 8, 1, 9, 0, 0, 0, time.UTC), transcript) // fallback only

	a := coverage(t, db, "o/a")
	wantCount(t, a, "sessions_otel_2026-12", 3)
	wantCount(t, a, "sessions_fallback_2026-12", 1)
	wantCount(t, a, "sessions_otel_incomplete_2026-12", 1)
	wantReason(t, a, "sessions_otel_2026-12", "2026-12: sessions from OTel (usage from OTel)")
	wantReason(t, a, "sessions_fallback_2026-12",
		"2026-12: sessions from the fallback (usage from a transcript or agentsview, no OTel)")
	wantReason(t, a, "sessions_otel_incomplete_2026-12",
		"2026-12: OTel sessions that started before the first OTel event (usage can be too low; only visible when a transcript or agentsview also read the session)")
	for _, key := range []string{"sessions_otel_2026-12", "sessions_fallback_2026-12", "sessions_otel_incomplete_2026-12"} {
		if n := lineOf(t, a, key).Note; n != "" {
			t.Errorf("%s note = %q; want empty", key, n)
		}
	}

	wantCount(t, a, "sessions_otel_2026-11", 1)
	wantCount(t, a, "sessions_fallback_2026-11", 0)
	hub := lineOf(t, a, "sessions_otel_incomplete_2026-11")
	if hub.Count != nil || hub.Note != "not measured: no OTel events in this database" {
		t.Errorf("incomplete 2026-11 = %+v; want no count and the not measured note", hub)
	}

	wantCount(t, a, "sessions_otel_2026-10", 5)
	wantCount(t, a, "sessions_otel_incomplete_2026-10", 2)
	if got := lineOf(t, a, "sessions_otel_incomplete_2026-10").Reason; !strings.HasSuffix(got, " (measured over 2 of 5 OTel sessions)") {
		t.Errorf("incomplete 2026-10 reason = %q; want the measured-over suffix", got)
	}

	wantCount(t, a, "sessions_fallback_2026-08", 1)
	wantCount(t, a, "sessions_otel_incomplete_2026-08", 0)

	var months []string
	for _, l := range a.Lines {
		if strings.HasPrefix(l.Key, "sessions_otel_2026") {
			months = append(months, strings.TrimPrefix(l.Key, "sessions_otel_"))
		}
	}
	if strings.Join(months, ",") != "2026-08,2026-10,2026-11,2026-12" {
		t.Errorf("months = %v; want 2026-08,2026-10,2026-11,2026-12 ascending, none for a month without usage", months)
	}

	all := coverage(t, db, "")
	wantCount(t, all, "sessions_otel_2026-12", 4)
	wantCount(t, all, "sessions_otel_incomplete_2026-12", 2)
	wantCount(t, all, "sessions_fallback_2026-12", 1)
}
