package server

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/inbox"
)

func inboxDeps(read func(context.Context) (inbox.InboxBody, error)) Deps {
	d := testDeps(populated(), nil)
	d.Inbox = read
	return d
}

func TestInboxEndpointServesBody(t *testing.T) {
	rec := get(New(testSite(), inboxDeps(
		func(context.Context) (inbox.InboxBody, error) { return inbox.InboxBody{}, nil })), "/api/inbox")
	if rec.Code != 200 {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	body := decode(t, rec.Body.Bytes())
	const empty = "[]"
	if string(body["needs_action"]) != empty || string(body["needs_session"]) != empty ||
		string(body["empty_milestones"]) != empty {
		t.Errorf("body = %s, want all three lists as []", rec.Body)
	}
}

func TestInboxEndpointMapsForgeError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"not configured", fmt.Errorf("x: %w", forge.ErrNotConfigured), 503},
		{"plain error", errors.New("github: 500"), 502},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := get(New(testSite(), inboxDeps(
				func(context.Context) (inbox.InboxBody, error) { return inbox.InboxBody{}, c.err })), "/api/inbox")
			if rec.Code != c.want {
				t.Fatalf("status = %d, want %d, body %s", rec.Code, c.want, rec.Body)
			}
		})
	}
}
