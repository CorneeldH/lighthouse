package cli

import (
	"testing"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
)

// A profile gives its model and effort; an unknown one gives neither.
func TestModelOf(t *testing.T) {
	model := modelOf(hostconfig.Dispatch{Profiles: map[string]hostconfig.Profile{
		"build": {Model: "haiku", Effort: "low"},
	}})
	if m, e := model("build"); m != "haiku" || e != "low" {
		t.Errorf("build = %q, %q, want haiku, low", m, e)
	}
	if m, e := model("unknown"); m+e != "" {
		t.Errorf("unknown = %q, %q, want neither", m, e)
	}
}
