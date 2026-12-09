package vulnscan

import (
	"github.com/BurntSushi/toml"

	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/manifest"
)

// The stand of the gate and the packs of the scope also come from the default branch, as the accept
// list does: a push or a PR that adds a vulnerable dependency must not switch its own gate off or
// drop its own pack (spec #615, 5.5). The work tree can only add to what the default branch holds.

// OnAt reports whether the component vuln-scan is on in .lighthouse/components.toml at ref. A ref
// that is no commit says nothing (false: the work tree decides alone); a missing or unreadable file
// at a commit is on, as everywhere: stricter, never greener.
func OnAt(toplevel, ref string) bool {
	if !isCommit(toplevel, ref) {
		return false
	}
	out, err := git(toplevel, "show", ref+":"+levels.InstalledPath)
	if err != nil {
		return true
	}
	var raw struct {
		Components map[string]levels.Stand `toml:"components"`
	}
	if _, err := toml.Decode(out, &raw); err != nil {
		return true
	}
	return levels.Installed{Components: raw.Components}.Stand("vuln-scan") != levels.StandOff
}

// packagesAt gives the packages of .lighthouse/manifest.toml at ref; none when ref, file or packages
// cannot be read.
func packagesAt(toplevel, ref string) []string {
	if ref == "" || !isCommit(toplevel, ref) {
		return nil
	}
	out, err := git(toplevel, "show", ref+":"+manifest.Path)
	if err != nil {
		return nil
	}
	var m struct {
		Packages []string `toml:"packages"`
	}
	if _, err := toml.Decode(out, &m); err != nil {
		return nil
	}
	return m.Packages
}

func isCommit(toplevel, ref string) bool {
	_, err := git(toplevel, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	return err == nil
}
