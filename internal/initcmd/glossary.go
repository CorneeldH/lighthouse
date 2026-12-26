package initcmd

import (
	"fmt"

	"github.com/BurntSushi/toml"

	"github.com/CorneeldH/lighthouse/internal/created"
	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/manifest"
	"github.com/CorneeldH/lighthouse/internal/projectconfig"
)

// glossaryStandFor is the stand of the glossary component for this run, resolved from the
// level inputs before lighthouse.toml is planned. Without a levels.toml, or when the level
// inputs do not resolve (resolveLevels reports why later), it is on, respectively off.
func glossaryStandFor(o Options, root string, initialized bool, files map[string]levels.File) levels.Stand {
	if len(files) == 0 {
		return levels.StandOn
	}
	level, _, overrides, err := levelInputs(o, root, initialized)
	if err != nil {
		return levels.StandOff
	}
	r, err := levels.Resolve(fileList(files), level, overrides)
	if err != nil {
		return levels.StandOff
	}
	return r.Stand("glossary")
}

// glossaryPlan seeds the glossary template once: where lighthouse.toml of this run has it
// ([paths] glossary, else the default), only when the file is missing. An existing file is the
// project's and is left as it is, also with --force, with one line on stderr. A seeded file is
// not in the manifest; its hash goes to add.Seeds.
func glossaryPlan(o Options, tmpl []byte, load func(string) (*planned, error), add *created.Created) error {
	cp, err := load(configPath)
	if err != nil {
		return err
	}
	var cfg struct {
		Paths struct {
			Glossary string `toml:"glossary"`
		} `toml:"paths"`
	}
	if _, err := toml.Decode(string(cp.new), &cfg); err != nil {
		return fmt.Errorf("lighthouse.toml: %w", err)
	}
	rel := cfg.Paths.Glossary
	if rel == "" {
		rel = projectconfig.DefaultGlossaryPath
	}
	if err := safeRel("paths.glossary", rel); err != nil {
		return err
	}
	p, err := load(rel)
	if err != nil {
		return err
	}
	// A file another step of this run already plans (p.new set) is not ours to overwrite either.
	if p.existed || p.new != nil {
		_, _ = fmt.Fprintf(o.Err, "glossary: %s present\n", rel)
		return nil
	}
	p.new, p.mode = tmpl, 0o644
	if add.Seeds == nil {
		add.Seeds = map[string]string{}
	}
	add.Seeds[rel] = manifest.Sum(tmpl)
	return nil
}

// glossaryWanted is whether this run seeds the glossary: the component is on and the core
// package ships the template (a fixture package without it leaves lighthouse.toml alone). A local
// install seeds no project file.
func glossaryWanted(o Options, root string, initialized bool, files map[string]levels.File, tmpl []byte) bool {
	return !o.files.local && tmpl != nil && glossaryStandFor(o, root, initialized, files) == levels.StandOn
}

// seedGlossary runs glossaryPlan when this run seeds the glossary.
func seedGlossary(o Options, seeds seeding, load func(string) (*planned, error), add *created.Created) error {
	if !seeds.glossary {
		return nil
	}
	return glossaryPlan(o, seeds.glossaryTemplate, load, add)
}
