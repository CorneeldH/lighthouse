package cli

import (
	"context"
	"database/sql"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/store"
)

// Classification: io (SQLite) and cli-output. These tests fail when serve ignores
// [dispatch] fault_alert_after of host.toml, or when the seen POST does not write seen_at.

// brakeServeDB writes one fault row and returns the path of the database.
func brakeServeDB(t *testing.T, started, ended any) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "l.db")
	st, err := store.OpenShared(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	checked := time.Now().UTC().Format(time.RFC3339)
	if _, err := st.DB.Exec(`INSERT INTO brake_faults (brake, node, reason, started_at, checked_at, ended_at)
		VALUES ('usage', '', 'usage closed', ?, ?, ?)`, started, checked, ended); err != nil {
		t.Fatal(err)
	}
	return path
}

func brakeHostToml(t *testing.T, extra string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "host.toml")
	body := "[dispatch]\nrepos = [" + strconv.Quote(repoDir(t, completeRepo)) + "]\n" + extra
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestServeBrakeFaultsUsesConfigThreshold(t *testing.T) {
	started := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	for _, tt := range []struct {
		after   string
		visible bool
	}{{"2h", false}, {"30m", true}} {
		t.Run(tt.after, func(t *testing.T) {
			db := brakeServeDB(t, started, nil)
			t.Setenv("LIGHTHOUSE_HOST_TOML", brakeHostToml(t, "fault_alert_after = \""+tt.after+"\"\n"))
			addr, stop := startServeCommand(t, "--db", db)
			code, body := getBody(t, addr, "/api/brake/faults")
			if err := stop(); err != nil {
				t.Fatalf("serve = %v", err)
			}
			if got := strings.Contains(body, `"brake":"usage"`); code != http.StatusOK || got != tt.visible {
				t.Errorf("faults with fault_alert_after %s = %d %s, want visible=%v", tt.after, code, body, tt.visible)
			}
		})
	}
}

func TestServeBrakeSeenMarksRow(t *testing.T) {
	now := time.Now()
	db := brakeServeDB(t, now.Add(-3*time.Hour).UTC().Format(time.RFC3339), now.Add(-time.Hour).UTC().Format(time.RFC3339))
	t.Setenv("LIGHTHOUSE_HOST_TOML", brakeHostToml(t, ""))
	addr, stop := startServeCommand(t, "--db", db)

	if _, body := getBody(t, addr, "/api/brake/faults"); !strings.Contains(body, `"brake":"usage"`) {
		t.Fatalf("faults = %s, want the recovered fault", body)
	}
	code, body := postBrakeSeenServe(t, addr, `{"id":1}`)
	if code != http.StatusOK || body != `{"faults":[]}` {
		t.Errorf("seen = %d %s, want 200 {\"faults\":[]}", code, body)
	}
	if err := stop(); err != nil {
		t.Fatalf("serve = %v", err)
	}
	st, err := store.OpenShared(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	var seen sql.NullString
	if err := st.DB.QueryRow(`SELECT seen_at FROM brake_faults WHERE id = 1`).Scan(&seen); err != nil || !seen.Valid {
		t.Errorf("seen_at = %v, err %v, want set", seen, err)
	}
}

// postBrakeSeenServe posts body to the brake seen endpoint of addr.
func postBrakeSeenServe(t *testing.T, addr, body string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, "http://"+addr+"/api/brake/seen", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://"+addr)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, strings.TrimSpace(string(b))
}
