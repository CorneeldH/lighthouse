package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/hubsync"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/store"
)

// lastSentLayout is how `lighthouse level` writes a machine's last send.
const lastSentLayout = "2006-01-02 15:04"

// levelCounts are the counts `lighthouse level` writes per log component: on the hub ([hub]
// without url, with machines) its own log plus what the other machines forwarded, else its own
// log alone.
type levelCounts struct {
	own    map[string]int
	report *hubsync.LevelReport // nil when this is no hub
	self   string               // the hub's machine name in report
}

// readLevelCounts counts the log of root and, on the hub, reads the forwarded lines of its repo
// from the hub database, read-only: serve may hold it. A missing hub database is no forwarded line.
func readLevelCounts(ctx context.Context, root string, hub hostconfig.Hub) (levelCounts, error) {
	_, own, err := ownLevelCounts(root)
	if err != nil {
		return levelCounts{}, err
	}
	lc := levelCounts{own: own}
	if hub.URL != "" || len(hub.Machines) == 0 {
		return lc, nil
	}
	repo, err := repoconfig.Load(root)
	if err != nil {
		return lc, nil // a repo without a slug has no forwarded lines
	}
	path, err := store.DefaultPath()
	if err != nil {
		return levelCounts{}, err
	}
	st, err := store.OpenReadOnly(ctx, path)
	if errors.Is(err, fs.ErrNotExist) {
		return lc, nil
	}
	if err != nil {
		return levelCounts{}, err
	}
	defer func() { _ = st.Close() }()
	rep, err := hubLevelFunc(st.DB, hub, map[string]string{strings.ToLower(repo.Slug): root})(ctx, repo.Slug)
	if err != nil {
		return levelCounts{}, err
	}
	return levelCounts{own: own, report: &rep, self: cmp.Or(hub.Machine, defaultHubName)}, nil
}

// total is the count of component over every machine.
func (lc levelCounts) total(component string) int {
	if lc.report == nil {
		return lc.own[component]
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
// without one. A [hub] that does not load is a note of its own.
func refusalNote(hub hostconfig.Hub, hubErr error) string {
	if hubErr != nil {
		return fmt.Sprintf("hub: cannot check host.toml: %v", hubErr)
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
