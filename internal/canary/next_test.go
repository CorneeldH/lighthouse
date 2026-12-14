//go:build canary

package canary

import (
	"strings"
	"testing"
)

// endsInNext is whether the last paragraph of stderr starts with "Next: ": a block always says
// what to do next, and nothing follows it.
func endsInNext(stderr string) bool {
	i := strings.LastIndex(stderr, "\nNext: ")
	return i >= 0 && !strings.Contains(stderr[i+1:], "\n\n")
}

// TestEveryBlockingCanaryEndsInNext: the runtime layer of TestBlockMessagesEndInNext. Every
// blocking canary, run for real, ends its stderr in a Next paragraph.
func TestEveryBlockingCanaryEndsInNext(t *testing.T) {
	for id, c := range commandCases {
		t.Run(c.hook+"/"+id, func(t *testing.T) {
			if r := runCommandCase(t, id, c); !endsInNext(r.Stderr) {
				t.Errorf("%s/%s does not end in a Next paragraph:\n%s", c.hook, id, r.Stderr)
			}
		})
	}
	for id, c := range fileCases {
		t.Run(c.hook+"/"+id, func(t *testing.T) {
			if r := runFileCase(t, id, c); !endsInNext(r.Stderr) {
				t.Errorf("%s/%s does not end in a Next paragraph:\n%s", c.hook, id, r.Stderr)
			}
		})
	}
}
