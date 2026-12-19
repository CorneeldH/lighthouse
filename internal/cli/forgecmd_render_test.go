package cli

import (
	"bytes"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

func TestRenderComment(t *testing.T) {
	got := renderPostedComment(protocol.Comment{ID: 7, Author: "ann", Body: "hi", CreatedAt: "t0", URL: "u0"})
	want := map[string]any{"id": int64(7), "author": "ann", "body": "hi", "created_at": "t0", "url": "u0"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
}

func TestRenderAdvisory(t *testing.T) {
	got := renderAdvisory(forge.Advisory{ID: "GHSA-1", URL: "u1"})
	want := map[string]any{"id": "GHSA-1", "url": "u1"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
}

func TestRenderMilestoneURL(t *testing.T) {
	m := forge.Milestone{Number: 3, Title: "T", State: "open", URL: "u2"}
	const key = "url"
	if got := renderMilestoneWithURL(m); got[key] != "u2" {
		t.Fatalf("url = %v", got[key])
	}
	if _, ok := renderMilestone(m)[key]; ok {
		t.Fatal("the read renderer must not gain a url key")
	}
}

func TestEmitReturnsTextError(t *testing.T) {
	var buf bytes.Buffer
	e := &forgeEnv{out: &buf}
	cmd := &cobra.Command{}
	boom := errors.New("boom")
	failing := func(io.Writer) error { return boom }
	if err := e.emit(cmd, false, failing, func() any { return nil }); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if err := e.emit(cmd, true, failing, func() any { return map[string]any{"a": 1} }); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `"a"`) {
		t.Fatalf("json = %q", buf.String())
	}
}

func TestAddJSONFlag(t *testing.T) {
	cmd := &cobra.Command{}
	p := addJSONFlag(cmd)
	if err := cmd.Flags().Parse([]string{"--json"}); err != nil || !*p {
		t.Fatalf("err=%v p=%v", err, *p)
	}
}
