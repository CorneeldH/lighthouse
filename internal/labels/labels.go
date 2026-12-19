// Package labels creates the labels of the taxonomy file on the forge (GitHub or GitLab), or
// prints the commands that would.
//
// The taxonomy file is `[paths] labels` (default projectconfig.DefaultLabelsPath). Every Markdown
// table with a label column (`Label` or `Area`) and a colour column (`Color`, `Colour` or
// `Kleur`, case does not matter) counts. A label is between backticks, a colour is six hex
// characters, also between backticks. Lines that do not start with `|` are skipped, so an
// example row in an HTML comment does not count.
//
// Norms: never --force, a label that exists on the forge stays as it is (name compared without
// regard to case, a name is never changed); every forge outcome (no forge, no token, no rights,
// a failed create) returns nil and prints what could not be done as a
// `lighthouse forge label create` line, which works on both forges. A missing or empty taxonomy file or a broken
// config is an error whose text is already on errw.
package labels

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/projectconfig"
)

// Label is one row of the taxonomy: a name and an upper-case six-hex colour.
type Label struct{ Name, Color string }

var (
	colorRE = regexp.MustCompile("^`([0-9A-Fa-f]{6})`$")
	nameRE  = regexp.MustCompile("^`([^`]+)`$")

	nameHeaders  = []string{"label", "area"}
	colorHeaders = []string{"color", "colour", "kleur"}
)

func cells(line string) []string {
	parts := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
	for i, p := range parts {
		parts[i] = strings.TrimSpace(p)
	}
	return parts
}

func indexOf(lowered, headers []string) int {
	for _, h := range headers {
		for i, c := range lowered {
			if c == h {
				return i
			}
		}
	}
	return -1
}

// Row is one data row of a taxonomy table: its line number (0-based, in the text split on
// "\n"), the table it belongs to (0-based, document order), the cell indexes of the label and
// colour columns (indexes into the cells between the outer "|"; in strings.Split(line, "|")
// cell i is element i+1) and the parsed label.
type Row struct {
	Line, Table, NameCol, ColorCol int
	Label
}

// ParseRows returns the rows with a backticked name and a backticked colour of every table with
// a label column and a colour column, in document order. ParseTaxonomy is its label view.
func ParseRows(text string) []Row {
	var found []Row
	nameI, colorI := -1, -1
	inTable := false
	table := -1
	for ln, line := range strings.Split(text, "\n") {
		if !strings.HasPrefix(line, "|") {
			inTable = false
			continue
		}
		cs := cells(line)
		if !inTable {
			lowered := make([]string, len(cs))
			for i, c := range cs {
				lowered[i] = strings.ToLower(c)
			}
			n, c := indexOf(lowered, nameHeaders), indexOf(lowered, colorHeaders)
			if n >= 0 && c >= 0 {
				nameI, colorI, inTable = n, c, true
				table++
			}
			continue
		}
		if strings.Trim(strings.Join(cs, ""), "-: ") == "" {
			continue
		}
		if max(nameI, colorI) >= len(cs) {
			continue
		}
		name, color := nameRE.FindStringSubmatch(cs[nameI]), colorRE.FindStringSubmatch(cs[colorI])
		if name != nil && color != nil {
			found = append(found, Row{ln, table, nameI, colorI, Label{name[1], strings.ToUpper(color[1])}})
		}
	}
	return found
}

// ParseTaxonomy returns the labels of every table with a label column and a colour column,
// in document order; headers match case-insensitively and colours come back upper-case.
func ParseTaxonomy(text string) []Label {
	var found []Label
	for _, r := range ParseRows(text) {
		found = append(found, r.Label)
	}
	return found
}

// createArgs is the `lighthouse forge label create` command line of l, program name included.
func createArgs(l Label) []string {
	return []string{"lighthouse", "forge", "label", "create", l.Name, "--color", l.Color}
}

var safeRE = regexp.MustCompile(`^[A-Za-z0-9@%+=:,./_-]+$`)

// shellJoin quotes args the way Python's shlex.join does, so a line can be pasted.
func shellJoin(args []string) string {
	q := make([]string, len(args))
	for i, a := range args {
		if safeRE.MatchString(a) {
			q[i] = a
		} else {
			q[i] = "'" + strings.ReplaceAll(a, "'", `'"'"'`) + "'"
		}
	}
	return strings.Join(q, " ")
}

// syncError writes a labels ERROR line to errw and returns the same message as an error.
func syncError(errw io.Writer, format string, a ...any) error {
	msg := fmt.Sprintf(format, a...)
	_, _ = fmt.Fprintf(errw, "labels: ERROR — %s\n", msg)
	return errors.New(msg)
}

