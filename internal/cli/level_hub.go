package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/hubsync"
	"github.com/CorneeldH/lighthouse/internal/levelreport"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/store"
)

// lastSentLayout is how `lighthouse level` writes a machine's last send.
const lastSentLayout = "2006-01-02 15:04"

// levelCounts are the counts `lighthouse level` writes per log component: on the hub ([hub]
// without url, with machines) its own log plus what the other machines forwarded, else its own
// log alone (the zero value).
type levelCounts struct {
	report *hubsync.HubLevelReport // nil when this is no hub
	self   string                  // the hub's machine name in report
	notes  []string                // lines after the counts: an unreadable hub database, a refusal
}

// hubLevelCounts is readLevelCounts plus the notes that follow the counts: an unreadable hub
// database and a refusal of the hub.
func hubLevelCounts(ctx context.Context, root string, rep levelreport.LevelReport) (levelCounts, error) {
	hub, hubErr := hostconfig.LoadHub(hostconfig.Path())
	lc, hubNote, err := readLevelCounts(ctx, root, hub, rep)
	if err != nil {
		return levelCounts{}, err
	}
	lc.notes = slices.DeleteFunc([]string{hubNote, refusalNote(hub, hubErr)}, func(n string) bool { return n == "" })
	return lc, nil
}

// readLevelCounts reads, on the hub, the forwarded lines of the repo at root from the hub
// database, read-only: serve may hold it. Without a hub, without an installed report, or with a
// report counted from another moment than the installed one (--since) it is the zero value; a
// missing hub database is no forwarded line; one that cannot be read leaves the own counts and
// gives note, one line saying so.
func readLevelCounts(ctx context.Context, root string, hub hostconfig.Hub, rep levelreport.LevelReport) (lc levelCounts, note string, err error) {
	if !onHub(hub) || !rep.Installed || rep.CountedSince != rep.Since {
		return levelCounts{}, "", nil
	}
	repo, err := repoconfig.Load(root)
	if err != nil {
		return levelCounts{}, "", nil // a repo without a slug has no forwarded lines
	}
	hubRep, err := readHubLevel(ctx, hub, root, repo.Slug)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return levelCounts{}, "", nil
	case err != nil:
		return levelCounts{}, "hub: hub-database niet leesbaar, alleen de eigen telling: " + err.Error(), nil
	}
	return levelCounts{report: &hubRep, self: cmp.Or(hub.Machine, defaultHubName)}, "", nil
}

// onHub reports whether hub is the hub itself: no url to send to, and machines that send here.
func onHub(hub hostconfig.Hub) bool { return hub.URL == "" && len(hub.Machines) > 0 }

// readHubLevel is the hub level report of slug from the default database, opened read-only.
func readHubLevel(ctx context.Context, hub hostconfig.Hub, root, slug string) (hubsync.HubLevelReport, error) {
	path, err := store.DefaultPath()
	if err != nil {
		return hubsync.HubLevelReport{}, err
	}
	st, err := store.OpenReadOnly(ctx, path)
	if err != nil {
		return hubsync.HubLevelReport{}, err
	}
	defer func() { _ = st.Close() }()
	return hubLevelFunc(st.DB, hub, map[string]string{strings.ToLower(slug): root})(ctx, slug)
}

// total is the count of component over every machine; own is the count of this machine's log
// alone, used when there is no hub report.
func (lc levelCounts) total(component string, own int) int {
	if lc.report == nil {
		return own
	}
	n := 0
	for _, c := range lc.report.Counts[component] {
		n += c
	}
	return n
}

// machines is the line under the count of component: the hub first, then each other machine that
// counted it, by name, with its last send. "" when no other machine counted it.
func (lc levelCounts) machines(component string) string {
	if lc.report == nil {
		return ""
	}
	counts := lc.report.Counts[component]
	parts := []string{fmt.Sprintf("%s %d", lc.self, counts[lc.self])}
	for _, m := range lc.report.Machines {
		if m.Machine == lc.self || counts[m.Machine] == 0 {
			continue
		}
		part := fmt.Sprintf("%s %d", m.Machine, counts[m.Machine])
		if m.LastSent != nil {
			part += " (last sent " + m.LastSent.UTC().Format(lastSentLayout) + ")"
		}
		parts = append(parts, part)
	}
	if len(parts) == 1 {
		return ""
	}
	return "  " + strings.Join(parts, " · ")
}

// refusalNote is the line after the count on a work machine whose last send the hub refused; ""
// without one. A [hub] that does not load is a note of its own (hubConfigNote).
func refusalNote(hub hostconfig.Hub, hubErr error) string {
	if hubErr != nil {
		return hubConfigNote(hostconfig.Path(), hubErr)
	}
	if hub.URL == "" {
		return ""
	}
	dir, err := hubStateDir(os.Getenv)
	if err != nil {
		return ""
	}
	r, found, err := hubsync.State{Dir: dir}.Refused()
	if err != nil || !found {
		return ""
	}
	return fmt.Sprintf("hub weigert: %d %s (zie lighthouse hub send)", r.Status, r.Detail)
}
