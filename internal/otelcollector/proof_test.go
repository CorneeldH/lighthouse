package otelcollector_test

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/otelcollector"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
	"github.com/CorneeldH/lighthouse/internal/telemetry/otel"
)

// The proofs run the real otelcol-contrib from LIGHTHOUSE_OTELCOL_BIN over artificial
// fixtures: no simulation of OTTL, since a simulation would only prove its own assumption.
// Without the variable they skip by name; the fixture tests at the bottom always run.

const (
	pathLogs       = "/v1/logs"
	pathTraces     = "/v1/traces"
	pathMetrics    = "/v1/metrics"
	binEnv         = "LIGHTHOUSE_OTELCOL_BIN"
	claudeFixture  = "testdata/claude-code.otlp.json"
	codexFixture   = "testdata/codex.otlp.json"
	sigLogsKey     = "resourceLogs"
	sigSpansKey    = "resourceSpans"
	sigMetricsKey  = "resourceMetrics"
	logsGlob       = "lighthouse-logs*.jsonl"
	artificialMail = "person@example.invalid"
	convReview     = "conv-review"
	convWork       = "conv-work"
	flushWait      = 1500 * time.Millisecond
)

// codexFixtureTokens are the tokens of the one usage record in codexFixture, which has the log
// shape of Codex 0.180.0: 300 input tokens, of which 40 cache reads and 60 cache writes.
var codexFixtureTokens = telemetry.Tokens{Input: 200, Output: 90, CacheRead: 40, CacheWrite5m: 60}

// personalKeys are the attribute keys that must never reach <otel_dir>; user.phone is on no list
// anywhere: it proves the strip is an allowlist, not a denylist of known keys.
var personalKeys = []string{"user.email", "user.account_uuid", "user.account_id", "user.id", "organization.id", "user.phone"}

// personalValues are the artificial values of those keys in the fixtures.
var personalValues = []string{artificialMail, "00000000-0000-4000-8000-000000000001", "account-artificial-1", "user-artificial-1", "org-artificial-1", "phone-artificial-1"}

func requireBin(t *testing.T) string {
	t.Helper()
	bin := os.Getenv(binEnv)
	if bin == "" {
		t.Skipf("%s is not set: the proof runs against the real otelcol-contrib on the host, see the PR body", binEnv)
	}
	return bin
}

func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	return l.Addr().String()
}

// collector is a running otelcol-contrib with its HTTP receiver address.
type collector struct {
	cmd     *exec.Cmd
	http    string
	exited  chan struct{} // closed when the process has ended
	exitErr error         // valid once exited is closed
	once    sync.Once
}

// startCollector writes the generated config and starts the binary under umask 0077, like
// the unit's UMask=0077; it returns when the HTTP receiver accepts connections.
func startCollector(t *testing.T, o otelcollector.Options) *collector {
	t.Helper()
	bin := requireBin(t)
	o.ReceiverGRPC, o.ReceiverHTTP = freeAddr(t), freeAddr(t)
	cfg, err := otelcollector.Generate(o)
	if err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(t.TempDir(), "otelcol.yaml")
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", "-c", `umask 0077; exec "$0" "$@"`, bin, "--config", cfgPath)
	var log bytes.Buffer
	cmd.Stdout, cmd.Stderr = &log, &log
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	c := &collector{cmd: cmd, http: o.ReceiverHTTP, exited: make(chan struct{})}
	go func() {
		c.exitErr = cmd.Wait()
		close(c.exited)
	}()
	t.Cleanup(func() { c.stop(t) })
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if conn, err := net.DialTimeout("tcp", c.http, 200*time.Millisecond); err == nil {
			_ = conn.Close()
			return c
		}
		select {
		case <-c.exited:
			t.Fatalf("collector exited early: %v\n%s", c.exitErr, log.String())
		case <-time.After(100 * time.Millisecond):
		}
	}
	t.Fatalf("collector did not listen on %s\n%s", c.http, log.String())
	return nil
}

// stop asks the collector to shut down (which flushes the batch processor and the file)
// and waits for it.
func (c *collector) stop(t *testing.T) {
	t.Helper()
	c.once.Do(func() {
		_ = c.cmd.Process.Signal(syscall.SIGTERM)
		select {
		case <-c.exited:
		case <-time.After(15 * time.Second):
			_ = c.cmd.Process.Kill()
			<-c.exited
		}
		t.Logf("collector ended: %v", c.exitErr)
	})
}

