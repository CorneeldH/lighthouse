package secretscan

import (
	"io/fs"
	"strings"

	"github.com/CorneeldH/lighthouse/pack"
)

// The markers around the block init writes at the top of .git/hooks/pre-push.
const (
	BlockBegin = "# >>> lighthouse secret-scan >>>"
	BlockEnd   = "# <<< lighthouse secret-scan <<<"
)

// The markers of the block tools/hooks/install.sh wrote before the scan moved into pack/core.
const (
	legacyBegin = "# >>> lighthouse secret scan (tools/hooks/install.sh) >>>"
	legacyEnd   = "# <<< lighthouse secret scan <<<"
)

// templatePath is the block inside pack.Files; it is also the script unit of the secret-scan component.
const templatePath = "core/scripts/secret-scan-block.sh"

const defaultShebang = "#!/bin/sh"

// Template returns the block as pack/core ships it, markers included.
func Template() (string, error) {
	b, err := fs.ReadFile(pack.Files, templatePath)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// Upsert returns current with block directly below its shebang, after removing an earlier block with the new or the
// legacy markers. A hook without a shebang gets #!/bin/sh. Every other line keeps its bytes, line ending included,
// so a second call with the same block returns its input.
func Upsert(current, block string) string {
	rest := Remove(current)
	shebang, body := defaultShebang+"\n", rest
	if strings.HasPrefix(rest, "#!") {
		i := strings.IndexByte(rest, '\n')
		if i < 0 {
			shebang, body = rest+"\n", ""
		} else {
			shebang, body = rest[:i+1], rest[i+1:]
		}
	}
	if block != "" && !strings.HasSuffix(block, "\n") {
		block += "\n"
	}
	return shebang + block + body
}

// Remove returns current without the block between the new or the legacy markers; every other line stays as it is.
func Remove(current string) string {
	var out strings.Builder
	skipUntil := ""
	for _, line := range strings.SplitAfter(current, "\n") {
		bare := strings.TrimRight(line, "\r\n")
		switch {
		case skipUntil != "":
			if bare == skipUntil {
				skipUntil = ""
			}
		case bare == BlockBegin:
			skipUntil = BlockEnd
		case bare == legacyBegin:
			skipUntil = legacyEnd
		default:
			out.WriteString(line)
		}
	}
	return out.String()
}

// Has reports whether current holds the block with the new markers; the legacy block does not count.
func Has(current string) bool {
	return hasLine(current, BlockBegin)
}

// HasLegacy reports whether current holds the block of tools/hooks/install.sh.
func HasLegacy(current string) bool {
	return hasLine(current, legacyBegin)
}

func hasLine(s, want string) bool {
	for _, line := range strings.Split(s, "\n") {
		if strings.TrimRight(line, "\r") == want {
			return true
		}
	}
	return false
}
