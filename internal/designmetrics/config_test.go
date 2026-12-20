package designmetrics

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeToml(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "lighthouse.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestLoadConfigDefaults(t *testing.T) {
	want := Config{
		Threshold: 0.20, StableRounds: 4,
		MinDelta:  MinDelta{Duplication: 0.005, Imports: 2, ChangeAmp: 2, Hotspots: 500},
		DupWindow: 6, DupMinChars: 40, HotspotWindowDays: 90, HotspotMinShared: 5,
	}
	if got := DefaultConfig(); !reflect.DeepEqual(got, want) {
		t.Fatalf("DefaultConfig = %+v, want %+v", got, want)
	}
	for name, dir := range map[string]string{
		"no file":  t.TempDir(),
		"no table": writeToml(t, "[project]\nlanguage = \"nl\"\n\n[other]\nx = 1\n"),
	} {
		got, err := LoadConfig(dir)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v, %v; want defaults", name, got, err)
		}
	}
}

func TestLoadConfigPartialOverride(t *testing.T) {
	dir := writeToml(t, "[design_metrics]\nthreshold = 0.5\n\n[design_metrics.min_delta]\nimports = 9\n\n[design_metrics.hotspots]\nmin_shared = 7\n")
	got, err := LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := DefaultConfig()
	want.Threshold = 0.5
	want.MinDelta.Imports = 9
	want.HotspotMinShared = 7
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestLoadConfigErrors(t *testing.T) {
	cases := map[string]struct{ body, key string }{
		"unknown key":      {"[design_metrics]\nthresold = 0.1\n", "thresold"},
		"contracts key":    {"[design_metrics]\ncontracts = 1\n", "contracts"},
		"negative":         {"[design_metrics]\nthreshold = -0.1\n", "threshold"},
		"stable rounds":    {"[design_metrics]\nstable_rounds = 1\n", "stable_rounds"},
		"window days":      {"[design_metrics.hotspots]\nwindow_days = 0\n", "window_days"},
		"unknown subtable": {"[design_metrics.min_delta]\nfoo = 1\n", "foo"},
	}
	for name, c := range cases {
		_, err := LoadConfig(writeToml(t, c.body))
		if err == nil || !strings.Contains(err.Error(), c.key) {
			t.Errorf("%s: err = %v, want mention of %q", name, err, c.key)
		}
	}
}

func TestLoadConfigIgnoresOtherTables(t *testing.T) {
	if _, err := LoadConfig(writeToml(t, "[whatever]\nfoo = 1\n[design_metrics]\nthreshold = 0.3\n")); err != nil {
		t.Fatalf("other table must be ignored: %v", err)
	}
}

func TestLoadConfigJoinsAllErrors(t *testing.T) {
	_, err := LoadConfig(writeToml(t, "[design_metrics]\nthresold = 1\nstable_rounds = 1\nthreshold = -1\n\n[design_metrics.hotspots]\nwindow_days = 0\n"))
	if err == nil {
		t.Fatal("want error")
	}
	for _, k := range []string{"thresold", "stable_rounds", "threshold", "window_days"} {
		if !strings.Contains(err.Error(), k) {
			t.Errorf("error %q lacks %q", err, k)
		}
	}
}

const layersContract = "[[design_metrics.contracts]]\nname = \"cli boven de kern\"\nkind = \"layers\"\nlayers = [\"internal/cli\", \"internal/dispatch/\", \"internal/store\"]\n"
const forbiddenContract = "[[design_metrics.contracts]]\nname = \"store kent de forge niet\"\nkind = \"forbidden\"\nfrom = [\"internal/store\"]\nto = [\"internal/forge\"]\n"

func TestContractsLoad(t *testing.T) {
	got, err := LoadConfig(writeToml(t, layersContract+"\n"+forbiddenContract))
	if err != nil {
		t.Fatal(err)
	}
	want := []Contract{
		{Name: "cli boven de kern", Kind: "layers", Layers: []string{"internal/cli", "internal/dispatch", "internal/store"}},
		{Name: "store kent de forge niet", Kind: "forbidden", From: []string{"internal/store"}, To: []string{"internal/forge"}},
	}
	if !reflect.DeepEqual(got.Contracts, want) {
		t.Fatalf("Contracts = %+v, want %+v", got.Contracts, want)
	}
}

func TestContractsErrors(t *testing.T) {
	cases := map[string]struct{ body, key string }{
		"unknown kind":     {"[[design_metrics.contracts]]\nname = \"a\"\nkind = \"cycle\"\n", "kind"},
		"missing kind":     {"[[design_metrics.contracts]]\nname = \"a\"\n", "kind"},
		"missing name":     {"[[design_metrics.contracts]]\nkind = \"layers\"\nlayers = [\"a\"]\n", "name"},
		"empty layers":     {"[[design_metrics.contracts]]\nname = \"a\"\nkind = \"layers\"\nlayers = []\n", "layers"},
		"no layers":        {"[[design_metrics.contracts]]\nname = \"a\"\nkind = \"layers\"\n", "layers"},
		"empty from":       {"[[design_metrics.contracts]]\nname = \"a\"\nkind = \"forbidden\"\nto = [\"b\"]\n", "from"},
		"empty to":         {"[[design_metrics.contracts]]\nname = \"a\"\nkind = \"forbidden\"\nfrom = [\"b\"]\n", "to"},
		"duplicate name":   {layersContract + "\n" + layersContract, "duplicate"},
		"unknown key":      {"[[design_metrics.contracts]]\nname = \"a\"\nkind = \"layers\"\nlayers = [\"a\"]\nlayres = [\"b\"]\n", "layres"},
		"layers in forbid": {forbiddenContract + "layers = [\"x\"]\n", "layers"},
		"from in layers":   {layersContract + "from = [\"x\"]\n", "from"},
		"empty path":       {"[[design_metrics.contracts]]\nname = \"a\"\nkind = \"layers\"\nlayers = [\"a\", \"\"]\n", "layers"},
	}
	for name, c := range cases {
		_, err := LoadConfig(writeToml(t, c.body))
		if err == nil || !strings.Contains(err.Error(), c.key) || !strings.Contains(err.Error(), "design_metrics.contracts") {
			t.Errorf("%s: err = %v, want design_metrics.contracts error naming %q", name, err, c.key)
		}
	}
}

func TestNoContractsIsEmpty(t *testing.T) {
	got, err := LoadConfig(writeToml(t, "[design_metrics]\nthreshold = 0.3\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Contracts) != 0 {
		t.Fatalf("Contracts = %+v, want none", got.Contracts)
	}
}

func TestContractPathsAreCleaned(t *testing.T) {
	got, err := LoadConfig(writeToml(t, "[[design_metrics.contracts]]\nname = \"a\"\nkind = \"layers\"\nlayers = [\"internal/./cli/\", \"internal//store\"]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"internal/cli", "internal/store"}; !reflect.DeepEqual(got.Contracts[0].Layers, want) {
		t.Fatalf("Layers = %q, want %q", got.Contracts[0].Layers, want)
	}
}

func TestContractPathOutsideRepoIsError(t *testing.T) {
	const wantRule = "must be a directory inside the repo"
	cases := map[string]struct{ list, key string }{
		"dot":         {"layers = [\".\", \"a\"]", "contracts[0].layers"},
		"dot slash":   {"layers = [\"./\", \"a\"]", "contracts[0].layers"},
		"absolute":    {"layers = [\"/etc\", \"a\"]", "contracts[0].layers"},
		"parent":      {"layers = [\"..\", \"a\"]", "contracts[0].layers"},
		"escaping":    {"layers = [\"a/../../b\", \"a\"]", "contracts[0].layers"},
		"from escape": {"from = [\"../x\"]\nto = [\"a\"]", "contracts[0].from"},
	}
	for name, c := range cases {
		kind := "layers"
		if strings.HasPrefix(c.list, "from") {
			kind = "forbidden"
		}
		body := "[[design_metrics.contracts]]\nname = \"a\"\nkind = \"" + kind + "\"\n" + c.list + "\n"
		_, err := LoadConfig(writeToml(t, body))
		if err == nil || !strings.Contains(err.Error(), "design_metrics."+c.key+" "+wantRule) {
			t.Errorf("%s: err = %v, want design_metrics.%s %s", name, err, c.key, wantRule)
		}
	}
}

func TestForbiddenFromAndToShareDirectoryIsError(t *testing.T) {
	body := "[[design_metrics.contracts]]\nname = \"a\"\nkind = \"forbidden\"\nfrom = [\"x\", \"y\"]\nto = [\"z\", \"y/\"]\n"
	_, err := LoadConfig(writeToml(t, body))
	if err == nil || !strings.Contains(err.Error(), `design_metrics.contracts[0].to shares a directory with from: "y"`) {
		t.Errorf("err = %v, want design_metrics.contracts[0].to naming the shared directory", err)
	}
}