// post sends one OTLP/JSON body to a signal path of the HTTP receiver.
func (c *collector) post(t *testing.T, path string, body []byte) {
	t.Helper()
	resp, err := http.Post("http://"+c.http+path, "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	out, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST %s: %s: %s", path, resp.Status, out)
	}
}

// signals splits a fixture into one OTLP/JSON body per signal, keyed by receiver path.
func signals(t *testing.T, fixture string) map[string][]byte {
	t.Helper()
	raw, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	var parts map[string]json.RawMessage
	if err := json.Unmarshal(raw, &parts); err != nil {
		t.Fatal(err)
	}
	paths := map[string]string{sigLogsKey: pathLogs, sigSpansKey: pathTraces, sigMetricsKey: pathMetrics}
	out := map[string][]byte{}
	for key, path := range paths {
		part, ok := parts[key]
		if !ok {
			continue
		}
		body, err := json.Marshal(map[string]json.RawMessage{key: part})
		if err != nil {
			t.Fatal(err)
		}
		out[path] = body
	}
	return out
}

// sendFixture posts every signal of a fixture to the collector.
func sendFixture(t *testing.T, c *collector, fixture string) {
	t.Helper()
	for path, body := range signals(t, fixture) {
		c.post(t, path, body)
	}
	time.Sleep(flushWait)
}

// outputFiles lists the files in dir, failing on an unreadable dir.
func outputFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, filepath.Join(dir, e.Name()))
	}
	return names
}

// readLines returns the non-empty lines of a file (a line can be long, so no Scanner).
func readLines(t *testing.T, path string) [][]byte {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	r := bufio.NewReader(f)
	var lines [][]byte
	for {
		line, err := r.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			lines = append(lines, line)
		}
		if errors.Is(err, io.EOF) {
			return lines
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

// assertNoPersonalData fails when any file in dir carries a personal key or value.
func assertNoPersonalData(t *testing.T, dir string) {
	t.Helper()
	for _, p := range outputFiles(t, dir) {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		for _, needle := range append(append([]string{}, personalKeys...), personalValues...) {
			if bytes.Contains(data, []byte(needle)) {
				t.Errorf("%s contains %q", p, needle)
			}
		}
	}
}

// translateAll runs Translate over every line of the files and returns the events and counters.
func translateAll(t *testing.T, files []string) (events []otel.Event, untranslatable, ignored int) {
	t.Helper()
	for _, p := range files {
		for _, line := range readLines(t, p) {
			ev, bad, ign, err := otel.Translate(line)
			if err != nil {
				t.Fatal(err)
			}
			events = append(events, ev...)
			untranslatable += bad
			ignored += ign
		}
	}
	return events, untranslatable, ignored
}

func TestProof_LighthouseFileHasNoPersonalData(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "otel")
	c := startCollector(t, otelcollector.Options{OtelDir: dir})
	sendFixture(t, c, claudeFixture)
	c.stop(t)

	assertNoPersonalData(t, dir)
	events, bad, ignored := translateAll(t, outputFiles(t, dir))
	if len(events) != 1 {
		t.Fatalf("events = %+v, want the one claude-code event", events)
	}
	if events[0].SessionKey != "sess-claude-1" || events[0].Harness != "claude-code" {
		t.Errorf("event = %+v, want claude-code session sess-claude-1", events[0])
	}
	if bad != 0 || ignored != 0 {
		t.Errorf("untranslatable = %d, ignoredSignals = %d, want 0 and 0", bad, ignored)
	}
	if events[0].Issue != 7 || events[0].Tokens.Input != 100 {
		t.Errorf("the allowlist dropped a key the ingest reads: %+v", events[0])
	}
}

// gunzipIfNeeded undoes the gzip the otlphttp exporter applies by default.
func gunzipIfNeeded(t *testing.T, r *http.Request, body []byte) []byte {
	t.Helper()
	if r.Header.Get("Content-Encoding") != "gzip" {
		return body
	}
	zr, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		t.Error(err) // not Fatal: this runs on the httptest handler goroutine
		return body
	}
	out, err := io.ReadAll(zr)
	if err != nil {
		t.Error(err)
		return body
	}
	return out
}

