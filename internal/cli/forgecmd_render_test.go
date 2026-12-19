package cli

import (
	"bytes"
	"errors"
	"io"
	"sort"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

func sortedKeys(m map[string]any) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return strings.Join(keys, ",")
}

func TestRenderComment(t *testing.T) {
	got := renderPostedComment(protocol.Comment{ID: 7, Author: "ann", Body: "hi", CreatedAt: "2026-01-02T03:04:05Z", URL: "https://x/c/7"})
	if k := sortedKeys(got); k != "author,body,created_at,id,url" {
		t.Fatalf("keys = %s", k)
	}
	if got["id"] != int64(7) || got["url"] != "https://x/c/7" || got["author"] != "ann" {
		t.Fatalf("values = %v", got)
	}
}

func TestRenderAdvisory(t *testing.T) {
	got := renderAdvisory(forge.Advisory{ID: "GHSA-1", URL: "https://x/a"})
	if k := sortedKeys(got); k != "id,url" {
		t.Fatalf("keys = %s", k)
	}
	if got["id"] != "GHSA-1" || got["url"] != "https://x/a" {
		t.Fatalf("values = %v", got)
	}
}

func TestRenderMilestoneURL(t *testing.T) {
	m := forge.Milestone{Number: 3, Title: "T", State: "open", URL: "https://x/m/3"}
	if got := renderMilestoneWithURL(m); got["url"] != "https://x/m/3" {
		t.Fatalf("url = %v", got["url"])
	}
	if _, ok := renderMilestone(m)["url"]; ok {
		t.Fatal("the read renderer must not gain a url key")
	}
}

func TestEmitReturnsTextError(t *testing.T) {
	var buf bytes.Buffer
	e := &forgeEnv{out: &buf}
	cmd := &cobra.Command{}
	boom := errors.New("boom")
	err := e.emit(cmd, false, func(io.Writer) error { return boom }, func() any { return nil })
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if err := e.emit(cmd, true, func(io.Writer) error { return boom }, func() any { return map[string]any{"a": 1} }); err != nil {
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
