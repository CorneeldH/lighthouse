package initcmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"unicode"

	"github.com/BurntSushi/toml"

	"github.com/CorneeldH/lighthouse/internal/agentsview"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/prompt"
)

const defaultAgentsViewURL = "http://127.0.0.1:8080"

// offerAgentsview proposes the optional agentsview integration in host.toml, after offerHost.
// It never fails init for an unreachable agentsview, and --upgrade asks nothing.
func offerAgentsview(o Options, in *prompt.Reader) error {
	content, ok := undecidedHost(o)
	if !ok {
		return nil
	}
	if o.Upgrade {
		upgradeNote(o)
		return nil
	}
	if !reachable(o, o.AgentsViewURL) {
		unreachableNote(o)
		return nil
	}
	proposed, ok := mergedOrNote(o, content, o.AgentsViewURL)
	if !ok {
		return nil
	}
	_, _ = fmt.Fprint(o.Out, unified(content, proposed, hostLabel(o.HostTOML), hostLabel(o.HostTOML)))
	target, known := classifyAnswer(agentsViewAnswer(o, in), o.AgentsViewURL)
	if !known {
		_, _ = fmt.Fprintln(o.Err, "note: antwoord niet herkend; er is niets gewijzigd")
		return nil
	}
	return writeAgentsView(o, content, target)
}

// writeAgentsView writes the answer (target "" is a no) after the target is checked and merged.
func writeAgentsView(o Options, content []byte, target string) error {
	if target != "" && target != o.AgentsViewURL && !reachable(o, target) {
		unreachableNote(o)
		return nil
	}
	merged, ok := mergedOrNote(o, content, target)
	if !ok {
		return nil
	}
	if err := replaceFile(o.HostTOML, merged); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(o.Out, "Wrote %s.\n", hostLabel(o.HostTOML))
	return nil
}

// upgradeNote is the one line --upgrade gives when agentsview runs and host.toml has no decision.
func upgradeNote(o Options) {
	if !reachable(o, o.AgentsViewURL) {
		return
	}
	_, _ = fmt.Fprintf(o.Err, "note: agentsview bereikbaar op %s; zet in host.toml `[agentsview] url = %q` en `[dispatch] transcript_url = %q`\n",
		o.AgentsViewURL, o.AgentsViewURL, o.AgentsViewURL+agentsview.SessionPath)
}

// mergedOrNote merges the answer into content and checks the result is valid TOML; when the
// existing file has a shape the merge does not understand, it prints one note and reports false.
func mergedOrNote(o Options, content []byte, url string) ([]byte, bool) {
	merged := mergeAgentsView(content, url)
	err := checkMerge(content, merged)
	if err != nil {
		_, _ = fmt.Fprintf(o.Err, "note: %s is niet veilig aan te vullen (%v); er is niets gewijzigd\n", hostLabel(o.HostTOML), err)
		return nil, false
	}
	return merged, true
}

// undecidedHost returns the content of host.toml when it exists and has no [agentsview] table.
func undecidedHost(o Options) ([]byte, bool) {
	if o.HostTOML == "" {
		return nil, false
	}
	content, err := os.ReadFile(o.HostTOML)
	if err != nil {
		return nil, false
	}
	a, err := hostconfig.LoadAgentsView(o.HostTOML)
	if err != nil {
		_, _ = fmt.Fprintf(o.Err, "note: [agentsview] in %s wordt genegeerd en niets is voorgesteld: %v\n", hostLabel(o.HostTOML), err)
		return nil, false
	}
	return content, !a.Decided
}

func reachable(o Options, url string) bool {
	if o.ProbeAgentsView == nil {
		return false
	}
	ok, err := o.ProbeAgentsView(context.Background(), url)
	return ok && err == nil
}

func unreachableNote(o Options) {
	_, _ = fmt.Fprintf(o.Err, "note: agentsview is optioneel en nu niet bereikbaar; installeer het via %s\n", agentsview.InstallLink)
}

// agentsViewAnswer asks the one question; --yes counts as y.
func agentsViewAnswer(o Options, in *prompt.Reader) string {
	if o.Yes {
		return "y"
	}
	return in.Line(o.Out, "Koppel agentsview op "+o.AgentsViewURL+"? [y/N, of een andere URL] ")
}

// classifyAnswer returns the URL to link ("" for no: empty, n, nee) and whether the answer was
// understood at all; an unusable answer changes nothing.
func classifyAnswer(answer, def string) (target string, known bool) {
	switch strings.ToLower(answer) {
	case "y", "yes":
		return def, true
	case "", "n", "nee":
		return "", true
	}
	if !usableURL(answer) {
		return "", false
	}
	return strings.TrimRight(answer, "/"), true
}

func usableURL(s string) bool {
	if !strings.HasPrefix(s, "http://") && !strings.HasPrefix(s, "https://") {
		return false
	}
	return strings.IndexFunc(s, func(r rune) bool { return unicode.IsSpace(r) || r == '"' || r == '\\' || r == '{' }) < 0
}

