package policy

// A go test that runs from a git hook inherits GIT_DIR; without the gitenvscrub import the fixture
// repositories of the tests commit in the real repository (#463).
import (
	"slices"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/gitenvscrub"
)

// Fails when the variables gitEnv drops drift from the list gitenvscrub keeps.
func TestRepoVarsMatchGitenvscrub(t *testing.T) {
	if !slices.Equal(repoVars, gitenvscrub.Vars) {
		t.Errorf("repoVars = %v, want gitenvscrub.Vars %v", repoVars, gitenvscrub.Vars)
	}
}
