package cli

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/questionstat"
)

// preferencePhrases are match data, not code language: Dutch and English on purpose, because
// the transcripts hold both. They mark a chat message in which the assistant states a preference in plain text.
var preferencePhrases = []string{"mijn voorkeur", "i recommend"}

// chatShare is the count of a chat sample: no text of any message.
type chatShare struct {
	Transcripts int
	Messages    int // assistant messages with text
	Preference  int // of those, with a preference phrase and without an AskUserQuestion call
}

// Percent is the share of Preference in Messages, rounded down; 0 without messages.
func (c chatShare) Percent() int {
	if c.Messages == 0 {
		return 0
	}
	return c.Preference * 100 / c.Messages
}

// sampleFiles is n of the files chosen with the fixed sampleSeed, in file order: the same files give
// the same sample, and it is not the alphabetical prefix.
func sampleFiles(files []string, n int) []string {
	var out []string
	for _, i := range questionstat.SampleIndexes(len(files), n, sampleSeed) {
		out = append(out, files[i])
	}
	return out
}

// readChatShare counts, in n transcripts of root (root/*/*.jsonl) chosen with the fixed
// sampleSeed, the assistant messages with text and those that state a preference without asking.
func readChatShare(root string, n int) (chatShare, error) {
	files, err := filepath.Glob(filepath.Join(root, "*", "*.jsonl"))
	if err != nil {
		return chatShare{}, err
	}
	slices.Sort(files)
	files = sampleFiles(files, n)
	share := chatShare{Transcripts: len(files)}
	for _, f := range files {
		if err := countChatFile(f, &share); err != nil {
			return chatShare{}, questionstat.FileError(f, err)
		}
	}
	return share, nil
}

func countChatFile(path string, share *chatShare) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	r := bufio.NewReaderSize(f, 1<<20)
	for {
		line, err := r.ReadBytes('\n')
		countChatLine(line, share)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func countChatLine(line []byte, share *chatShare) {
	text, asked, ok := assistantText(line)
	if !ok {
		return
	}
	share.Messages++
	if !asked && containsAny(text, preferencePhrases) {
		share.Preference++
	}
}

// assistantText is the lowercased text of an assistant message, and whether it also calls
// AskUserQuestion; ok is false for any other line and for a message without text.
func assistantText(line []byte) (text string, asked, ok bool) {
	var l struct {
		Message struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(line, &l) != nil || l.Message.Role != "assistant" {
		return "", false, false
	}
	var blocks []struct {
		Type string `json:"type"`
		Name string `json:"name"`
		Text string `json:"text"`
	}
	if json.Unmarshal(l.Message.Content, &blocks) != nil {
		return "", false, false
	}
	var b strings.Builder
	for _, blk := range blocks {
		asked = asked || isAsk(blk.Type, blk.Name)
		if blk.Type == "text" {
			b.WriteString(strings.ToLower(blk.Text) + "\n")
		}
	}
	return b.String(), asked, b.Len() > 0
}

func isAsk(typ, name string) bool { return typ == "tool_use" && name == "AskUserQuestion" }

func containsAny(s string, subs []string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}
