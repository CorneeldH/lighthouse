package cli

import (
	"fmt"
	"io"
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// commentCut finds the start of a trailing comment: only a "#" after a space, so owner/repo#114 stays.
var commentCut = regexp.MustCompile(`\s#`)

// redirectCut finds the start of a redirect: a ">" after a space, with an optional fd digit, so
// the ">" of a placeholder such as <sha> stays.
var redirectCut = regexp.MustCompile(`\s\d?>`)

// exampleSegments returns the "lighthouse ..." segments of one Example line, each cut at a
// trailing comment or redirect, as token lists without the leading "lighthouse".
func exampleSegments(line string) [][]string {
	var out [][]string
	for _, seg := range strings.Split(line, "|") {
		seg = strings.TrimSpace(seg)
		if seg != "lighthouse" && !strings.HasPrefix(seg, "lighthouse ") {
			continue
		}
		if loc := commentCut.FindStringIndex(seg); loc != nil {
			seg = seg[:loc[0]]
		}
		if loc := redirectCut.FindStringIndex(seg); loc != nil {
			seg = seg[:loc[0]]
		}
		out = append(out, strings.Fields(seg)[1:])
	}
	return out
}

// hasFlag says whether a token names a flag of cmd: a long flag by name, a short flag by its shorthand.
func hasFlag(cmd *cobra.Command, tok string) bool {
	if strings.HasPrefix(tok, "--") {
		name, _, _ := strings.Cut(tok[2:], "=")
		return cmd.Flags().Lookup(name) != nil || cmd.InheritedFlags().Lookup(name) != nil
	}
	return cmd.Flags().ShorthandLookup(tok[1:2]) != nil || cmd.InheritedFlags().ShorthandLookup(tok[1:2]) != nil
}

// isFlagToken says whether a token looks like a flag: "-" alone is a value.
func isFlagToken(tok string) bool { return strings.HasPrefix(tok, "-") && tok != "-" }

// checkExampleRest checks the tokens Find left over: flags must exist, and a group must not
// get a positional token (Find returns the group for an unknown subcommand, without error).
func checkExampleRest(found *cobra.Command, root *cobra.Command, rest []string) error {
	for _, tok := range rest {
		if tok == "--" {
			return nil
		}
		if !isFlagToken(tok) {
			if isGroup(found) && found != root {
				return fmt.Errorf("unknown subcommand %q under %q", tok, found.CommandPath())
			}
			continue
		}
		if !hasFlag(found, tok) {
			return fmt.Errorf("unknown flag %q for %q", tok, found.CommandPath())
		}
	}
	return nil
}

// checkExampleSegment resolves one segment and returns the command it addresses.
func checkExampleSegment(root *cobra.Command, args []string) (*cobra.Command, error) {
	found, rest, err := root.Find(args)
	if err != nil {
		return nil, err
	}
	if found == root && len(args) > 0 {
		return nil, fmt.Errorf("unknown command %q", args[0])
	}
	if found.DisableFlagParsing {
		return found, nil
	}
	return found, checkExampleRest(found, root, rest)
}

// checkExample checks every line of an Example: each segment must resolve and carry known flags,
// and at least one segment must resolve to cmd itself (Find returns the group for an unknown
// subcommand, without error).
func checkExample(root, cmd *cobra.Command, example string) error {
	own := false
	lines := strings.Split(example, "\n")
	for i, line := range lines {
		segs := exampleSegments(line)
		if len(segs) == 0 && lineNeedsSegment(lines, i) {
			return fmt.Errorf("%q: no lighthouse command on this line", strings.TrimSpace(line))
		}
		for _, args := range segs {
			found, err := checkExampleSegment(root, args)
			if err != nil {
				return fmt.Errorf("%q: %w", strings.TrimSpace(line), err)
			}
			if found == cmd {
				own = true
			}
		}
	}
	if strings.TrimSpace(example) != "" && !own {
		return fmt.Errorf("no segment resolves to %q", cmd.CommandPath())
	}
	return nil
}

// lineNeedsSegment says whether line i of an Example must hold a lighthouse segment: not when it
// is empty, a comment, the start of a pipe that the next line continues, or itself a continuation.
func lineNeedsSegment(lines []string, i int) bool {
	t := strings.TrimSpace(lines[i])
	if t == "" || strings.HasPrefix(t, "#") || strings.HasSuffix(t, "|") {
		return false
	}
	return i+1 >= len(lines) || !strings.HasPrefix(strings.TrimSpace(lines[i+1]), "|")
}

func TestExampleChecker(t *testing.T) {
	root := NewRoot(strings.NewReader(""), io.Discard, io.Discard)
	find := func(args ...string) *cobra.Command {
		c, _, err := root.Find(args)
		if err != nil || c == root {
			t.Fatalf("command %v not found", args)
		}
		return c
	}
	cases := []struct {
		name    string
		cmd     []string
		example string
		wantErr bool
	}{
		{"plain", []string{"brake", "faults"}, "  lighthouse brake faults", false},
		{"disabled flag parsing accepts any flag", []string{"gate", "go"}, "  lighthouse gate go -- go test -race", false},
		{"forge api passes its flags on", []string{"forge", "api"}, "  lighthouse forge api repos/o/r/issues -X GET", false},
		{"flags after -- are not checked", []string{"brake", "faults"}, "  lighthouse brake faults -- --nonexistent", false},
		{"comment cut", []string{"brake", "faults"}, "  lighthouse brake faults # --nonexistent", false},
		{"hash in an argument stays", []string{"brake", "faults"}, "  lighthouse brake faults owner/repo#114", false},
		{"redirect cut", []string{"brake", "faults"}, "  lighthouse brake faults > --nonexistent.txt", false},
		{"stderr redirect cut", []string{"brake", "faults"}, "  lighthouse brake faults 2>/dev/null", false},
		{"stderr to stdout cut", []string{"brake", "faults"}, "  lighthouse brake faults 2>&1", false},
		{"placeholder is no redirect", []string{"brake", "faults"}, "  lighthouse brake faults <sha> --nonexistent", true},
		{"placeholder then redirect", []string{"brake", "faults"}, "  lighthouse brake faults <sha> > out.txt", false},
		{"pipe into the command", []string{"brake", "faults"}, "  echo '{}' | lighthouse brake faults", false},
		{"unknown subcommand under a group", []string{"forge", "issue", "view"}, "  lighthouse forge issue vieww 123", true},
		{"unknown flag", []string{"brake", "faults"}, "  lighthouse brake faults --nonexistent", true},
		{"unknown top command", []string{"brake", "faults"}, "  lighthouse nonexistent", true},
		{"typo in subcommand", []string{"brake", "faults"}, "  lighthouse brake faultz", true},
		{"example points at another command", []string{"brake", "faults"}, "  lighthouse config", true},
		{"typo in the command word on the second line", []string{"brake", "faults"}, "  lighthouse brake faults\n  lighthose brake faults", true},
		{"env prefix is not checked and so not allowed", []string{"brake", "faults"}, "  lighthouse brake faults\n  FOO=1 lighthouse brake faults", true},
		{"and-chain is not allowed", []string{"brake", "faults"}, "  lighthouse brake faults\n  true && lighthouse brake faults", true},
		{"pipe continued on the next line", []string{"brake", "faults"}, "  echo '{}' |\n  lighthouse brake faults", false},
		{"comment line is skipped", []string{"brake", "faults"}, "  # note\n  lighthouse brake faults", false},
		{"unknown flag on the second line", []string{"brake", "faults"}, "  lighthouse brake faults\n  lighthouse brake faults --nonexistent", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := checkExample(root, find(tc.cmd...), tc.example)
			if (err != nil) != tc.wantErr {
				t.Fatalf("checkExample error = %v, want error: %v", err, tc.wantErr)
			}
		})
	}
}

func TestExamplesResolve(t *testing.T) {
	root := NewRoot(strings.NewReader(""), io.Discard, io.Discard)
	for _, c := range inventoryCommands(root) {
		if c.Example == "" {
			continue
		}
		t.Run(invPath(root, c), func(t *testing.T) {
			if err := checkExample(root, c, c.Example); err != nil {
				t.Error(err)
			}
		})
	}
}
