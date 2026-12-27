package transcript

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/telemetry/reading"
)

const skillMarker = "Base directory for this skill:"

var (
	commandName = regexp.MustCompile(`<command-name>\s*/?([^<\s]+)\s*</command-name>`)
	spVersion   = regexp.MustCompile(`/superpowers/([^/]+)/skills/`)
)

type blockJSON struct {
	Type string `json:"type"`
	Text string `json:"text"`
	Name string `json:"name"`
	ID   string `json:"id"`
	// ToolUseID is set on a tool_result block.
	ToolUseID string `json:"tool_use_id"`
	Input     struct {
		Skill    string `json:"skill"`
		FilePath string `json:"file_path"`
		Command  string `json:"command"`
	} `json:"input"`
}

// contentBlocks returns the blocks of a message; a plain string is one text block.
func contentBlocks(raw json.RawMessage) []blockJSON {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return []blockJSON{{Type: "text", Text: s}}
	}
	var bs []blockJSON
	if json.Unmarshal(raw, &bs) != nil {
		return nil
	}
	return bs
}

// skillOf records skill names announced by a command tag or a Skill tool use,
// and returns the load when the line carries skill text.
func (r *builder) skillOf(typ string, content json.RawMessage) *reading.SkillLoad {
	var load *reading.SkillLoad
	for _, b := range contentBlocks(content) {
		switch {
		case typ == "assistant" && b.Type == "tool_use" && b.Name == "Skill" && b.Input.Skill != "":
			r.announce(strings.TrimPrefix(b.Input.Skill, "/"))
		case typ == "user" && b.Type == "text" && strings.Contains(b.Text, skillMarker):
			load = r.loadOf(b.Text)
		case typ == "user" && b.Type == "text":
			if m := commandName.FindStringSubmatch(b.Text); m != nil {
				r.announce(m[1])
			}
		}
	}
	return load
}

// announce queues a skill name once; the queue is per file.
func (r *builder) announce(name string) {
	for _, p := range r.pending {
		if p == name {
			return
		}
	}
	r.pending = append(r.pending, name)
}

func (r *builder) loadOf(text string) *reading.SkillLoad {
	i := strings.Index(text, skillMarker)
	lineEnd := strings.IndexByte(text[i:], '\n')
	base := text[i+len(skillMarker):]
	if lineEnd >= 0 {
		base = text[i+len(skillMarker) : i+lineEnd]
	}
	base = strings.TrimSpace(base)
	name := ""
	slash := strings.LastIndexByte(base, '/')
	if slash >= 0 {
		name = base[slash+1:]
	}
	m := spVersion.FindStringSubmatch(base)
	// Pair strictly: an announced name counts only when its part after ':' is the
	// skill directory. Stale announcements (/clear, /model) before it are dropped.
	for i, p := range r.pending {
		if p[strings.LastIndexByte(p, ':')+1:] == name {
			name, r.pending = p, r.pending[i+1:]
			break
		}
	}
	if m != nil && !strings.Contains(name, ":") {
		name = "superpowers:" + name
	}
	l := &reading.SkillLoad{Name: name, Hash: normalisedHash(text)}
	if m != nil {
		l.SuperpowersVersion = m[1]
	}
	return l
}

// normalisedHash hashes the skill text without the base directory line and
// without everything from a line that starts with ARGUMENTS:.
func normalisedHash(text string) string {
	var keep []string
	for _, ln := range strings.Split(text, "\n") {
		if strings.HasPrefix(ln, "ARGUMENTS:") {
			break
		}
		if strings.HasPrefix(ln, skillMarker) {
			continue
		}
		keep = append(keep, ln)
	}
	sum := sha256.Sum256([]byte(strings.Join(keep, "\n")))
	return hex.EncodeToString(sum[:])
}
