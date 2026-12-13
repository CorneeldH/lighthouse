package redcause

import "testing"

func TestPatternsTable(t *testing.T) {
	if len(Patterns) == 0 {
		t.Fatal("Patterns is empty")
	}
	seen := map[string]bool{}
	for _, p := range Patterns {
		if p.Example == "" {
			t.Errorf("pattern %q has no example", p.Name)
		}
		if seen[p.Name] {
			t.Errorf("pattern name %q is not unique", p.Name)
		}
		seen[p.Name] = true
		if got := MatchPattern(p.Example); got != p.Name {
			t.Errorf("MatchPattern(example of %q) = %q", p.Name, got)
		}
	}
}

func TestMatchPattern(t *testing.T) {
	tests := []struct {
		name, log, want string
	}{
		{"deadline", "Post \"https://x\": context deadline exceeded", "timeout"},
		{"timed out", "panic: test timed out after 10m0s", "timeout"},
		{"dns", "dial tcp: lookup proxy.golang.org on 127.0.0.53:53: no such host", "network"},
		{"reset", "read tcp 10.0.0.1:443: connection reset by peer", "network"},
		{"tmp path", "want /private/var/folders/ab/T/x vs got /var/folders/ab/T/x", "tmp-path"},
		{"runner", "No runner matching the specified labels was found: ubuntu-x", "missing-runner"},
		{"code failure", "--- FAIL: TestX (0.00s)\n    x_test.go:10: got 1, want 2", ""},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := MatchPattern(tt.log); got != tt.want {
				t.Errorf("MatchPattern() = %q, want %q", got, tt.want)
			}
		})
	}
}