// mergeAgentsView adds the [agentsview] table (url "" means enabled = false) and, with a url, the
// transcript_url under [dispatch], without rebuilding what the user wrote.
func mergeAgentsView(content []byte, url string) []byte {
	if url == "" {
		return appendTable(content, "[agentsview]\nenabled = false\n")
	}
	tmpl := fmt.Sprintf("transcript_url = %q\n", url+agentsview.SessionPath)
	out := appendTable(content, fmt.Sprintf("[agentsview]\nurl = %q\n", url))
	if at, has := dispatchSpot(content); at >= 0 && !has {
		return insertAt(out, at, tmpl)
	} else if at >= 0 {
		return out
	}
	return appendTable(out, "[dispatch]\n"+tmpl)
}

// appendTable appends a table after the content, separated by a blank line.
func appendTable(content []byte, table string) []byte {
	out := append([]byte{}, content...)
	if len(out) > 0 && !bytes.HasSuffix(out, []byte("\n")) {
		out = append(out, '\n')
	}
	if len(out) > 0 {
		out = append(out, '\n')
	}
	return append(out, table...)
}

func insertAt(content []byte, at int, text string) []byte {
	out := append([]byte{}, content[:at]...)
	out = append(out, text...)
	return append(out, content[at:]...)
}

// dispatchSpot returns the byte offset just after the [dispatch] header line (-1 without the
// table) and whether the table already has a transcript_url key.
func dispatchSpot(content []byte) (at int, has bool) {
	return tableSpot(content, "[dispatch]", "transcript_url")
}

// tableSpot returns the byte offset just after the header line of table (-1 without the table)
// and whether the table already has the key.
func tableSpot(content []byte, header, key string) (at int, has bool) {
	at, pos, inTable := -1, 0, false
	for _, line := range strings.SplitAfter(string(content), "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "["):
			inTable = withoutComment(trimmed) == header
			if inTable && at < 0 {
				at = pos + len(line)
			}
		case inTable && keyName(trimmed) == key:
			has = true
		}
		pos += len(line)
	}
	return at, has
}

func withoutComment(s string) string {
	before, _, _ := strings.Cut(s, "#")
	return strings.TrimSpace(before)
}

// keyName is the key of a `key = value` line, "" for anything else.
func keyName(line string) string {
	key, _, found := strings.Cut(line, "=")
	if !found {
		return ""
	}
	return strings.TrimSpace(key)
}

// checkMerge requires merged to be valid TOML that keeps every key and value of content and adds
// only the keys of the integration.
func checkMerge(content, merged []byte) error {
	var before, after map[string]any
	if _, err := toml.Decode(string(content), &before); err != nil {
		return err
	}
	if _, err := toml.Decode(string(merged), &after); err != nil {
		return err
	}
	if hasTopLevelDispatch(content) {
		return errors.New("dispatch.* keys at the top level")
	}
	old, now := map[string]any{}, map[string]any{}
	flatten("", before, old)
	flatten("", after, now)
	return sameApartFromNew(old, now)
}

func flatten(prefix string, m map[string]any, out map[string]any) {
	for k, v := range m {
		if sub, ok := v.(map[string]any); ok {
			flatten(prefix+k+".", sub, out)
			continue
		}
		out[prefix+k] = v
	}
}

// integrationKeys are the keys an offer may add to host.toml: agentsview, its transcript_url,
// every [otel_collector] key and the [telemetry] otel_dir that init proposes with it.
var integrationKeys = integrationKeySet()

func integrationKeySet() map[string]bool {
	keys := map[string]bool{"agentsview.url": true, "agentsview.enabled": true, "dispatch.transcript_url": true, "telemetry.otel_dir": true}
	for k := range hostconfig.OtelCollectorKeys() {
		keys[k] = true
	}
	return keys
}

func sameApartFromNew(old, now map[string]any) error {
	for k, v := range old {
		if got, ok := now[k]; !ok || !reflect.DeepEqual(got, v) {
			return fmt.Errorf("the merge would change %s", k)
		}
	}
	for k := range now {
		if _, ok := old[k]; !ok && !integrationKeys[k] {
			return fmt.Errorf("the merge would add %s", k)
		}
	}
	return nil
}

// hasTopLevelDispatch reports a dotted dispatch.* key before the first table header: a later
// [dispatch] table would be accepted by a lenient reader but is not valid TOML.
func hasTopLevelDispatch(content []byte) bool {
	for _, line := range strings.Split(string(content), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") {
			return false
		}
		if key := keyName(trimmed); key == "dispatch" || strings.HasPrefix(key, "dispatch.") {
			return true
		}
	}
	return false
}

// replaceFile writes content through a temporary file in the same directory and renames it over
// path, keeping the permissions of the old file.
func replaceFile(path string, content []byte) error {
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".host.toml-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(content); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), fi.Mode().Perm()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
