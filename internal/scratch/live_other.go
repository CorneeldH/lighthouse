//go:build !linux

package scratch

// ProcLiveness has no /proc to read here: it never answers, so nothing is removed.
func ProcLiveness(procRoot, stateDir string) LiveFunc {
	return func(string) Liveness { return Unknown }
}
