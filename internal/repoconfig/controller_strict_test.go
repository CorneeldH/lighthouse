package repoconfig

import (
	"reflect"
	"strings"
	"testing"
)

const controllerHead = "[forge]\nrepo = \"o/r\"\n"

// Fails when an unknown key under [controller] is ignored, or the version-skew text is lost.
func TestControllerUnknownKeyFailsLoad(t *testing.T) {
	t.Run("repo newer than binary", func(t *testing.T) {
		setBinary(t, "v0.41.2")
		dir := write(t, controllerHead+"[controller]\nspec_reviw = true\n")
		writeManifest(t, dir, "v0.99.0")
		_, err := Load(dir)
		if err == nil || !strings.Contains(err.Error(), "draait v0.99.0, deze binary is v0.41.2") {
			t.Fatalf("Load err = %v, want the version-skew text", err)
		}
	})
	t.Run("plain typo", func(t *testing.T) {
		setBinary(t, "v0.41.2")
		dir := write(t, controllerHead+"[controller]\nspec_reviw = true\n")
		writeManifest(t, dir, "v0.41.2")
		_, err := Load(dir)
		if err == nil || !strings.Contains(err.Error(), "unknown key controller.spec_reviw") {
			t.Fatalf("Load err = %v, want unknown key controller.spec_reviw", err)
		}
	})
}

// Fails when a value of the wrong kind in [controller] loads.
func TestControllerWrongKindFails(t *testing.T) {
	dir := write(t, controllerHead+"[controller]\nspec_review = \"yes\"\n")
	if _, err := Load(dir); err == nil {
		t.Fatal("Load accepted spec_review = \"yes\"")
	}
}

// Fails when a field is added to rawController without a kind in ControllerKeys.
func TestControllerKeysCoverRawController(t *testing.T) {
	tables := map[string]bool{"Triage": true, "Locations": true}
	want := map[string]string{}
	typ := reflect.TypeOf(rawController{})
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		if tables[f.Name] {
			continue
		}
		want[f.Tag.Get("toml")] = "" // kind checked below
	}
	got := ControllerKeys()
	for key := range want {
		if _, ok := got[key]; !ok {
			t.Errorf("ControllerKeys() lacks %q", key)
		}
	}
	if len(got) != len(want) {
		t.Errorf("ControllerKeys() = %v, want exactly the scalar fields of rawController", got)
	}
	wantKinds := map[string]string{"profile": "str", "spec_review": "bool", "plan_review": "bool", "bij_rondegrens": "str"}
	if !reflect.DeepEqual(got, wantKinds) {
		t.Errorf("ControllerKeys() = %v, want %v", got, wantKinds)
	}
}

// Fails when ValidateController accepts text the load would refuse, or refuses valid text.
func TestValidateController(t *testing.T) {
	setBinary(t, "v0.41.2")
	dir := write(t, controllerHead)
	path := dir + "/lighthouse.toml"
	if err := ValidateController(path, []byte(controllerHead+"[controller]\nprofile = \"a\"\nspec_review = false\n[controller.triage]\nmax_forwarded = 2\n")); err != nil {
		t.Errorf("valid text: %v", err)
	}
	if err := ValidateController(path, []byte(controllerHead+"[controller]\nnope = 1\n")); err == nil || !strings.Contains(err.Error(), "unknown key controller.nope") {
		t.Errorf("unknown key: err = %v", err)
	}
	if err := ValidateController(path, []byte(controllerHead+"[controller]\nplan_review = 3\n")); err == nil {
		t.Error("wrong kind accepted")
	}
}
