package hubsync

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strings"
)

// RelPath returns p relative to the first root that contains it (p equal to that root yields ""),
// or "" when p is empty or lies under none of them. A relative p is already relative to its root
// (collect stores plan_path that way): it passes cleaned, or "" when it climbs out with "..".
// No absolute path leaves the machine.
func RelPath(p string, roots ...string) string {
	if p == "" {
		return ""
	}
	if !filepath.IsAbs(p) {
		return cleanRel(p)
	}
	for _, root := range roots {
		if root == "" {
			continue
		}
		rel, err := filepath.Rel(root, p)
		if err != nil || escapes(rel) {
			continue
		}
		if rel == "." {
			return ""
		}
		return rel
	}
	return ""
}

// cleanRel is a relative path cleaned, or "" for "." and a path that climbs out with "..".
func cleanRel(p string) string {
	rel := filepath.Clean(p)
	if rel == "." || escapes(rel) {
		return ""
	}
	return rel
}

func escapes(rel string) bool {
	return rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// ScrubHome replaces every occurrence of home in line by "~", where home ends at a path boundary
// (not inside a longer name such as /home/user for home /home/u). A trailing slash on home is
// ignored; an empty home or "/" changes nothing.
func ScrubHome(line, home string) string {
	home = strings.TrimRight(home, "/")
	if home == "" {
		return line
	}
	var b strings.Builder
	for {
		i := strings.Index(line, home)
		if i < 0 {
			break
		}
		end := i + len(home)
		b.WriteString(line[:i])
		if end < len(line) && isNameByte(line[end]) {
			b.WriteString(home)
		} else {
			b.WriteString("~")
		}
		line = line[end:]
	}
	b.WriteString(line)
	return b.String()
}

func isNameByte(c byte) bool {
	return c == '_' || c == '-' || (c|0x20 >= 'a' && c|0x20 <= 'z') || (c >= '0' && c <= '9')
}

// ledgerSource is review.LedgerSource: a ledger finding's source id is "<plan path>#<task>#<n>".
const ledgerSource = "sdd-ledger"

// planHashLen is the number of hex characters of the hash that stands in for a plan path.
const planHashLen = 12

// wireSourceID is the source id as it goes on the line. For a ledger finding an absolute plan path
// in it is made relative to the roots; one under none of them becomes the first planHashLen hex
// characters of its sha256, so it stays unique per plan without leaving the machine. A relative
// plan path stays. Every other source id passes unchanged.
func wireSourceID(source, id string, roots ...string) string {
	if source != ledgerSource {
		return id
	}
	cut := ledgerSuffix(id)
	plan := id[:cut]
	if filepath.IsAbs(plan) {
		plan = wirePlan(plan, roots)
	}
	return plan + id[cut:]
}

func wirePlan(plan string, roots []string) string {
	if rel := RelPath(plan, roots...); rel != "" {
		return rel
	}
	sum := sha256.Sum256([]byte(plan))
	return hex.EncodeToString(sum[:])[:planHashLen]
}

// ledgerSuffix is where "#<task>#<n>" starts in a ledger source id, or len(id) without it.
func ledgerSuffix(id string) int {
	i := strings.LastIndex(id, "#")
	if i < 0 {
		return len(id)
	}
	if j := strings.LastIndex(id[:i], "#"); j >= 0 {
		return j
	}
	return i
}
