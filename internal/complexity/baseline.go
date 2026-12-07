package complexity

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
)

// BaselineFile is the name of the baseline in the repo root.
const BaselineFile = "complexity-baseline.toml"

const (
	keyCyclomatic = "cyclomatic_over_10"
	keyCognitive  = "cognitive_over_15"
)

// baselineLangs is the fixed order of the sections.
var baselineLangs = []Lang{LangGo, LangNode} // lighthouse: allow-language

// Counts is the number of functions above the counter threshold of each axis.
type Counts struct {
	CyclomaticOver10 int
	CognitiveOver15  int
}

// Baseline is the content of complexity-baseline.toml. Lines maps "<lang>.<key>" to the
// 1-based line of that key in the file.
type Baseline struct {
	Sections map[Lang]Counts // lighthouse: allow-language
	Lines    map[string]int
}

func baselineError(format string, args ...any) error {
	return fmt.Errorf(BaselineFile+": "+format, args...)
}

// LoadBaseline reads and strictly validates the baseline in root. The bool is false when the
// file does not exist, which is not an error.
func LoadBaseline(root string) (Baseline, bool, error) {
	data, err := os.ReadFile(filepath.Join(root, BaselineFile))
	if errors.Is(err, fs.ErrNotExist) {
		return Baseline{}, false, nil
	}
	if err != nil {
		return Baseline{}, false, baselineError("%v", err)
	}
	var raw map[string]any
	if _, err := toml.Decode(string(data), &raw); err != nil {
		return Baseline{}, false, baselineError("%v", err)
	}
	b := Baseline{Sections: map[Lang]Counts{}, Lines: baselineLines(string(data))}
	for name := range raw {
		if name != string(LangGo) && name != string(LangNode) {
			return Baseline{}, false, baselineError("unknown section [%s]", name)
		}
	}
	for _, lang := range baselineLangs { // lighthouse: allow-language
		table, present := raw[string(lang)]
		if !present {
			continue
		}
		counts, err := parseSection(lang, table)
		if err != nil {
			return Baseline{}, false, err
		}
		b.Sections[lang] = counts
	}
	return b, true, nil
}

func parseSection(lang Lang, table any) (Counts, error) { // lighthouse: allow-language
	keys, ok := table.(map[string]any)
	if !ok {
		return Counts{}, baselineError("%s is not a section", lang)
	}
	for k := range keys {
		if k != keyCyclomatic && k != keyCognitive {
			return Counts{}, baselineError("unknown key %s.%s", lang, k)
		}
	}
	cyclo, err := intKey(lang, keys, keyCyclomatic)
	if err != nil {
		return Counts{}, err
	}
	cogn, err := intKey(lang, keys, keyCognitive)
	if err != nil {
		return Counts{}, err
	}
	return Counts{CyclomaticOver10: cyclo, CognitiveOver15: cogn}, nil
}

func intKey(lang Lang, keys map[string]any, key string) (int, error) { // lighthouse: allow-language
	v, present := keys[key]
	if !present {
		return 0, baselineError("missing key %s.%s", lang, key)
	}
	n, ok := v.(int64)
	if !ok {
		return 0, baselineError("%s.%s is not an integer", lang, key)
	}
	if n < 0 {
		return 0, baselineError("%s.%s is negative", lang, key)
	}
	return int(n), nil
}

var (
	sectionLine = regexp.MustCompile(`^\s*\[\s*([A-Za-z0-9_-]+)\s*\]`)
	keyLine     = regexp.MustCompile(`^\s*([A-Za-z0-9_-]+)\s*=`)
)

// baselineLines finds the line of each key by a scan; the content already decoded, so the
// scan only has to locate what the decoder accepted.
func baselineLines(content string) map[string]int {
	lines := map[string]int{}
	section := ""
	scanner := bufio.NewScanner(strings.NewReader(content))
	for n := 1; scanner.Scan(); n++ {
		text := scanner.Text()
		if m := sectionLine.FindStringSubmatch(text); m != nil {
			section = m[1]
			continue
		}
		if m := keyLine.FindStringSubmatch(text); m != nil && section != "" {
			lines[section+"."+m[1]] = n
		}
	}
	return lines
}

const baselineHeader = `# Maintained by "lighthouse complexity tighten": values may only go down.
# Per language: the number of functions above the counter threshold.
`

// WriteBaseline writes the sections of b in a fixed order, one key per line, so the output is
// byte-stable. Lines is ignored.
func WriteBaseline(root string, b Baseline) error {
	var sb strings.Builder
	sb.WriteString(baselineHeader)
	for _, lang := range baselineLangs { // lighthouse: allow-language
		c, present := b.Sections[lang]
		if !present {
			continue
		}
		fmt.Fprintf(&sb, "\n[%s]\n%s = %d\n%s = %d\n", lang, keyCyclomatic, c.CyclomaticOver10, keyCognitive, c.CognitiveOver15)
	}
	return os.WriteFile(filepath.Join(root, BaselineFile), []byte(sb.String()), 0o644)
}

// CountOver counts the scores of lang strictly above the counter threshold of their axis.
func CountOver(scores []Score, lang Lang) Counts { // lighthouse: allow-language
	var c Counts
	for _, s := range scores {
		if s.Lang != lang {
			continue
		}
		switch {
		case s.Axis == Cyclomatic && s.Score > CounterCyclomatic:
			c.CyclomaticOver10++
		case s.Axis == Cognitive && s.Score > CounterCognitive:
			c.CognitiveOver15++
		}
	}
	return c
}
