package hubsync

import (
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
)

// HandlerDeps are what the hub's ingest handler reads from. Now defaults to time.Now.
type HandlerDeps struct {
	Hub     hostconfig.Hub
	DB      *sql.DB
	Version string // lighthouse version of the hub
	Now     func() time.Time
}

// NewHandler returns the hub's ingest handler. It reads every [hub.machines] token file on each
// request and compares the bearer with each of them in constant time, which names the machine.
// No bearer is 401; an unknown token, or a request for another machine, 403; a token file that is
// unreadable or empty 500 (an empty bearer never gets in); another protocol 409; a body above
// MaxRequestBytes 413; broken JSON or a rejected record 400. Every answer carries Protocol and
// Version, and a refusal a detail.
func NewHandler(d HandlerDeps) http.Handler {
	if d.Now == nil {
		d.Now = time.Now
	}
	return &ingestHandler{d: d}
}

type ingestHandler struct{ d HandlerDeps }

// answer is the JSON body of every reply: the Response with a human detail on a refusal.
type answer struct {
	Response
	Detail string `json:"detail,omitempty"`
}

// outcome is what one request comes to.
type outcome struct {
	status int
	resp   Response
	detail string
}

func refusal(status int, format string, args ...any) outcome {
	return outcome{status: status, detail: fmt.Sprintf(format, args...)}
}

func (h *ingestHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	o := h.serve(r)
	o.resp.Protocol, o.resp.Version = ProtocolVersion, h.d.Version
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(o.status)
	_ = json.NewEncoder(w).Encode(answer{Response: o.resp, Detail: o.detail})
}

func (h *ingestHandler) serve(r *http.Request) outcome {
	if r.Method != http.MethodPost {
		return refusal(http.StatusMethodNotAllowed, "method %s not allowed", r.Method)
	}
	machine, refused := h.authenticate(r)
	if refused != nil {
		return *refused
	}
	req, refused := readRequest(r)
	if refused != nil {
		return *refused
	}
	if req.Protocol != ProtocolVersion {
		return refusal(http.StatusConflict, "protocol %d; the hub speaks %d", req.Protocol, ProtocolVersion)
	}
	if req.Machine != machine {
		return refusal(http.StatusForbidden, "machine %q does not belong to the token", req.Machine)
	}
	resp, err := Ingest(r.Context(), h.d.DB, machine, req, h.d.Now())
	switch {
	case errors.Is(err, ErrRejected):
		return outcome{status: http.StatusBadRequest, resp: resp, detail: "records rejected"}
	case err != nil:
		return refusal(http.StatusInternalServerError, "ingest failed")
	default:
		return outcome{status: http.StatusOK, resp: resp}
	}
}

// authenticate names the machine of the bearer token, or the refusal.
func (h *ingestHandler) authenticate(r *http.Request) (string, *outcome) {
	got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		o := refusal(http.StatusUnauthorized, "missing bearer token")
		return "", &o
	}
	machine, err := h.machineOf(strings.TrimSpace(got))
	if err != nil {
		o := refusal(http.StatusInternalServerError, "machine token file unreadable or empty")
		return "", &o
	}
	if machine == "" {
		o := refusal(http.StatusForbidden, "unknown bearer token")
		return "", &o
	}
	return machine, nil
}

// machineOf compares token with every machine's token, read now, without stopping at a match.
func (h *ingestHandler) machineOf(token string) (string, error) {
	names := make([]string, 0, len(h.d.Hub.Machines))
	for n := range h.d.Hub.Machines {
		names = append(names, n)
	}
	sort.Strings(names)
	match := ""
	for _, n := range names {
		want, err := readToken(h.d.Hub.Machines[n].TokenFile)
		if err != nil {
			return "", fmt.Errorf("machine %s: %w", n, err)
		}
		if subtle.ConstantTimeCompare([]byte(token), []byte(want)) == 1 {
			match = n
		}
	}
	return match, nil
}

// readRequest decodes the body, refusing one above MaxRequestBytes.
func readRequest(r *http.Request) (Request, *outcome) {
	var req Request
	tooLarge := refusal(http.StatusRequestEntityTooLarge, "request above %d bytes", MaxRequestBytes)
	if r.ContentLength > MaxRequestBytes {
		return req, &tooLarge
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, MaxRequestBytes+1))
	if err != nil {
		o := refusal(http.StatusBadRequest, "read request: %v", err)
		return req, &o
	}
	if len(data) > MaxRequestBytes {
		return req, &tooLarge
	}
	if err := json.Unmarshal(data, &req); err != nil {
		o := refusal(http.StatusBadRequest, "broken JSON: %v", err)
		return req, &o
	}
	return req, nil
}
