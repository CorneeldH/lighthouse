package hubsync

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/levellog"
)

// ErrRefused is the hub refusing the whole request (401, 403, 409). Send records it as a Refusal.
var ErrRefused = errors.New("hub refuses")

// ingestPath is the hub's route for a send.
const ingestPath = "/api/hub/ingest"

const (
	maxAnswerBytes = 64 << 10
	maxDetail      = 200
	sendTimeout    = 60 * time.Second
)

// LogRepo is one repository whose logbook is sent, under its slug.
type LogRepo struct{ Root, Slug string }

// SendEnv is what Send needs. Client and Now default to a client with a timeout and time.Now.
type SendEnv struct {
	Hub     hostconfig.Hub
	DB      *sql.DB
	State   State
	Roots   PathRoots
	Repos   []LogRepo
	Home    string
	Client  *http.Client
	Version string // lighthouse version of this machine
	Now     func() time.Time
}

// SendResult says what a Send delivered: items and log lines the hub confirmed (parents not
// counted), items it quarantined, and the hub version it last heard.
type SendResult struct {
	Items, Log, Quarantined int
	Skipped                 bool
	HubVersion              string
}

// Send delivers to the hub what changed since the cursors: the exported rows (with their parents)
// and the new logbook lines, in requests of at most MaxRequestBytes, in Seq order. A cursor only
// moves over what the hub confirmed or what went into the quarantine. Without a hub URL, or with
// the send lock held elsewhere, it does nothing (Skipped). A refusal (401, 403, 409) is recorded
// and returned as ErrRefused; any other failure is a plain error, with the cursors where they were.
func Send(ctx context.Context, env SendEnv) (SendResult, error) {
	if env.Hub.URL == "" {
		return SendResult{Skipped: true}, nil
	}
	unlock, ok, err := env.State.TryLock()
	if err != nil {
		return SendResult{}, err
	}
	if !ok {
		return SendResult{Skipped: true}, nil
	}
	defer unlock()
	s, err := newSender(ctx, env)
	if err != nil {
		return SendResult{}, err
	}
	err = s.run(ctx)
	return s.res, err
}

// sender is one Send in progress: the batches still to go and what it learned on the way.
type sender struct {
	env      SendEnv
	o        *outbox
	queue    []batch
	res      SendResult
	rows     int64
	tracker  *rowsTracker
	released bool // the quarantine was checked against the hub's version
	overhead int
}

func newSender(ctx context.Context, env SendEnv) (*sender, error) {
	if env.Client == nil {
		env.Client = &http.Client{Timeout: sendTimeout}
	}
	if env.Now == nil {
		env.Now = time.Now
	}
	s := &sender{env: env}
	s.overhead = encodedSize(s.request(nil, []LogLine{})) - 1
	rows, err := env.State.RowsCursor()
	if err != nil {
		return nil, err
	}
	s.rows = rows
	items, err := Export(ctx, env.DB, rows, env.Roots)
	if err != nil {
		return nil, err
	}
	return s, s.plan(items)
}

// plan fills the queue: exported items minus what is in the quarantine, then the log lines.
// A parent whose own Seq is in the export range is a unit too, so its change is delivered even
// when every item that points at it drops out.
func (s *sender) plan(items []Item) error {
	scrubSourceIDs(items)
	quarantined, err := s.env.State.Quarantine()
	if err != nil {
		return err
	}
	held := map[string]bool{}
	for _, q := range quarantined {
		held[entryKey(q.Item)] = true
	}
	s.o = newOutbox(items)
	s.tracker = newRowsTracker(s.inRange(items))
	p := newPacker(s.o, s.overhead)
	for _, it := range items {
		s.place(p, it, held[entryKey(it)])
	}
	lines, err := s.logUnits()
	if err != nil {
		return err
	}
	for _, u := range lines {
		p.add(u)
	}
	s.queue = p.batches()
	if len(s.queue) == 0 && len(quarantined) > 0 {
		s.queue = []batch{{probe: true}}
	}
	return s.moveRows()
}

// inRange lists the Seqs above the rows cursor: what the cursor may only pass once settled.
func (s *sender) inRange(items []Item) []int64 {
	var seqs []int64
	for _, it := range items {
		if it.Seq > s.rows {
			seqs = append(seqs, it.Seq)
		}
	}
	return seqs
}

// place queues one exported item. One held in the quarantine is settled without being sent (and,
// as a parent, left out of every request); a parent at or below the cursor is only context.
func (s *sender) place(p *packer, it Item, held bool) {
	switch {
	case held:
		s.setAside(it)
	case it.Parent && it.Seq <= s.rows:
	default:
		p.add(itemUnit(it, nil))
	}
}

// setAside settles an exported item that is not sent; a parent is no longer placed as context.
func (s *sender) setAside(it Item) {
	if it.Parent {
		s.o.skip[itemKey(it)] = true
	}
	s.tracker.settle(it.Seq)
}

