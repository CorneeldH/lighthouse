// Package harnessmatrix is the control matrix of the multi-harness slice: per boundary the
// layer that still holds without Claude Code. A boundary that only a Claude Code hook
// enforces is missing for Codex until a git hook or a CI job covers it.
package harnessmatrix

// Layer is the place where a boundary is enforced.
type Layer string

const (
	LayerClaudeHook Layer = "claude-hook"
	LayerGitHook    Layer = "git-hook"
	LayerCI         Layer = "ci"
	LayerNone       Layer = "none"
)

// Status is the outcome of a boundary for one harness.
type Status string

const (
	StatusHolds   Status = "holds"
	StatusMissing Status = "missing"
)

// Roles a harness can take in a run.
const (
	RoleImplement = "implement"
	RoleReview    = "review"
)

// Boundary is one rule that must hold and the layer that enforces it per harness.
type Boundary struct {
	Name     string
	Required []string         // roles for which the boundary is required
	Layers   map[string]Layer // harness -> layer
	// Available: the layer exists in the repo. Executed: a trial has proven it runs.
	Available bool
	Executed  bool
	Evidence  string
}

// For reports whether the boundary holds for a harness: it does when a layer other than
// LayerNone is set for it. An unknown harness has no layer, so it is missing.
func (b Boundary) For(harness string) Status {
	l, ok := b.Layers[harness]
	if !ok || l == LayerNone {
		return StatusMissing
	}
	return StatusHolds
}

var (
	allRoles  = []string{RoleImplement, RoleReview}
	writeOnly = []string{RoleImplement} // review is read-only: a write-blocking boundary is not required
)

func hook(name, evidence string) Boundary {
	return Boundary{
		Name:      name,
		Required:  writeOnly,
		Layers:    map[string]Layer{"claude": LayerClaudeHook, "codex": LayerNone},
		Available: true,
		Evidence:  evidence,
	}
}

func ci(name string, required []string, evidence string) Boundary {
	return Boundary{
		Name:      name,
		Required:  required,
		Layers:    map[string]Layer{"claude": LayerCI, "codex": LayerCI},
		Available: true,
		Evidence:  evidence,
	}
}

// Boundaries lists every boundary: the names in pack/core/hooks/blocking plus the two
// that only CI enforces. The repo has no tracked git hooks, so for codex only what
// .github/workflows enforces is LayerCI; the rest is LayerNone.
func Boundaries() []Boundary {
	const claudeOnly = "pack/core/hooks: Claude Code hook only, no git hook or CI job"
	return []Boundary{
		hook("main-commit-gate", claudeOnly),
		hook("worktree-check", claudeOnly),
		hook("commit-test-gate", claudeOnly+"; CI job go-test runs the tests on the PR"),
		hook("no-verify-check", claudeOnly),
		hook("pr-create-gate", claudeOnly),
		hook("workflow-push-gate", claudeOnly),
		hook("bash-write-check", claudeOnly),
		hook("md-link-check", claudeOnly+"; CI job lint-check covers part of it"),
		hook("code-language-check", claudeOnly),
		ci("secret-scan", allRoles, ".github/workflows/lighthouse-secret-scan.yml and ci.yml job secret-scan (gitleaks)"),
		ci("changelog-fragment", writeOnly, ".github/workflows/ci.yml job changelog"),
	}
}
