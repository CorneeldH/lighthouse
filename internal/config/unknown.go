package config

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/version"
	"github.com/CorneeldH/lighthouse/internal/versionskew"
)

// BinaryVersion is the version of this binary; a variable so tests can swap it.
var BinaryVersion = version.String

// ownedTables are the top-level tables of lighthouse.toml that another reader owns. unknownKeys
// skips them. Only controller.triage, schedule, experiment and map are read strictly by their owner;
// the rest of controller, pins and vuln_scan are not checked at all yet (follow-up). They are kept
// apart from schema on purpose: schema feeds SchemaDump and the pack fixtures, and checkSchema
// cannot hold arrays of tables.
//
//	controller, experiment, map, schedule: internal/repoconfig (rawFile)
//	decisions:                             internal/decision
//	design_metrics:                        internal/designmetrics
//	pins:                                  internal/pins/config.go
//	question_rights:                       internal/questionright
//	vuln_scan:                             internal/vulnscan/config.go
var ownedTables = []string{"controller", "decisions", "design_metrics", "experiment", "map", "pins", "question_rights", "schedule", "vuln_scan"}

// knownTable reports whether table is the table part of a key IsKnownKey accepts, or a
// free-form table (components, the option tables).
func knownTable(table string) bool {
	prefix := table + "."
	if strings.HasPrefix(componentPrefix, prefix) {
		return true
	}
	for _, p := range optionPrefixes {
		if strings.HasPrefix(p, prefix) {
			return true
		}
	}
	for _, k := range baseKeys {
		if strings.HasPrefix(k, prefix) {
			return true
		}
	}
	for _, s := range schema {
		if strings.HasPrefix(s.key, prefix) {
			return true
		}
	}
	return false
}

// isFreeTable reports whether the table at path holds free-form names, which are not checked.
func isFreeTable(path string) bool {
	if path+"." == componentPrefix {
		return true
	}
	for _, p := range optionPrefixes {
		if path+"." == p {
			return true
		}
	}
	return false
}

// unknownKeys lists, sorted, the dotted keys of raw that IsKnownKey does not accept. An unknown
// top-level table counts once, by its name. Tables in ownedTables are skipped.
func unknownKeys(raw map[string]any) []string {
	var out []string
	collectUnknown(raw, "", &out)
	sort.Strings(out)
	return out
}

func collectUnknown(m map[string]any, prefix string, out *[]string) {
	for k, v := range m {
		path := prefix + k
		if prefix == "" && contains(ownedTables, k) {
			continue
		}
		if unknownEntry(path, v, prefix == "", out) {
			*out = append(*out, path)
		}
	}
}

// unknownEntry reports whether the entry at path is itself unknown; a table that is known
// enough is walked, and what it holds lands in out.
func unknownEntry(path string, v any, top bool, out *[]string) bool {
	sub, isTable := v.(map[string]any)
	if !isTable {
		// A known table holding a scalar is a type error that build reports.
		return !knownTable(path) && !isKnownLeaf(path)
	}
	if isFreeTable(path) {
		return false
	}
	if top && !knownTable(path) {
		return true
	}
	if len(sub) == 0 && !top && !knownTable(path) {
		return true
	}
	collectUnknown(sub, path+".", out)
	return false
}

// isKnownLeaf is IsKnownKey without the host keys and the derived keys, which lighthouse.toml
// does not carry.
func isKnownLeaf(path string) bool {
	return IsKnownKey(path) && !contains(hostKeys, path) && !contains(derivedKeys, path)
}

// UnknownKeyError is the error for a key lighthouse.toml at path has and this binary does not
// know: a repo that is newer than the binary gets the version message, otherwise it is a typo.
func UnknownKeyError(path, key string) error {
	repo := versionskew.RepoVersion(filepath.Dir(path))
	binary := BinaryVersion()
	if versionskew.Compare(repo, binary) == versionskew.RepoNewer {
		return errors.New(versionskew.Message(repo, binary))
	}
	return fmt.Errorf("%s: unknown key %s", path, key)
}

// checkUnknown returns the error for the first unknown key of raw, nil when there is none.
func checkUnknown(raw map[string]any, path string) error {
	keys := unknownKeys(raw)
	if len(keys) == 0 {
		return nil
	}
	return UnknownKeyError(pyPath(path), keys[0])
}

// LoadTolerant is Load without the removed-key and unknown-key checks, for init and the parity
// harness.
func LoadTolerant(path string) (*Config, error) {
	data, md, err := readTOML(path, pyPath(path)+": file is missing")
	if err != nil {
		return nil, err
	}
	return build(data, md, path)
}

// ParseTolerant is Parse without the removed-key and unknown-key checks.
func ParseTolerant(data []byte, path string) (*Config, error) {
	raw, md, err := decode(data, path)
	if err != nil {
		return nil, err
	}
	return build(raw, md, path)
}
