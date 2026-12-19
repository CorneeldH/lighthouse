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
		if i := strings.Index(seg, ">"); i >= 0 {
			seg = seg[:i]
		}
		out = append(out, strings.Fields(seg)[1:])
	}
	return out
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
	for _, tok := range rest {
		if tok == "--" {
			break
		}
		if !strings.HasPrefix(tok, "-") || tok == "-" {
			if isGroup(found) && found != root {
				return nil, fmt.Errorf("unknown subcommand %q under %q", tok, found.CommandPath())
			}
			continue
		}
		var name string
		short := !strings.HasPrefix(tok, "--")
		if short {
			name = tok[1:2]
		} else {
			name, _, _ = strings.Cut(tok[2:], "=")
		}
		look := found.Flags().Lookup(name)
		if look == nil {
			look = found.InheritedFlags().Lookup(name)
		}
		if look == nil && short {
			look = found.Flags().ShorthandLookup(name)
			if look == nil {
				look = found.InheritedFlags().ShorthandLookup(name)
			}
		}
		if look == nil {
			return nil, fmt.Errorf("unknown flag %q for %q", tok, found.CommandPath())
		}
	}
	return found, nil
}

// checkExample checks every line of an Example: each segment must resolve and carry known flags,
// and at least one segment must resolve to cmd itself (Find returns the group for an unknown
// subcommand, without error).
func checkExample(root, cmd *cobra.Command, example string) error {
	own := false
	for _, line := range strings.Split(example, "\n") {
		for _, args := range exampleSegments(line) {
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
		{"pipe into the command", []string{"brake", "faults"}, "  echo '{}' | lighthouse brake faults", false},
		{"unknown subcommand under a group", []string{"forge", "issue", "view"}, "  lighthouse forge issue vieww 123", true},
		{"unknown flag", []string{"brake", "faults"}, "  lighthouse brake faults --nonexistent", true},
		{"unknown top command", []string{"brake", "faults"}, "  lighthouse nonexistent", true},
		{"typo in subcommand", []string{"brake", "faults"}, "  lighthouse brake faultz", true},
		{"example points at another command", []string{"brake", "faults"}, "  lighthouse config", true},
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
