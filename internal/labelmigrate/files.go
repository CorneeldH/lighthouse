// Package labelmigrate migrates a repository from the labels needs_mind and needs_hands to
// needs_session and needs_action, by renaming them in place on the forge. This file rewrites the
// taxonomy file and the [labels] table of lighthouse.toml; the old names appear here on purpose.
package labelmigrate

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/CorneeldH/lighthouse/internal/labels"
)

// OldNames are the forge names of the two retired labels.
type OldNames struct{ Mind, Hands string }

// OldDefaults are the built-in names the retired labels had without a [labels] table.
var OldDefaults = OldNames{"needs-mind", "needs-hands"}

const (
	oldMindSuffix, newMindSuffix   = "needs-mind", "needs-session"
	oldHandsSuffix, newHandsSuffix = "needs-hands", "needs-action"
)

// NewName is the new name of the label called old: a name ending in needs-mind or needs-hands
// keeps its prefix (3-needs-mind gives 3-needs-session); any other name stays as it is.
func NewName(old string) string {
	if p, ok := strings.CutSuffix(old, oldMindSuffix); ok {
		return p + newMindSuffix
	}
	if p, ok := strings.CutSuffix(old, oldHandsSuffix); ok {
		return p + newHandsSuffix
	}
	return old
}

// ReadOldNames reads the names of the old labels from [labels] raw, without the refusal
// config.Load applies. An old key (needs_mind, needs_hands) gives its value; a new key that
// still holds an old value (the keys were renamed by hand, the values not) names the old label
// too; a missing one gets its old default. named reports whether the file named any. A missing
// or unreadable file is an error.
func ReadOldNames(tomlPath string) (old OldNames, named bool, err error) {
	// Raw map, not a struct with the new keys as tags: this is a migration reader, not a reader
	// of the live keys the config map documents.
	var raw struct {
		Labels map[string]any `toml:"labels"`
	}
	if _, err := toml.DecodeFile(tomlPath, &raw); err != nil {
		return OldNames{}, false, fmt.Errorf("labelmigrate: cannot read %s: %w", tomlPath, err)
	}
	str := func(k string) string { v, _ := raw.Labels[k].(string); return v }
	old = OldDefaults
	for _, k := range []string{"needs_mind", "needs_session"} {
		if v := str(k); v != "" && (k == "needs_mind" || NewName(v) != v) {
			old.Mind, named = v, true
			break
		}
	}
	for _, k := range []string{"needs_hands", "needs_action"} {
		if v := str(k); v != "" && (k == "needs_hands" || NewName(v) != v) {
			old.Hands, named = v, true
			break
		}
	}
	return old, named, nil
}

// replaceCell replaces the first occurrence of from in cell, leaving the padding around it.
func replaceCell(cell, from, to string) string {
	return strings.Replace(cell, from, to, 1)
}

// RewriteTaxonomy renames, in every table with a label column, the row of old.Mind to newMind and
// the row of old.Hands to newHands; a table that already has the new row loses the old one.
// Everything else stays byte for byte; without an old row the input comes back unchanged.
func RewriteTaxonomy(src []byte, old OldNames, newMind, newHands string) ([]byte, error) {
	lines := strings.Split(string(src), "\n")
	rows := labels.ParseRows(string(src))

	hasName := map[int]map[string]bool{} // table -> lower-cased names
	for _, r := range rows {
		if hasName[r.Table] == nil {
			hasName[r.Table] = map[string]bool{}
		}
		hasName[r.Table][strings.ToLower(r.Name)] = true
	}
	drop := map[int]bool{}
	for _, r := range rows {
		var to string
		switch {
		case strings.EqualFold(r.Name, old.Mind):
			to = newMind
		case strings.EqualFold(r.Name, old.Hands):
			to = newHands
		default:
			continue
		}
		if strings.EqualFold(r.Name, to) {
			continue
		}
		if hasName[r.Table][strings.ToLower(to)] {
			drop[r.Line] = true
			continue
		}
		parts := strings.Split(lines[r.Line], "|")
		parts[r.NameCol+1] = replaceCell(parts[r.NameCol+1], "`"+r.Name+"`", "`"+to+"`")
		lines[r.Line] = strings.Join(parts, "|")
	}
	out := make([]string, 0, len(lines))
	for i, l := range lines {
		if !drop[i] {
			out = append(out, l)
		}
	}
	return []byte(strings.Join(out, "\n")), nil
}

