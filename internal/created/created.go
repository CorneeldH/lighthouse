// Package created records what `lighthouse init` created outside the manifest
// units, in .lighthouse/created.toml, so `lighthouse uninstall` can undo exactly that.
package created

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

// Path is the repo-relative location of the file.
const Path = ".lighthouse/created.toml"

const header = "# Managed by lighthouse init. Do not edit by hand.\n"

// Created is what init created outside the units.
type Created struct {
	Files            []string `toml:"files"`
	Gitattributes    []string `toml:"gitattributes"`
	Gitignore        []string `toml:"gitignore"`
	SettingsKeys     []string `toml:"settings_keys"`
	SettingsLanguage string   `toml:"settings_language"`
	// Seeds maps a seeded file (written once, the project's afterwards) to the sha256 of what init wrote.
	Seeds map[string]string `toml:"seeds"`
	// ExcludeLines are the lines of the lighthouse block in info/exclude of a local install (#1065).
	ExcludeLines []string `toml:"exclude_lines"`
	// LocalFiles are the files a local install wrote that are not in the manifest.
	LocalFiles []string `toml:"local_files"`
	// OtelBlocks maps "<repo-relative path>#<NAME>" (or "user:settings.json#<NAME>" for the user
	// settings) to otelenv.Fingerprint of the value init wrote there. Read decodes the [otel_blocks] table
	// like any other field, so md.Undecoded() stays empty for it.
	OtelBlocks map[string]string `toml:"otel_blocks"`
}

// Read loads the file under root. A missing file is found=false with a nil error;
// invalid TOML or an unknown key is an error naming Path.
func Read(root string) (c Created, found bool, err error) {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(Path)))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Created{}, false, nil
		}
		return Created{}, false, fmt.Errorf("%s: %w", Path, err)
	}
	md, err := toml.Decode(string(data), &c)
	if err != nil {
		return Created{}, false, fmt.Errorf("%s: not valid TOML: %w", Path, err)
	}
	if extra := md.Undecoded(); len(extra) > 0 {
		return Created{}, false, fmt.Errorf("%s: unknown key %s", Path, extra[0])
	}
	return c, true, nil
}

// Encode renders c: the header, then only the non-empty keys, lists in insertion order.
func Encode(c Created) []byte {
	var b strings.Builder
	b.WriteString(header)
	b.WriteString("\n")
	list := func(key string, items []string) {
		if len(items) == 0 {
			return
		}
		quoted := make([]string, len(items))
		for i, it := range items {
			quoted[i] = quote(it)
		}
		fmt.Fprintf(&b, "%s = [%s]\n", key, strings.Join(quoted, ", "))
	}
	list("files", c.Files)
	list("gitattributes", c.Gitattributes)
	list("gitignore", c.Gitignore)
	list("settings_keys", c.SettingsKeys)
	list("exclude_lines", c.ExcludeLines)
	list("local_files", c.LocalFiles)
	if c.SettingsLanguage != "" {
		fmt.Fprintf(&b, "settings_language = %s\n", quote(c.SettingsLanguage))
	}
	b.WriteString(encodeSeeds(c.Seeds))
	b.WriteString(encodeTable("otel_blocks", c.OtelBlocks))
	return []byte(b.String())
}

// encodeSeeds renders the [seeds] table, paths in sorted order; "" without seeds.
func encodeSeeds(seeds map[string]string) string { return encodeTable("seeds", seeds) }

// encodeTable renders a string table with sorted keys; "" when it is empty.
func encodeTable(name string, m map[string]string) string {
	if len(m) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\n[%s]\n", name)
	for _, k := range slices.Sorted(maps.Keys(m)) {
		fmt.Fprintf(&b, "%s = %s\n", quote(k), quote(m[k]))
	}
	return b.String()
}

// quote renders s as a TOML basic string.
func quote(s string) string {
	var b strings.Builder
	if err := toml.NewEncoder(&b).Encode(map[string]string{"v": s}); err != nil {
		return fmt.Sprintf("%q", s)
	}
	return strings.TrimSuffix(strings.TrimPrefix(b.String(), "v = "), "\n")
}

// Merge returns c grown with add: no duplicates, nothing removed. A non-empty
// SettingsLanguage in add replaces c's. Seeds is the exception to "nothing removed": a path in
// add.Seeds replaces c's hash (init seeded it again); a path only in c stays.
func (c Created) Merge(add Created) Created {
	out := Created{
		Files:            union(c.Files, add.Files),
		Gitattributes:    union(c.Gitattributes, add.Gitattributes),
		Gitignore:        union(c.Gitignore, add.Gitignore),
		SettingsKeys:     union(c.SettingsKeys, add.SettingsKeys),
		SettingsLanguage: c.SettingsLanguage,
		Seeds:            mergeSeeds(c.Seeds, add.Seeds),
		ExcludeLines:     union(c.ExcludeLines, add.ExcludeLines),
		LocalFiles:       union(c.LocalFiles, add.LocalFiles),
		OtelBlocks:       mergeSeeds(c.OtelBlocks, add.OtelBlocks),
	}
	if add.SettingsLanguage != "" {
		out.SettingsLanguage = add.SettingsLanguage
	}
	return out
}

// ReplaceOtelBlocks returns c with OtelBlocks set to m as a whole. Unlike Merge, which only
// grows, it lets `init --upgrade` drop a record whose block is gone.
func (c Created) ReplaceOtelBlocks(m map[string]string) Created {
	c.OtelBlocks = maps.Clone(m)
	return c
}

// Empty reports whether no field is filled.
func (c Created) Empty() bool {
	return len(c.Files) == 0 && len(c.Gitattributes) == 0 && len(c.Gitignore) == 0 &&
		len(c.SettingsKeys) == 0 && c.SettingsLanguage == "" && len(c.Seeds) == 0 &&
		len(c.ExcludeLines) == 0 && len(c.LocalFiles) == 0 && len(c.OtelBlocks) == 0
}

func union(a, b []string) []string {
	if len(a) == 0 && len(b) == 0 {
		return nil
	}
	out := slices.Clone(a)
	for _, s := range b {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

func mergeSeeds(a, b map[string]string) map[string]string {
	if len(a) == 0 && len(b) == 0 {
		return nil
	}
	out := maps.Clone(a)
	if out == nil {
		out = map[string]string{}
	}
	maps.Copy(out, b)
	return out
}