// scrubSourceIDs puts each item's source id in its wire form.
func scrubSourceIDs(items []Item) {
	for i := range items {
		items[i].SourceID = wireSourceID(items[i].Source, items[i].SourceID)
	}
}

// logUnits reads every repository's logbook from its cursor, once per logbook file.
func (s *sender) logUnits() ([]unit, error) {
	seen := map[string]bool{}
	var out []unit
	for _, r := range s.env.Repos {
		key, err := levellog.FileKey(r.Root)
		if err != nil {
			return nil, err
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		units, err := s.repoLog(r, key)
		if err != nil {
			return nil, err
		}
		out = append(out, units...)
	}
	return out, nil
}

// repoLog turns the new lines of one logbook into units. The lines travel under the file key of
// the logbook's generation, logGeneration, which also keys the cursor: a logbook written again
// from the start reads from 0 and never reuses an offset the hub already holds. A file with
// nothing new to send but a moved end (only lines that do not parse) moves its cursor right away.
func (s *sender) repoLog(r LogRepo, file string) ([]unit, error) {
	head, err := levellog.Head(r.Root)
	if err != nil || head == "" {
		return nil, err
	}
	key := logGeneration(file, head)
	off, err := s.env.State.LogCursor(key)
	if err != nil {
		return nil, err
	}
	lines, next, err := levellog.ReadFrom(r.Root, off)
	if err != nil {
		return nil, fmt.Errorf("hub: read logbook of %s: %w", r.Slug, err)
	}
	if len(lines) == 0 && next != off {
		return nil, s.env.State.SetLogCursor(key, next)
	}
	units := make([]unit, 0, len(lines))
	for i, l := range lines {
		end := next
		if i+1 < len(lines) {
			end = lines[i+1].Offset
		}
		units = append(units, logUnit(LogLine{
			FileKey: key, Offset: l.Offset, Repo: r.Slug, Component: l.Component, At: l.At,
			Line: ScrubHome(l.Text, s.env.Home),
		}, end))
	}
	return units, nil
}

// logGeneration is the file key of one generation of a logbook: its file key and its head.
func logGeneration(file, head string) string { return file + "-" + head }

// run sends the queue front to back; a batch the hub answers in part goes back to the front.
func (s *sender) run(ctx context.Context) error {
	for len(s.queue) > 0 {
		b := s.queue[0]
		s.queue = s.queue[1:]
		if err := s.exchange(ctx, b); err != nil {
			return err
		}
	}
	return nil
}

func (s *sender) request(items []Item, lines []LogLine) Request {
	if items == nil {
		items = []Item{}
	}
	return Request{Protocol: ProtocolVersion, Version: s.env.Version, Machine: s.env.Hub.Machine, Items: items, Log: lines}
}

// exchange sends one batch and acts on the answer.
func (s *sender) exchange(ctx context.Context, b batch) error {
	items, from := s.o.expand(b)
	code, resp, detail, err := s.post(ctx, s.request(items, logLines(b)))
	if err != nil {
		return err
	}
	if err := s.heard(resp.Version); err != nil {
		return err
	}
	switch {
	case code >= 200 && code < 300:
		return s.accepted(b)
	case code == http.StatusBadRequest:
		return s.rejected(b, items, from, resp, detail)
	case code == http.StatusRequestEntityTooLarge:
		return s.tooLarge(b)
	case code == http.StatusUnauthorized || code == http.StatusForbidden || code == http.StatusConflict:
		return s.refuse(code, detail)
	default:
		return fmt.Errorf("hub: status %d: %s", code, detail)
	}
}

// heard notes the hub's version. The first version heard releases the quarantine entries kept
// under another one; they are sent in this Send, after the queue, in Seq order.
func (s *sender) heard(version string) error {
	if version == "" {
		return nil
	}
	s.res.HubVersion = version
	if s.released {
		return nil
	}
	s.released = true
	list, err := s.env.State.ReleaseOn(version)
	if err != nil {
		return err
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Item.Seq < list[j].Item.Seq })
	p := newPacker(s.o, s.overhead)
	for i := range list {
		p.add(itemUnit(list[i].Item, &list[i]))
	}
	s.queue = append(s.queue, p.batches()...)
	return nil
}

func (s *sender) accepted(b batch) error {
	if err := s.env.State.ClearRefusal(); err != nil {
		return err
	}
	return s.confirm(b)
}

// confirm moves the cursors over b, counts it, and takes its released entries out of the
// quarantine.
func (s *sender) confirm(b batch) error {
	ends := map[string]int64{}
	var released []Quarantined
	for _, u := range b.units {
		switch {
		case u.exported():
			s.tracker.settle(u.item.Seq)
		case u.isItem:
			released = append(released, *u.released)
		default:
			ends[u.line.FileKey] = max(ends[u.line.FileKey], u.end)
		}
		if u.isItem && !u.item.Parent {
			s.res.Items++
		}
	}
	if err := s.moveRows(); err != nil {
		return err
	}
	for key, end := range ends {
		if err := s.env.State.SetLogCursor(key, end); err != nil {
			return err
		}
	}
	s.res.Log += len(logLines(b))
	if len(released) == 0 {
		return nil
	}
	return s.env.State.Remove(released)
}

