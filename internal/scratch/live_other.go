//go:build !linux

package scratch

// ProcLiveness has no /proc to read here: it never answers, so nothing is removed.
func ProcLiveness(procRoot, sessionsDir string) LiveFunc {
	return func(Session) Liveness { return Unknown }
}