func TestProof_ForwardKeepsAttributesUnchanged(t *testing.T) {
	requireBin(t)
	var mu sync.Mutex
	got := map[string][]byte{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		got[r.URL.Path] = append(got[r.URL.Path], gunzipIfNeeded(t, r, b)...)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	dir := filepath.Join(t.TempDir(), "otel")
	c := startCollector(t, otelcollector.Options{OtelDir: dir, Forward: &otelcollector.Forward{Endpoint: srv.URL}})
	sendFixture(t, c, claudeFixture)
	c.stop(t)

	mu.Lock()
	defer mu.Unlock()
	// The exporter sends protobuf: strings are raw bytes in it, so the keys and values are searchable.
	logs := got[pathLogs]
	if len(logs) == 0 {
		t.Fatalf("forward received no logs; paths: %v", keysOf(got))
	}
	for _, needle := range append(append([]string{}, personalKeys...), personalValues...) {
		if !bytes.Contains(logs, []byte(needle)) {
			t.Errorf("forwarded logs lack %q", needle)
		}
	}
	for _, path := range []string{pathMetrics, pathTraces} {
		if !bytes.Contains(got[path], []byte(artificialMail)) {
			t.Errorf("forwarded %s lacks the untouched user.email", path)
		}
	}
}

// reviewBatch is one OTLP/JSON request with two Codex resources: a review of review-run
// (lighthouse.review_id) and an ordinary session, each with one usage record.
func reviewBatch() []byte {
	resource := func(conversation, mail, extra string) string {
		return `{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"codex_exec"}}` + extra + `]},` +
			`"scopeLogs":[{"logRecords":[{"observedTimeUnixNano":"1766700000000000000","attributes":[` +
			`{"key":"event.name","value":{"stringValue":"codex.sse_event"}},{"key":"event.kind","value":{"stringValue":"response.completed"}},` +
			`{"key":"conversation.id","value":{"stringValue":"` + conversation + `"}},{"key":"model","value":{"stringValue":"gpt-6.3-astra"}},` +
			`{"key":"user.email","value":{"stringValue":"` + mail + `"}},` +
			`{"key":"input_token_count","value":{"stringValue":"10"}},{"key":"output_token_count","value":{"stringValue":"5"}}]}]}]}`
	}
	return []byte(`{"resourceLogs":[` +
		resource(convReview, "reviewer@example.invalid", `,{"key":"lighthouse.review_id","value":{"stringValue":"attempt-1:1"}}`) + `,` +
		resource(convWork, artificialMail, "") + `]}`)
}

// A review sent nothing out of the machine before review-run got telemetry, and still does not:
// the forward endpoint gets the other record of the same request, the local file gets both.
func TestProof_ForwardDropsReviewRecords(t *testing.T) {
	requireBin(t)
	var mu sync.Mutex
	got := map[string][]byte{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		got[r.URL.Path] = append(got[r.URL.Path], gunzipIfNeeded(t, r, b)...)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	dir := filepath.Join(t.TempDir(), "otel")
	c := startCollector(t, otelcollector.Options{OtelDir: dir, Forward: &otelcollector.Forward{Endpoint: srv.URL}})
	c.post(t, pathLogs, reviewBatch())
	time.Sleep(flushWait)
	c.stop(t)

	mu.Lock()
	defer mu.Unlock()
	if !bytes.Contains(got[pathLogs], []byte(convWork)) || !bytes.Contains(got[pathLogs], []byte(artificialMail)) {
		t.Errorf("forward lacks the ordinary record; paths: %v", keysOf(got))
	}
	for p, body := range got {
		for _, needle := range []string{convReview, "reviewer@example.invalid", "lighthouse.review_id"} {
			if bytes.Contains(body, []byte(needle)) {
				t.Errorf("forwarded %s contains %q of the review", p, needle)
			}
		}
	}
	events, _, _ := translateAll(t, outputFiles(t, dir))
	if len(events) != 2 || events[0].SessionKey != convReview || events[1].SessionKey != convWork {
		t.Errorf("local events = %+v, want conv-review and conv-work", events)
	}
}

func keysOf(m map[string][]byte) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

// assertFileLacks fails for each banned string that the file at path contains.
func assertFileLacks(t *testing.T, path string, banned ...string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range banned {
		if bytes.Contains(data, []byte(b)) {
			t.Errorf("file contains %q", b)
		}
	}
}

func TestProof_CodexFileHasOnlyWhatIngestReads(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "otel")
	c := startCollector(t, otelcollector.Options{OtelDir: dir})
	sendFixture(t, c, codexFixture)
	c.stop(t)

	files := outputFiles(t, dir)
	if len(files) != 1 || filepath.Base(files[0]) != "lighthouse-logs.jsonl" {
		t.Fatalf("files in otel_dir = %v, want only lighthouse-logs.jsonl (no traces or metrics file)", files)
	}
	assertFileLacks(t, files[0], "delta", "auth", "fs.read", "append_items", "span.outside.every.list", "resourceSpans", "resourceMetrics")
	// The delta event is in the same batch as the completed one: when the filter errored
	// on it (error_mode propagate) the whole batch would be gone and this would be 0.
	events, bad, ignored := translateAll(t, files)
	if len(events) != 1 || events[0].SessionKey != "conv-codex-1" || events[0].Tokens != codexFixtureTokens {
		t.Errorf("events = %+v, want only the response.completed event", events)
	}
	if bad != 0 || ignored != 0 {
		t.Errorf("untranslatable = %d, ignoredSignals = %d, want 0 and 0", bad, ignored)
	}
	assertNoPersonalData(t, dir)
}

func TestProof_PermissionsAndNoPersonalDataInAnyFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "otel")
	c := startCollector(t, otelcollector.Options{OtelDir: dir})
	sendFixture(t, c, claudeFixture)
	c.stop(t)

	assertNoPersonalData(t, dir)
	for _, banned := range []string{"lighthouse-traces.jsonl", "lighthouse-metrics.jsonl"} {
		if _, err := os.Stat(filepath.Join(dir, banned)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s exists (err %v)", banned, err)
		}
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o700 {
		t.Errorf("otel_dir mode = %v, want 0700", info.Mode().Perm())
	}
	files := outputFiles(t, dir)
	if len(files) == 0 {
		t.Fatal("no file in otel_dir: the permission loop would be vacuous")
	}
	for _, p := range files {
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Errorf("%s mode = %v, want 0600 (UMask=0077 of the unit)", p, fi.Mode().Perm())
		}
	}
}

