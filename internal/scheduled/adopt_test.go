package scheduled_test

import (
	"testing"

	"github.com/CorneeldH/lighthouse/internal/scheduled"
	"github.com/CorneeldH/lighthouse/internal/scheduled/archscan"
	"github.com/CorneeldH/lighthouse/internal/scheduled/reflect"
)

// Classification: unit (the registry). The jobs register their Adopter from their own package, so
// this external test package may import them without an import cycle.

type fakeAdopter struct{ scheduled.Adopter }

func TestAdopterOfKnowsTheJobsThatRegistered(t *testing.T) {
	// Fails if reflect or archscan stops registering its Adopter in init, or registers it under
	// another name.
	for _, name := range []string{reflect.Name, archscan.Name} {
		if a, ok := scheduled.AdopterOf(name); !ok || a == nil {
			t.Errorf("AdopterOf(%q) = %v, %v, want an Adopter", name, a, ok)
		}
	}
}

func TestAdopterOfUnknownJob(t *testing.T) {
	// Fails if AdopterOf invents an Adopter for a job that registered none.
	if a, ok := scheduled.AdopterOf("no-such-job"); ok || a != nil {
		t.Errorf("AdopterOf(no-such-job) = %v, %v, want none", a, ok)
	}
}

func TestRegisterAdopterReplacesOnSameName(t *testing.T) {
	// Fails if a later RegisterAdopter of a name does not replace the earlier one.
	first, second := &fakeAdopter{}, &fakeAdopter{}
	scheduled.RegisterAdopter("adopt-test-job", first)
	scheduled.RegisterAdopter("adopt-test-job", second)
	if a, _ := scheduled.AdopterOf("adopt-test-job"); a != scheduled.Adopter(second) {
		t.Errorf("AdopterOf returned %v, want the second registration", a)
	}
}