// labelKeyRE matches a needs_* line of [labels]: indent, key, and the rest after the equals sign.
var labelKeyRE = regexp.MustCompile(`^(\s*)(needs_mind|needs_hands|needs_session|needs_action)\s*=\s*(.*)$`)

// newKey is the key that replaces an old one.
var newKey = map[string]string{"needs_mind": "needs_session", "needs_hands": "needs_action"}

// splitValue splits the rest of a key line into its string value and what follows it (a trailing
// comment). A value that is not a TOML string is an error.
func splitValue(rest string) (value, tail string, err error) {
	if rest == "" || (rest[0] != '"' && rest[0] != '\'') {
		return "", "", fmt.Errorf("value %q is not a string", rest)
	}
	q := rest[0]
	end := -1
	for i := 1; i < len(rest); i++ {
		if q == '"' && rest[i] == '\\' {
			i++
			continue
		}
		if rest[i] == q {
			end = i
			break
		}
	}
	if end < 0 {
		return "", "", fmt.Errorf("value %q is not closed", rest)
	}
	var m map[string]string
	if _, err := toml.Decode("v = "+rest[:end+1], &m); err != nil {
		return "", "", err
	}
	return m["v"], rest[end+1:], nil
}

// tableHeader reports whether the trimmed line t is a table header ([x] or [[x]], with an
// optional trailing comment) and whether that header is [labels].
func tableHeader(t string) (isLabels, ok bool) {
	if !strings.HasPrefix(t, "[") {
		return false, false
	}
	if i := strings.Index(t, "]"); i > 0 {
		inner := strings.TrimSpace(t[1:i])
		return !strings.HasPrefix(t, "[[") && inner == "labels", true
	}
	return false, true
}

// RewriteLabelsTable renames, in [labels], the keys needs_mind and needs_hands to needs_session and
// needs_action and moves the values through NewName (3-needs-mind gives 3-needs-session; another
// value keeps its name). A new key that still holds an old value gets the new value. An old key
// next to its new key is dropped. Comments, other lines and other tables are not touched.
func RewriteLabelsTable(src []byte) ([]byte, error) {
	lines := strings.Split(string(src), "\n")
	has := map[string]bool{}
	inLabels := false
	for _, l := range lines {
		if isLabelsHeader, ok := tableHeader(strings.TrimSpace(l)); ok {
			inLabels = isLabelsHeader
		} else if m := labelKeyRE.FindStringSubmatch(l); inLabels && m != nil {
			has[m[2]] = true
		}
	}
	out := make([]string, 0, len(lines))
	inLabels = false
	for _, l := range lines {
		if isLabelsHeader, ok := tableHeader(strings.TrimSpace(l)); ok {
			inLabels = isLabelsHeader
			out = append(out, l)
			continue
		}
		m := labelKeyRE.FindStringSubmatch(l)
		if !inLabels || m == nil {
			out = append(out, l)
			continue
		}
		indent, key, rest := m[1], m[2], m[3]
		nk, isOld := newKey[key]
		if isOld && has[nk] {
			continue
		}
		value, tail, err := splitValue(rest)
		if err != nil {
			return nil, fmt.Errorf("labelmigrate: [labels] %s: %w", key, err)
		}
		if !isOld {
			if NewName(value) == value {
				out = append(out, l)
				continue
			}
			nk = key
		}
		out = append(out, fmt.Sprintf("%s%s = %q%s", indent, nk, NewName(value), tail))
	}
	return []byte(strings.Join(out, "\n")), nil
}
