package dispatch

import (
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/protocol"
)

func TestInvestigatePromptSkipsTranscriptNone(t *testing.T) {
	t.Parallel()
	for _, code := range []string{"nl", "en"} {
		r := &parsed{Header: protocol.Header{Fields: map[string]string{"reason": "x", "transcript": protocol.Heading("transcript_none", code)}}}
		if got := investigatePrompt(7, r); strings.Contains(got, "transcript:") {
			t.Errorf("%s: prompt carries the no-link text:\n%s", code, got)
		}
	}
	r := &parsed{Header: protocol.Header{Fields: map[string]string{"transcript": "http://h/sessions/s"}}}
	if got := investigatePrompt(7, r); !strings.Contains(got, "transcript: http://h/sessions/s") {
		t.Errorf("prompt lost a real link:\n%s", got)
	}
}
