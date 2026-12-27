package pins

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

func writeToml(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "lighthouse.toml")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadPins_defaults(t *testing.T) {
	p := writeToml(t, `
[pins.kenn-forge]
kind = "tool"
repo = "kenn-io/forge"
version = "0.5.1"
`)
	got, err := LoadPins(p)
	if err != nil {
		t.Fatal(err)
	}
	want := []Pin{{
		Name: "kenn-forge", Kind: KindTool, Repo: "kenn-io/forge", Version: "0.5.1",
		Command: "kenn-forge", VersionArgs: []string{"--version"}, TagPrefix: "v",
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestLoadPins_explicitValuesAndSortedByName(t *testing.T) {
	p := writeToml(t, `
[pins.roborev]
kind = "tool"
repo = "roborev-dev/roborev"
version = "0.69.0"
version_args = ["version"]

[pins.codex]
kind = "tool"
repo = "openai/codex"
version = "0.157.0"
tag_prefix = "rust-v"
command = "codex-cli"

[pins.superpowers]
kind = "plugin"
repo = "obra/superpowers"
version = "7.0.2"
`)
	got, err := LoadPins(p)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, pin := range got {
		names = append(names, pin.Name)
	}
	if want := []string{"codex", "roborev", "superpowers"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("order = %v, want %v", names, want)
	}
	if got[0].TagPrefix != "rust-v" || got[0].Command != "codex-cli" {
		t.Errorf("codex = %+v", got[0])
	}
	if !reflect.DeepEqual(got[1].VersionArgs, []string{"version"}) {
		t.Errorf("roborev VersionArgs = %v", got[1].VersionArgs)
	}
	if got[2].Kind != KindPlugin {
		t.Errorf("superpowers kind = %q", got[2].Kind)
	}
}

func TestLoadPins_noSection(t *testing.T) {
	p := writeToml(t, "[project]\nlanguage = \"nl\"\n")
	got, err := LoadPins(p)
	if err != nil {
		t.Fatal(err)
	}
	if got != nil {
		t.Errorf("got %+v, want nil", got)
	}
}

func TestLoadPins_invalidPinIsErrNotFatal(t *testing.T) {
	p := writeToml(t, `
[pins.good]
kind = "tool"
repo = "o/good"
version = "1.0.0"

[pins.badkind]
kind = "x"
repo = "o/badkind"
version = "1.0.0"

[pins.noversion]
kind = "plugin"
repo = "o/noversion"

[pins.norepo]
kind = "plugin"
version = "1.0.0"
`)
	got, err := LoadPins(p)
	if err != nil {
		t.Fatalf("LoadPins failed as a whole: %v", err)
	}
	byName := map[string]Pin{}
	for _, pin := range got {
		byName[pin.Name] = pin
	}
	if len(byName) != 4 {
		t.Fatalf("got %d pins, want 4", len(byName))
	}
	for _, n := range []string{"badkind", "noversion", "norepo"} {
		if byName[n].Err == nil {
			t.Errorf("pin %s has no Err", n)
		}
	}
	good := byName["good"]
	if good.Err != nil || good.Version != "1.0.0" || good.Repo != "o/good" {
		t.Errorf("good pin disturbed: %+v", good)
	}
}

func TestLoadPins_missingFileIsError(t *testing.T) {
	if _, err := LoadPins(filepath.Join(t.TempDir(), "nope.toml")); err == nil {
		t.Error("want an error for a missing file")
	}
}

func TestLoadPinsVersionURL(t *testing.T) {
	p := writeToml(t, `
[pins.agentsview]
kind = "tool"
repo = "kenn-io/agentsview"
version = "0.51.0"
version_url = "http://127.0.0.1:8080/api/v1/version"
`)
	got, err := LoadPins(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Err != nil || got[0].VersionURL != "http://127.0.0.1:8080/api/v1/version" {
		t.Fatalf("got %+v", got)
	}
}

func TestLoadPinsVersionURLAndCommandConflict(t *testing.T) {
	for name, extra := range map[string]string{
		"command": `command = "agentsview"`,
		"args":    `version_args = ["version"]`,
		"scheme":  ``,
	} {
		url := "http://127.0.0.1:8080/v"
		if name == "scheme" {
			url = "ftp://127.0.0.1/v"
		}
		p := writeToml(t, "[pins.x]\nkind = \"tool\"\nrepo = \"o/x\"\nversion = \"1.0.0\"\nversion_url = \""+url+"\"\n"+extra+"\n")
		got, err := LoadPins(p)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0].Err == nil {
			t.Errorf("%s: want Err, got %+v", name, got)
		}
	}
}

func TestLoadPins_integrationCheck(t *testing.T) {
	p := writeToml(t, `
[pins.on]
kind = "plugin"
repo = "o/on"
version = "1.0.0"
integration_check = true

[pins.off]
kind = "plugin"
repo = "o/off"
version = "1.0.0"
`)
	got, err := LoadPins(p)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]Pin{}
	for _, pin := range got {
		byName[pin.Name] = pin
	}
	if !byName["on"].IntegrationCheck {
		t.Errorf("on: IntegrationCheck = false, want true")
	}
	if byName["off"].IntegrationCheck {
		t.Errorf("off: IntegrationCheck = true, want false")
	}
}

func TestLoadPins_integrationCheckWrongType(t *testing.T) {
	p := writeToml(t, `
[pins.bad]
kind = "plugin"
repo = "o/bad"
version = "1.0.0"
integration_check = "ja"
`)
	got, err := LoadPins(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Err == nil || got[0].Name != "bad" {
		t.Errorf("got %+v, want one pin bad with Err", got)
	}
}

// Fails when the repository's own lighthouse.toml loses or changes the otelcol-contrib pin, or when
// a measurement against a newer release stops reporting it as behind.
func TestPins_OtelcolContribIsPinned(t *testing.T) {
	pin := otelcolPin(t)
	only := repoWithToml(t, fmt.Sprintf("[pins.%s]\nkind = \"tool\"\nrepo = %q\nversion = %q\ntag_prefix = %q\n",
		pin.Name, pin.Repo, pin.Version, pin.TagPrefix))
	// The repository's other pins (skills, plugins) would clone or read the host: measure this one alone.
	env := Env{
		Root:     only,
		Releases: fakeReleases{rels: []forge.Release{rel("v99.0.0"), rel("cmd/builder/v99.0.0"), rel("v" + pin.Version)}},
		Run:      func(context.Context, string, ...string) (string, error) { return "", exec.ErrNotFound },
		Git:      failingGit{t}, InstalledPlugins: filepath.Join(t.TempDir(), "none.json"),
	}
	rs := Check(context.Background(), env, CheckOptions{Upstream: true, Local: true})
	assertOtelcolRow(t, byKey(rs, pin.Name))
}

// otelcolPin loads the otelcol-contrib pin of the repository's lighthouse.toml and checks its shape.
func otelcolPin(t *testing.T) Pin {
	t.Helper()
	all, err := LoadPins(filepath.Join("..", "..", "lighthouse.toml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, pin := range all {
		if pin.Name != "otelcol-contrib" {
			continue
		}
		if pin.Err != nil || pin.Kind != KindTool || pin.Repo != "open-telemetry/opentelemetry-collector-releases" ||
			pin.Command != "otelcol-contrib" || pin.TagPrefix != "v" {
			t.Fatalf("pin = %+v", pin)
		}
		return pin
	}
	t.Fatal("lighthouse.toml has no [pins.otelcol-contrib]")
	return Pin{}
}

func assertOtelcolRow(t *testing.T, got PinResult) {
	t.Helper()
	if got.Upstream == nil || got.Upstream.Status != StatusBehind {
		t.Errorf("upstream = %+v, want behind", got.Upstream)
	}
	if got.Local == nil || got.Local.Status != StatusError || !strings.Contains(got.Local.Detail, "is not on PATH") {
		t.Errorf("local = %+v, want an `is not on PATH` error row", got.Local)
	}
}