// moveRows stores the cursor the tracker allows, when it is higher.
func (s *sender) moveRows() error {
	seq := s.tracker.cursor()
	if seq <= s.rows {
		return nil
	}
	if err := s.env.State.SetRowsCursor(seq); err != nil {
		return err
	}
	s.rows = seq
	return nil
}

// rejected quarantines the items a 400 names (each index once) and puts the rest of b back at the
// front. A rejected parent is quarantined and left out of every later request of this Send.
func (s *sender) rejected(b batch, items []Item, from []int, resp Response, detail string) error {
	drop := map[int]bool{}
	named := map[int]bool{}
	for _, r := range resp.Rejected {
		if r.Index < 0 || r.Index >= len(items) || named[r.Index] {
			continue
		}
		named[r.Index] = true
		if err := s.quarantine(items[r.Index], resp.Version, r.Reason); err != nil {
			return err
		}
		if from[r.Index] < 0 {
			s.o.skip[itemKey(items[r.Index])] = true
			continue
		}
		drop[from[r.Index]] = true
	}
	if len(named) == 0 {
		return fmt.Errorf("hub: status 400 without a rejected item: %s", detail)
	}
	return s.requeue(b, drop)
}

// requeue puts b without the dropped units back at the front. A dropped exported item is set
// aside; a dropped released entry leaves the quarantine for its new entry.
func (s *sender) requeue(b batch, drop map[int]bool) error {
	var rest batch
	var replaced []Quarantined
	for i, u := range b.units {
		switch {
		case !drop[i]:
			rest.units = append(rest.units, u)
		case u.exported():
			s.setAside(u.item)
		default:
			replaced = append(replaced, *u.released)
		}
	}
	if len(replaced) > 0 {
		if err := s.env.State.Remove(replaced); err != nil {
			return err
		}
	}
	if len(rest.units) > 0 {
		s.queue = append([]batch{rest}, s.queue...)
	}
	return s.moveRows()
}

// tooLarge halves b for a 413; a single item that is still too large goes into the quarantine.
func (s *sender) tooLarge(b batch) error {
	if len(b.units) > 1 {
		first, second := b.halves()
		s.queue = append([]batch{first, second}, s.queue...)
		return nil
	}
	if len(b.units) == 0 || !b.units[0].isItem {
		return errors.New("hub: status 413 for a request that cannot be split")
	}
	if err := s.quarantine(b.units[0].item, s.res.HubVersion, "request too large"); err != nil {
		return err
	}
	return s.requeue(b, map[int]bool{0: true})
}

func (s *sender) quarantine(it Item, version, reason string) error {
	if version == "" {
		version = s.res.HubVersion
	}
	s.res.Quarantined++
	return s.env.State.AddQuarantine(Quarantined{Item: it, HubVersion: version, Reason: reason})
}

func (s *sender) refuse(code int, detail string) error {
	err := s.env.State.SetRefusal(Refusal{Status: code, Detail: detail, At: s.env.Now()})
	if err != nil {
		return err
	}
	return fmt.Errorf("%w: status %d: %s", ErrRefused, code, detail)
}

// post sends req with the token read from Hub.TokenFile now. detail is the start of the answer,
// for a message; the token never appears in it.
func (s *sender) post(ctx context.Context, req Request) (code int, resp Response, detail string, err error) {
	body, err := json.Marshal(req)
	if err != nil {
		return 0, resp, "", fmt.Errorf("hub: encode request: %w", err)
	}
	token, err := readToken(s.env.Hub.TokenFile)
	if err != nil {
		return 0, resp, "", err
	}
	url := strings.TrimRight(s.env.Hub.URL, "/") + ingestPath
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return 0, resp, "", fmt.Errorf("hub: %w", err)
	}
	hreq.Header.Set("Content-Type", "application/json")
	hreq.Header.Set("Authorization", "Bearer "+token)
	hresp, err := s.env.Client.Do(hreq)
	if err != nil {
		return 0, resp, "", fmt.Errorf("hub: send: %w", err)
	}
	defer func() { _ = hresp.Body.Close() }()
	data, _ := io.ReadAll(io.LimitReader(hresp.Body, maxAnswerBytes))
	_ = json.Unmarshal(data, &resp) // an answer without JSON leaves resp empty
	return hresp.StatusCode, resp, answerDetail(hresp.StatusCode, data), nil
}

func readToken(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("hub: read token file: %w", err)
	}
	token := strings.TrimSpace(string(data))
	if token == "" {
		return "", errors.New("hub: token file is empty")
	}
	return token, nil
}

// answerDetail is the first line of the answer, cut short, or the status text without one.
func answerDetail(code int, data []byte) string {
	line, _, _ := strings.Cut(strings.TrimSpace(string(data)), "\n")
	if len(line) > maxDetail {
		line = line[:maxDetail]
	}
	if line == "" {
		return http.StatusText(code)
	}
	return line
}
