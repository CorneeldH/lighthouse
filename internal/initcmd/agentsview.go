package initcmd

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/CorneeldH/lighthouse/internal/agentsview"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
)

const defaultAgentsViewURL = "http://127.0.0.1:8080"

// offerAgentsview proposes the optional agentsview integration in host.toml, after offerHost.
// It never fails init for an unreachable agentsview, and --upgrade asks nothing.
func offerAgentsview(o Options, in *bufio.Reader) error {
	content, ok := undecidedHost(o)
	if !ok {
		return nil
	}
	if o.Upgrade {
		if reachable(o, o.AgentsViewURL) {
			_, _ = fmt.Fprintf(o.Err, "note: agentsview bereikbaar op %s; stel de koppeling voor met lighthouse init\n", o.AgentsViewURL)
		}
		return nil
	}
	if !reachable(o, o.AgentsViewURL) {
		unreachableNote(o)
		return nil
	}
	_, _ = fmt.Fprint(o.Out, unified(content, mergeAgentsView(content, o.AgentsViewURL), hostLabel(o.HostTOML), hostLabel(o.HostTOML)))
	target, known := classifyAnswer(agentsViewAnswer(o, in), o.AgentsViewURL)
	if !known {
		_, _ = fmt.Fprintln(o.Err, "note: antwoord niet herkend; er is niets gewijzigd")
		return nil
	}
	if target != "" && target != o.AgentsViewURL && !reachable(o, target) {
		unreachableNote(o)
		return nil
	}
	if err := replaceFile(o.HostTOML, mergeAgentsView(content, target)); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(o.Out, "Wrote %s.\n", hostLabel(o.HostTOML))
	return nil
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
	if a, err := hostconfig.LoadAgentsView(o.HostTOML); a.Decided || err != nil {
		return nil, false
	}
	return content, true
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
func agentsViewAnswer(o Options, in *bufio.Reader) string {
	if o.Yes {
		return "y"
	}
	return askAgentsView(o.Out, in, o.AgentsViewURL)
}

// askAgentsView prints the question and returns the trimmed answer, case kept (a URL is case sensitive).
func askAgentsView(w io.Writer, in *bufio.Reader, url string) string {
	_, _ = fmt.Fprintf(w, "Koppel agentsview op %s? [y/N, of een andere URL] ", url)
	line, _ := in.ReadString('\n')
	_, _ = fmt.Fprintln(w)
	return strings.TrimSpace(line)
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
	at, pos, inDispatch := -1, 0, false
	for _, line := range strings.SplitAfter(string(content), "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "["):
			inDispatch = withoutComment(trimmed) == "[dispatch]"
			if inDispatch && at < 0 {
				at = pos + len(line)
			}
		case inDispatch && keyName(trimmed) == "transcript_url":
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

// replaceFile writes content through a temporary file in the same directory and renames it over
// path, keeping the permissions of the old file.
func replaceFile(path string, content []byte) error {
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
