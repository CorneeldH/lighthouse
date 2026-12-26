package packs

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/pack"
)

// Classification: fails when the node pack loses one of its two Stop hooks (the imports gate or
// the complexity gate: the Stop event, the command or the timeout), the line in its instruction
// block that names `lighthouse imports check`, or the requirement that names npx for the two
// commands. TestLanguagePacks counts the units; this pins what they say.
func TestNodePackStopGates(t *testing.T) {
	sub, err := fs.Sub(pack.Files, "node")
	if err != nil {
		t.Fatal(err)
	}
	p, err := Load(sub, "node", "dev")
	if err != nil {
		t.Fatal(err)
	}
	var hooks []Unit
	var block string
	for _, u := range p.Units {
		switch u.Kind {
		case KindHook:
			hooks = append(hooks, u)
		case KindBlock:
			block = string(u.Content)
		}
	}
	if len(hooks) != 2 {
		t.Fatalf("%d hooks, want 2", len(hooks))
	}
	for _, script := range []string{"node-imports-gate.sh", "node-complexity-gate.sh"} {
		assertStopHook(t, hooks, script)
	}
	if !strings.Contains(block, "lighthouse imports check") {
		t.Errorf("the instruction block does not name `lighthouse imports check`:\n%s", block)
	}
	// The complexity check installs its measurement set with npm and runs nothing through npx.
	needed := map[string]string{}
	for _, r := range p.Requires {
		needed[r.Tool] = strings.Join(r.NeededBy, ",")
	}
	for tool, want := range map[string]string{
		"npx": "lighthouse imports check",
		"npm": "lighthouse gate node,lighthouse complexity check",
	} {
		if needed[tool] != want {
			t.Errorf("%s is needed by [%s], want [%s]", tool, needed[tool], want)
		}
	}
}

// assertStopHook fails unless one hook unit registers script on the Stop event with a timeout of 120.
func assertStopHook(t *testing.T, hooks []Unit, script string) {
	t.Helper()
	for _, h := range hooks {
		content := string(h.Content)
		if !strings.Contains(content, script) {
			continue
		}
		if h.Hook == nil || h.Hook.Event != "Stop" {
			t.Errorf("%s: registration %+v, want the Stop event", script, h.Hook)
		}
		if !strings.Contains(content, `"timeout":120`) {
			t.Errorf("%s: hook entry lacks a timeout of 120:\n%s", script, content)
		}
		return
	}
	t.Errorf("no hook unit registers %s", script)
}
