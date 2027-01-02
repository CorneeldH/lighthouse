package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
)

func writeOtelHostToml(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "host.toml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRunOtelEndpoint(t *testing.T) {
	enabled := "[otel_collector]\n"
	cases := []struct {
		name      string
		workplace string
		hostToml  string
		want      string
	}{
		{"local and enabled", hostconfig.WorkplaceLocal, enabled, "http://127.0.0.1:4318"},
		{"kenn-forge stays off", hostconfig.WorkplaceKennForge, enabled, ""},
		{"local, collector off", hostconfig.WorkplaceLocal, "[otel_collector]\nenabled = false\n", ""},
		{"local, no table", hostconfig.WorkplaceLocal, "", ""},
		{"local, malformed table", hostconfig.WorkplaceLocal, "[otel_collector]\nbogus = 1\n", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cfg := hostconfig.Dispatch{Workplace: c.workplace}
			if got := runOtelEndpoint(cfg, writeOtelHostToml(t, c.hostToml)); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}