// rotationBatch builds one OTLP/JSON log batch of n claude-code api_request records whose
// sequences start at first.
func rotationBatch(first, n int) []byte {
	var recs []string
	for i := 0; i < n; i++ {
		recs = append(recs, fmt.Sprintf(`{"timeUnixNano":"%d","body":{"stringValue":"claude_code.api_request"},"attributes":[`+
			`{"key":"event.name","value":{"stringValue":"api_request"}},{"key":"session.id","value":{"stringValue":"sess-rot"}},`+
			`{"key":"event.sequence","value":{"intValue":"%d"}},{"key":"model","value":{"stringValue":"claude-sonnet-5-5"}},`+
			`{"key":"input_tokens","value":{"intValue":"1"}}]}`, 1766700000000000000+int64(first+i), first+i))
	}
	return []byte(`{"resourceLogs":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"claude-code"}}]},` +
		`"scopeLogs":[{"logRecords":[` + strings.Join(recs, ",") + `]}]}]}`)
}

// TestProof_RotationCollectorWritesNoDuplicateSourceIDs rotates the file with a 1 MB limit
// and checks that the collector itself writes each event once across the rotated files. It
// does not prove the ingest side: the double read of collectOtel over a rotated directory
// (path/inode re-read, dedupe on SourceID) lives in another package and stays an open point
// of the PR body. Batches are small and spaced out so that every export stays well under
// max_megabytes (a single write above the limit is rejected by the rotating writer).
func TestProof_RotationCollectorWritesNoDuplicateSourceIDs(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "otel")
	c := startCollector(t, otelcollector.Options{OtelDir: dir, MaxSizeMB: 1})
	const batches, perBatch = 120, 100
	for b := 0; b < batches; b++ {
		c.post(t, pathLogs, rotationBatch(b*perBatch, perBatch))
		time.Sleep(300 * time.Millisecond) // longer than the batch processor's 200 ms timeout
	}
	time.Sleep(flushWait)
	c.stop(t)

	files, err := filepath.Glob(filepath.Join(dir, logsGlob))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) < 2 {
		t.Fatalf("files = %v, want a rotated file next to lighthouse-logs.jsonl", files)
	}
	events, bad, _ := translateAll(t, files)
	seen := map[string]bool{}
	for _, e := range events {
		if seen[e.SourceID] {
			t.Errorf("duplicate source id %s", e.SourceID)
		}
		seen[e.SourceID] = true
	}
	if len(seen) == 0 {
		t.Error("no events in the rotated files")
	}
	if bad != 0 {
		t.Errorf("untranslatable = %d", bad)
	}
	if len(seen) > batches*perBatch {
		t.Errorf("%d distinct events, more than the %d sent", len(seen), batches*perBatch)
	}
	t.Logf("rotation: %d files, %d distinct events of %d sent (max_backups drops the oldest)", len(files), len(seen), batches*perBatch)
}

