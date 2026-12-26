package secretscan

import (
	"strings"
	"testing"
)

const testBlock = BlockBegin + "\necho scan\n" + BlockEnd + "\n"

const legacyBlock = "# >>> lighthouse secret scan (tools/hooks/install.sh) >>>\n" +
	"bash tools/hooks/pre-push-secret-scan.sh \"$@\"\n" +
	"# <<< lighthouse secret scan <<<\n"

const entireHook = "#!/bin/sh\n" +
	"# Entire CLI hooks\n" +
	"entire hooks git pre-push \"$1\" || true\n"

// Red when a second Upsert with the same block changes the hook.
func TestUpsertIsIdempotent(t *testing.T) {
	for name, current := range map[string]string{
		"empty":  "",
		"entire": entireHook,
		"legacy": "#!/bin/sh\n" + legacyBlock + "echo rest\n",
	} {
		once := Upsert(current, testBlock)
		if twice := Upsert(once, testBlock); twice != once {
			t.Errorf("%s: second Upsert changed the hook:\n%q\nthen\n%q", name, once, twice)
		}
	}
}

// Red when the block lands below the entire line, or the entire lines change.
func TestUpsertPutsBlockAboveEntireLine(t *testing.T) {
	got := Upsert(entireHook, testBlock)
	want := "#!/bin/sh\n" + testBlock +
		"# Entire CLI hooks\n" +
		"entire hooks git pre-push \"$1\" || true\n"
	if got != want {
		t.Fatalf("Upsert =\n%q\nwant\n%q", got, want)
	}
}

// Red when the block of tools/hooks/install.sh stays next to the new one.
func TestUpsertReplacesLegacyInstallShBlock(t *testing.T) {
	got := Upsert("#!/bin/sh\n"+legacyBlock+entireHook[len("#!/bin/sh\n"):], testBlock)
	want := "#!/bin/sh\n" + testBlock + entireHook[len("#!/bin/sh\n"):]
	if got != want {
		t.Fatalf("Upsert =\n%q\nwant\n%q", got, want)
	}
	if HasLegacy(got) {
		t.Fatal("legacy block still present")
	}
}

// Red when a hook without a shebang, or a new hook, gets none, or the old first line is lost.
func TestUpsertWithoutShebangAddsOne(t *testing.T) {
	if got, want := Upsert("", testBlock), "#!/bin/sh\n"+testBlock; got != want {
		t.Errorf("empty: Upsert = %q, want %q", got, want)
	}
	if got, want := Upsert("echo hi\n", testBlock), "#!/bin/sh\n"+testBlock+"echo hi\n"; got != want {
		t.Errorf("no shebang: Upsert = %q, want %q", got, want)
	}
}

// Red when the CRLF lines below the block are rewritten, or a second run differs.
func TestUpsertKeepsCRLFRestUntouched(t *testing.T) {
	current := "#!/bin/sh\r\n# Entire CLI hooks\r\nentire hooks git pre-push \"$1\"\r\n"
	got := Upsert(current, testBlock)
	want := "#!/bin/sh\r\n" + testBlock + "# Entire CLI hooks\r\nentire hooks git pre-push \"$1\"\r\n"
	if got != want {
		t.Fatalf("Upsert =\n%q\nwant\n%q", got, want)
	}
	if again := Upsert(got, testBlock); again != got {
		t.Fatalf("second Upsert =\n%q\nwant\n%q", again, got)
	}
}

// Red when Remove drops the shebang or a line outside the block.
func TestRemoveKeepsRestAndShebang(t *testing.T) {
	if got := Remove(Upsert(entireHook, testBlock)); got != entireHook {
		t.Fatalf("Remove =\n%q\nwant\n%q", got, entireHook)
	}
	if got := Remove(entireHook); got != entireHook {
		t.Fatalf("Remove without block changed the hook: %q", got)
	}
}

// Red when Has counts the block of install.sh as installed, or misses the new one.
func TestHasIgnoresLegacyBlock(t *testing.T) {
	legacy := "#!/bin/sh\n" + legacyBlock
	if Has(legacy) {
		t.Error("Has(legacy) = true")
	}
	if !HasLegacy(legacy) {
		t.Error("HasLegacy(legacy) = false")
	}
	installed := Upsert("", testBlock)
	if !Has(installed) || HasLegacy(installed) {
		t.Errorf("Has/HasLegacy(new) = %v/%v", Has(installed), HasLegacy(installed))
	}
}

