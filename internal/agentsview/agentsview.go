// Package agentsview knows the optional agentsview integration: how to recognise a running
// instance and the paths of its API and pages.
package agentsview

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

// Constants verified from the upstream source of agentsview
// (https://github.com/kenn-io/agentsview), issue #792 task 1.
const (
	// ProbePath answers `{"instance_id":"…","ok":true,"healthy":true,"service":"agentsview","version":"v0.51.0","pid":12345}`.
	ProbePath = "/api/ping"
	// Marker is the value of the JSON field `service` that identifies agentsview.
	Marker = "agentsview"
	// SessionPath is the page of one session, appended to the base URL.
	SessionPath = "/sessions/{session}"
	// InstallLink is the installer: `curl -fsSL https://agentsview.io/install.sh | bash`.
	InstallLink = "https://agentsview.io/install.sh"
)

const probeTimeout = 2 * time.Second

// Probe reports whether url is a running agentsview. Another service, or a 401 (require_auth),
// is no proof and gives false. A connection error returns false with the error.
func Probe(ctx context.Context, url string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(url, "/")+ProbePath, nil)
	if err != nil {
		return false, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return false, nil
	}
	var body struct {
		Service string `json:"service"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&body); err != nil {
		return false, nil
	}
	return body.Service == Marker, nil
}