// The tests below need no binary: they pin what the fixtures contain and what the ingest
// makes of them, so a fixture edit cannot silently weaken the proofs above.

func TestFixtures_ClaudeCodeIngestReadsOneEventAndIgnoresTheRest(t *testing.T) {
	sig := signals(t, claudeFixture)
	events, bad, ignored, err := otel.Translate(sig[pathLogs])
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || bad != 0 || ignored != 0 {
		t.Fatalf("logs: events=%d untranslatable=%d ignored=%d, want 1, 0, 0", len(events), bad, ignored)
	}
	if e := events[0]; e.SessionKey != "sess-claude-1" || e.Issue != 7 || e.Tokens.Input != 100 {
		t.Errorf("event = %+v", e)
	}
	assertIgnoredSignals(t, sig, pathMetrics, pathTraces)
}

// assertIgnoredSignals fails for each path whose payload the ingest does not skip as one ignored signal.
func assertIgnoredSignals(t *testing.T, sig map[string][]byte, paths ...string) {
	t.Helper()
	for _, path := range paths {
		events, bad, ignored, _ := otel.Translate(sig[path])
		if len(events) != 0 || bad != 0 || ignored != 1 {
			t.Errorf("%s: events=%d untranslatable=%d ignored=%d, want 0, 0, 1", path, len(events), bad, ignored)
		}
	}
}

func TestFixtures_ClaudeCodeCarriesEveryPersonalKey(t *testing.T) {
	raw, err := os.ReadFile(claudeFixture)
	if err != nil {
		t.Fatal(err)
	}
	for _, needle := range append(append([]string{}, personalKeys...), personalValues...) {
		if !bytes.Contains(raw, []byte(needle)) {
			t.Errorf("fixture lacks %q: the proofs would pass for the wrong reason", needle)
		}
	}
}

func TestFixtures_CodexHasOneUsageEventAndNoiseTheFilterMustDrop(t *testing.T) {
	sig := signals(t, codexFixture)
	events, bad, ignored, err := otel.Translate(sig[pathLogs])
	if err != nil {
		t.Fatal(err)
	}
	// The delta record and the completed records without tokens are known skips for the ingest,
	// so they count as neither event nor bad.
	if len(events) != 1 || bad != 0 || ignored != 0 || events[0].SessionKey != "conv-codex-1" || events[0].Tokens != codexFixtureTokens {
		t.Fatalf("logs: events=%+v untranslatable=%d ignored=%d", events, bad, ignored)
	}
	logs := string(sig[pathLogs])
	if strings.Count(logs, "response.output_text.delta") != 1 || strings.Count(logs, "response.completed") != 3 {
		t.Error("the fixture must hold one delta record and three completed records (tokens, duration only, error)")
	}
	assertCodexSpans(t, sig[pathTraces])
}

// assertCodexSpans checks the span payload holds each noise span and that the ingest skips it.
func assertCodexSpans(t *testing.T, payload []byte) {
	t.Helper()
	spans := string(payload)
	for _, name := range []string{`"auth"`, `"fs.read"`, `"append_items"`, "span.outside.every.list"} {
		if !strings.Contains(spans, name) {
			t.Errorf("fixture lacks span %s", name)
		}
	}
	if _, _, ign, _ := otel.Translate(payload); ign != 1 {
		t.Errorf("spans ignored = %d, want 1", ign)
	}
}