// Red when Remove leaves the block of install.sh in place.
func TestRemoveStripsLegacyBlock(t *testing.T) {
	got := Remove("#!/bin/sh\n" + legacyBlock + "echo rest\n")
	if got != "#!/bin/sh\necho rest\n" {
		t.Fatalf("Remove = %q", got)
	}
}

// Red when the template in pack/core is not read, or loses its markers.
func TestTemplateCarriesMarkers(t *testing.T) {
	b, err := Template()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(b, BlockBegin+"\n") || !strings.HasSuffix(b, BlockEnd+"\n") {
		t.Fatalf("template does not start and end with the markers:\n%s", b)
	}
	if !Has(Upsert("", b)) {
		t.Fatal("Has(Upsert(template)) = false")
	}
}

// Red when a begin marker without its end marker makes Remove or Upsert drop the rest of the hook.
func TestUnterminatedBlockKeepsRest(t *testing.T) {
	for name, begin := range map[string]string{"new": BlockBegin, "legacy": "# >>> lighthouse secret scan (tools/hooks/install.sh) >>>"} {
		current := "#!/bin/sh\n" + begin + "\necho half\n# Entire CLI hooks\nentire hooks git pre-push \"$1\"\n"
		if got := Remove(current); got != current {
			t.Errorf("%s: Remove =\n%q\nwant it unchanged", name, got)
		}
		got := Upsert(current, testBlock)
		if want := "#!/bin/sh\n" + testBlock + current[len("#!/bin/sh\n"):]; got != want {
			t.Errorf("%s: Upsert =\n%q\nwant\n%q", name, got, want)
		}
		if again := Upsert(got, testBlock); again != got {
			t.Errorf("%s: second Upsert =\n%q\nwant\n%q", name, again, got)
		}
		if Has(current) {
			t.Errorf("%s: Has(unterminated) = true", name)
		}
	}
}

// Red when Render keeps the sensitive-refs lines with the component off, drops a line outside them, or changes the
// block with the component on.
func TestRenderDropsSensitiveRefsSectionOnlyWhenOff(t *testing.T) {
	block := BlockBegin + "\necho a\n" + SensitiveRefsBegin + "\necho sr\n" + SensitiveRefsEnd + "\necho b\n" + BlockEnd + "\n"
	if got, ok := Render(block, false); !ok || got != BlockBegin+"\necho a\necho b\n"+BlockEnd+"\n" {
		t.Errorf("off: Render = %q, %v", got, ok)
	}
	if got, ok := Render(block, true); !ok || got != block {
		t.Errorf("on: Render = %q, %v; want the block unchanged", got, ok)
	}
	if got, ok := Render(testBlock, true); ok || got != testBlock {
		t.Errorf("no section: Render = %q, %v; want the block unchanged and false", got, ok)
	}
	half := BlockBegin + "\n" + SensitiveRefsBegin + "\necho sr\n" + BlockEnd + "\n"
	if got, ok := Render(half, false); ok || got != half {
		t.Errorf("no end marker: Render = %q, %v; want the block unchanged and false", got, ok)
	}
}

// Red when the template of pack/core has no sensitive-refs section, or the block without it still names
// sensitive-refs: with the component off the hook must not call it.
func TestTemplateSensitiveRefsSectionIsTheOnlyCall(t *testing.T) {
	tpl, err := Template()
	if err != nil {
		t.Fatal(err)
	}
	off, ok := Render(tpl, false)
	if !ok {
		t.Fatal("template has no sensitive-refs section")
	}
	if strings.Contains(off, "sensitive-refs") {
		t.Errorf("block without the section still names sensitive-refs:\n%s", off)
	}
	if !strings.Contains(tpl, `"$_lh_bin" sensitive-refs check --pre-push`) {
		t.Error("template does not call sensitive-refs check --pre-push")
	}
	if !Has(Upsert("", off)) {
		t.Error("block without the section lost its markers")
	}
}