// wantedLabels reads the taxonomy file of the repository in root: the path comes from
// paths.labels when set. An empty taxonomy is an error.
func wantedLabels(root string, cfg *config.Config) ([]Label, error) {
	rel := projectconfig.DefaultLabelsPath
	if v, err := config.Lookup(cfg, "paths.labels"); err == nil {
		if s, ok := v.(string); ok {
			rel = s
		}
	}
	taxonomy := filepath.Join(root, rel)
	data, err := os.ReadFile(taxonomy)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %v", taxonomy, err)
	}
	wanted := ParseTaxonomy(string(data))
	if len(wanted) == 0 {
		return nil, fmt.Errorf("no labels found in %s", taxonomy)
	}
	for _, sl := range statusLabels(cfg) {
		if !slices.ContainsFunc(wanted, func(l Label) bool { return strings.EqualFold(l.Name, sl.Name) }) {
			wanted = append(wanted, sl)
		}
	}
	return wanted, nil
}

// statusLabelColor is the one colour of the status labels (label mode); it is not configurable.
const statusLabelColor = "5319e7"

// statusLabelKeys are the [labels] keys of the status labels.
var statusLabelKeys = []string{"labels.status_todo", "labels.status_in_progress", "labels.status_controller"}

// statusLabels are the three status labels in label mode (forge.status = "labels"), named as in
// [labels]; none in board mode.
func statusLabels(cfg *config.Config) []Label {
	if cfg.StatusMode != config.StatusModeLabels {
		return nil
	}
	var out []Label
	for _, key := range statusLabelKeys {
		if v, err := config.Lookup(cfg, key); err == nil {
			if name, ok := v.(string); ok && name != "" {
				out = append(out, Label{Name: name, Color: statusLabelColor})
			}
		}
	}
	return out
}

// unreadableReason says why the labels of the forge could not be read. listErr is the error of
// listing them, nil when no listing was tried.
func unreadableReason(repo string, listErr error) string {
	switch {
	case listErr != nil:
		return listErr.Error()
	case repo != "":
		return "no forge to open: is a token set?"
	}
	return "no forge.repo configured"
}

// missingLabels are the wanted labels the remote lacks (names compare case-insensitively); when
// the remote is unknown, all of them.
func missingLabels(wanted []Label, remote []string, remoteKnown bool) []Label {
	if !remoteKnown {
		return wanted
	}
	have := map[string]bool{}
	for _, n := range remote {
		have[strings.ToLower(n)] = true
	}
	var missing []Label
	for _, l := range wanted {
		if !have[strings.ToLower(l.Name)] {
			missing = append(missing, l)
		}
	}
	return missing
}

// createMissing creates each missing label on f when create is set, and returns the command
// lines of the labels that were not created.
func createMissing(missing []Label, create bool, f forge.Forge, out io.Writer) [][]string {
	var lines [][]string
	for _, l := range missing {
		if create {
			if err := f.CreateLabel(context.Background(), l.Name, l.Color); err == nil {
				_, _ = fmt.Fprintf(out, "labels: created %s\n", l.Name)
				continue
			}
		}
		lines = append(lines, createArgs(l))
	}
	return lines
}

// printCreateLines tells what could not be done and prints the commands that do it.
func printCreateLines(out io.Writer, lines [][]string, remoteKnown bool, repo, reason string) {
	if remoteKnown {
		_, _ = fmt.Fprintf(out, "labels: missing on %s; create them with:\n", repo)
	} else {
		target := repo
		if target == "" {
			target = "the repository"
		}
		_, _ = fmt.Fprintf(out, "labels: could not read the labels of %s (%s); create the missing ones with:\n", target, reason)
	}
	for _, args := range lines {
		_, _ = fmt.Fprintln(out, shellJoin(args))
	}
}

// Sync reads the taxonomy file of the repository in root and creates the missing labels on
// the forge f (create), or prints the `lighthouse forge label create` lines of the missing ones.
// A nil f means the forge cannot be opened (no token, no forge.repo): every label is then
// missing and printed. A returned error has already been written to errw.
func Sync(root string, create bool, f forge.Forge, out, errw io.Writer) error {
	cfg, err := config.Load(filepath.Join(root, "lighthouse.toml"))
	if err != nil {
		return syncError(errw, "%v", err)
	}
	wanted, err := wantedLabels(root, cfg)
	if err != nil {
		return syncError(errw, "%v", err)
	}

	repo := cfg.Repo // forge.repo
	var remote []string
	var listErr error
	remoteKnown := false
	if f != nil {
		remote, listErr = f.Labels(context.Background())
		remoteKnown = listErr == nil
	}
	missing := missingLabels(wanted, remote, remoteKnown)
	if len(missing) == 0 {
		_, _ = fmt.Fprintf(out, "labels: all %d present on %s\n", len(wanted), repo)
		return nil
	}

	lines := createMissing(missing, create && remoteKnown, f, out)
	if len(lines) == 0 {
		return nil
	}
	printCreateLines(out, lines, remoteKnown, repo, unreadableReason(repo, listErr))
	return nil
}
