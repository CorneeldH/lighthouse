package forge_test

import (
	"slices"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/forge/forgesuite"
)

// The contract table of forgesuite must call exactly the methods the decorator guards.
func TestForgesuiteCallsEveryGuardedMethod(t *testing.T) {
	want := slices.Sorted(slices.Values(forge.GuardedMethods))
	if got := forgesuite.GuardedMethods(); !slices.Equal(got, want) {
		t.Errorf("forgesuite guard table = %v, want guardedMethods %v", got, want)
	}
}
