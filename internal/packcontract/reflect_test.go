package packcontract

import (
	"strings"
	"testing"
)

// reflect: the skill the scheduled job reflect starts. Headless it reads the corpus JSON and
// writes reflect-result.md in the format internal/scheduled/reflect parses. gsd-map-codebase and
// its mapper agent: the skill the scheduled job map-refresh starts, renamed for the pack.

const (
	reflectSkill  = "core/skills/reflect"
	gsdMapSkill   = "core/skills/gsd-map-codebase"
	gsdMapperFile = "core/agents/gsd-codebase-mapper.md"
)

// Classification: fails when the reflect skill stops naming the two arguments, the window mark a
// new lesson must not cite, one of the heading keys the parser reads, a destination or audience
// value the parser accepts, the checkbox, the issue line or the again phrase, the destination
// ladder, or the place rules for an area doc and an installed pack file.
func TestReflectSkillContract(t *testing.T) {
	for variant, body := range variants(t, reflectSkill) {
		t.Run(variant, func(t *testing.T) {
			wantAll(t, frontmatter(t, body), "name: lighthouse-reflect", "origin: extended",
				"upstream: https://github.com/BayramAnnakov/claude-reflect (MIT, © Bayram Annakov)",
				`upstream-commit: "69056446e7d4fc877078cb2eb2dbac2d5e1c8845"`, "upstream-path: commands/reflect-skills.md")
			f := flat(body)
			wantAll(t, f, "`--corpus", "`--out", "reflect-result.md", "min_trajectories", "`new: true`", "`outside_window: true`",
				"`heading:reflect_candidates`", "`heading:reflect_lessons`", "`heading:reflect_destination`",
				"`heading:reflect_for`", "`heading:reflect_place`", "`heading:reflect_findings`",
				"`heading:reflect_proposal`", "`heading:reflect_again_because`",
				"`test/lint`", "`hook`", "`instructie`", "`area-doc`", "`bouwer`", "`reviewer`", // lighthouse: allow-language
				"Bestemming:", "Voor:", "Plek:", "Bevindingen:", "Voorstel:", // lighthouse: allow-language
				"- [ ] Afgewezen", "- [x] Afgewezen", "→ #<nr>", "eerder afgewezen, opnieuw omdat", // lighthouse: allow-language
				"cheapest first", "Choose too few lessons rather than too many", "the same cause",
				"lighthouse config paths.architecture", "pack of lighthouse", "/lighthouse-place-instruction")
		})
	}
}

// Classification: fails when the ladder loses its order: cheapest first, test/lint before hook
// before instructie before area-doc.
func TestReflectSkillLadderOrder(t *testing.T) {
	body := readPack(t, reflectSkill+"/SKILL.md")
	_, ladder, ok := strings.Cut(body, "## 3. Pick one destination per lesson")
	if !ok {
		t.Fatal("no destination section")
	}
	last := -1
	for _, d := range []string{"1. `test/lint`", "2. `hook`", "3. `instructie`", "4. `area-doc`"} { // lighthouse: allow-language
		i := strings.Index(ladder, d)
		if i <= last {
			t.Errorf("%q is missing or out of order", d)
		}
		last = i
	}
}

// Classification: fails when the map skill or its agent loses the pack name, the pin, or the
// redirect of the workflow's agent name, so the workflow would spawn an agent that lighthouse
// does not install.
func TestGsdMapCodebaseContract(t *testing.T) {
	for variant, body := range variants(t, gsdMapSkill) {
		t.Run(variant, func(t *testing.T) {
			wantAll(t, frontmatter(t, body), "name: lighthouse-gsd-map-codebase", "origin: extended",
				"upstream: https://github.com/gsd-build/get-shit-done", "upstream-path: commands/gsd/map-codebase.md",
				`upstream-commit: "d0f916728beaeee680cbd5f594e5c7d71a74baaf"`)
			wantAll(t, flat(body), "spawn `lighthouse-gsd-codebase-mapper` instead", "parallel lighthouse-gsd-codebase-mapper agents")
		})
	}
	agent := readPack(t, gsdMapperFile)
	wantAll(t, frontmatter(t, agent), "name: lighthouse-gsd-codebase-mapper", "origin: extended",
		"upstream: https://github.com/gsd-build/get-shit-done", "upstream-path: agents/gsd-codebase-mapper.md",
		`upstream-commit: "d0f916728beaeee680cbd5f594e5c7d71a74baaf"`)
}
