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

// Remove returns current without each block between the new or the legacy markers; every other line stays as it is.
// A begin marker whose end marker never follows is no block: its lines stay, so a truncated hook loses nothing.
func Remove(current string) string {
	out, _ := strip(current)
	return out
}

// Has reports whether current holds a complete block with the new markers; the legacy block does not count.
func Has(current string) bool {
	_, found := strip(current)
	return found[BlockBegin]
}

// HasLegacy reports whether current holds a complete block of tools/hooks/install.sh.
func HasLegacy(current string) bool {
	_, found := strip(current)
	return found[legacyBegin]
}

// strip removes every complete block from current and reports which begin markers opened one.
func strip(current string) (string, map[string]bool) {
	ends := map[string]string{BlockBegin: BlockEnd, legacyBegin: legacyEnd}
	found := map[string]bool{}
	var out, held strings.Builder
	begin := ""
	for _, line := range strings.SplitAfter(current, "\n") {
		bare := strings.TrimRight(line, "\r\n")
		switch {
		case begin != "":
			held.WriteString(line)
			if bare == ends[begin] {
				found[begin] = true
				begin = ""
				held.Reset()
			}
		case ends[bare] != "":
			begin = bare
			held.WriteString(line)
		default:
			out.WriteString(line)
		}
	}
	out.WriteString(held.String())
	return out.String(), found
}

// The markers around the sensitive-refs call inside the block; init drops those lines unless the component is on.
const (
	SensitiveRefsBegin = "# >>> lighthouse sensitive-refs >>>"
	SensitiveRefsEnd   = "# <<< lighthouse sensitive-refs <<<"
)

// Render returns block for the stand of sensitive-refs: on keeps it as it is, off drops the lines from
// SensitiveRefsBegin through SensitiveRefsEnd, so a repo with the component off gets the block it had before the
// call existed. ok is false when block holds no complete section (packs that do not know sensitive-refs); block
// is then returned unchanged.
func Render(block string, sensitiveRefs bool) (rendered string, ok bool) {
	begin := strings.Index(block, "\n"+SensitiveRefsBegin+"\n")
	if begin < 0 {
		return block, false
	}
	begin++ // the marker line itself
	end := strings.Index(block[begin:], "\n"+SensitiveRefsEnd+"\n")
	if end < 0 {
		return block, false
	}
	end += begin + len("\n"+SensitiveRefsEnd+"\n")
	if sensitiveRefs {
		return block, true
	}
	return block[:begin] + block[end:], true
}
