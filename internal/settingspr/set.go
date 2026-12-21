package settingspr

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/flock"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/initcmd"
	"github.com/CorneeldH/lighthouse/internal/projectconfig"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// Deps is what Set and its sibling functions reach the world through.
type Deps struct {
	Forge  forge.Forge
	Run    workplace.Runner // nil means workplace.ExecRunner()
	Packs  fs.FS            // the packs of this binary; nil means pack.Files
	Now    func() time.Time // nil means time.Now
	Rand   func() string    // four hex digits for a branch name; nil means crypto/rand
	Status *StatusCache     // nil keeps no status
	// HostTOML is the host.toml of this machine; "" means hostconfig.Path().
	HostTOML string
	// UIOnly makes Set refuse (422, with the reason of the row) a key of lighthouse.toml the UI
	// shows read-only: serve sets it, the CLI does not, since it runs as the human.
	UIOnly bool

	initRun func(initcmd.Options) int // nil means initcmd.Run; a test replaces it
}

// Repo is one repository: its forge slug and its checkout on this machine ("" without one).
type Repo struct {
	Slug, Root string
}

// Error is a refusal with the HTTP code that says why: 404 unknown repository; 409 no checkout,
// a failed pack proof, a held lock or another round; 422 an invalid value or key; 502 a forge
// or push failure.
type Error struct {
	Code int
	Msg  string
}

func (e *Error) Error() string { return e.Msg }

func errorf(code int, format string, args ...any) *Error {
	return &Error{Code: code, Msg: fmt.Sprintf(format, args...)}
}

// withDefaults fills the nil fields of d.
func (d Deps) withDefaults() Deps {
	if d.Run == nil {
		d.Run = workplace.ExecRunner()
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Rand == nil {
		d.Rand = randHex
	}
	if d.HostTOML == "" {
		d.HostTOML = hostconfig.Path()
	}
	if d.initRun == nil {
		d.initRun = initcmd.Run
	}
	return d
}

func randHex() string {
	b := make([]byte, 2)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Set sets key of layer to value, or removes it with unset. For host.toml it writes the file of
// this machine directly, and needs no checkout. For lighthouse.toml and the stand it commits the
// change, with the output of `init --upgrade`, on the settings branch of repo, in its own
// worktree; with an open settings PR it brings origin/<default> in and pushes. A refusal is an
// *Error and leaves the branch and its worktree as they were. On success it returns what Read
// returns.
func Set(ctx context.Context, d Deps, repo Repo, layer Layer, key string, value any, unset bool) (Settings, error) {
	d = d.withDefaults()
	switch layer {
	case LayerHost:
		return setHostLayer(ctx, d, repo, key, value, unset)
	case LayerProject, LayerStand:
	default:
		return Settings{}, errorf(http.StatusUnprocessableEntity, "unknown layer %q", layer)
	}
	c, err := newChange(layer, key, value, unset, d.UIOnly)
	if err != nil {
		return Settings{}, err
	}
	if repo.Root == "" {
		return Settings{}, errorf(http.StatusConflict, "%s has no checkout on this machine", repo.Slug)
	}
	return setProject(ctx, d, repo, c)
}

// setHostLayer writes host.toml, only for a key the UI may edit.
func setHostLayer(ctx context.Context, d Deps, repo Repo, key string, value any, unset bool) (Settings, error) {
	kind, ok := hostInventory()[key]
	if !ok {
		kind = "unknown"
	}
	if _, editable, reason, _, _ := classify(LayerHost, key, kind); !editable {
		return Settings{}, errorf(http.StatusUnprocessableEntity, "%s: %s", key, reason)
	}
	err := SetHost(d.HostTOML, key, value, unset)
	switch {
	case err == nil:
		return Read(ctx, d, repo, false)
	case errors.Is(err, ErrBusy):
		return Settings{}, errorf(http.StatusConflict, "%v", err)
	case errors.Is(err, ErrInvalid):
		return Settings{}, errorf(http.StatusUnprocessableEntity, "%v", err)
	}
	return Settings{}, err
}

// change is one Set on lighthouse.toml: the key and its value as a TOML literal.
type change struct {
	layer Layer
	key   string
	lit   string // "" with unset
	unset bool
}

// newChange checks key and turns value into a TOML literal from the kind of key. The stand layer
// takes `level` or a component, named `components.<name>` or bare. With uiOnly a key the UI shows
// read-only is refused too.
func newChange(layer Layer, key string, value any, unset, uiOnly bool) (change, error) {
	if layer == LayerStand && key != "level" && !hasComponentPrefix(key) {
		key = "components." + key
	}
	kind, err := settableKind(layer, key, uiOnly)
	switch {
	case err != nil:
		return change{}, err
	case unset:
		return change{layer: layer, key: key, unset: true}, nil
	case value == nil:
		return change{}, errorf(http.StatusUnprocessableEntity, "%s: no value", key)
	}
	lit, err := tomlLiteral(kind, value)
	if err != nil {
		return change{}, errorf(http.StatusUnprocessableEntity, "%s: %v", key, err)
	}
	return change{layer: layer, key: key, lit: lit}, nil
}

// settableKind is the kind of a key Set may write in lighthouse.toml, or a 422: a key in a
// read-only owned table, a key without a kind, or a stand key that is not a stand. A key the UI
// shows read-only (a list, a command, the identity) is settable only without uiOnly: the CLI
// runs as the human, serve answers the UI.
func settableKind(layer Layer, key string, uiOnly bool) (string, error) {
	kind, editable, reason, _, _ := classify(LayerProject, key, config.KindOf(key))
	switch {
	case reason == reasonPRTable, uiOnly && !editable && kind != "unknown":
		return "", errorf(http.StatusUnprocessableEntity, "%s: %s", key, reason)
	case kind == "unknown":
		return "", errorf(http.StatusUnprocessableEntity, "%s: unknown key", key)
	case layer == LayerStand && kind != "choice":
		return "", errorf(http.StatusUnprocessableEntity, "%s: not a stand", key)
	}
	return kind, nil
}

func hasComponentPrefix(key string) bool {
	return strings.HasPrefix(key, "components.") && len(key) > len("components.")
}

// subject is the first line of the commit of c.
func (c change) subject() string {
	if c.unset {
		return "chore(settings): unset " + c.key
	}
	return "chore(settings): " + c.key + " = " + c.lit
}

// trailer records c on its commit, so the round can be replayed: `<layer> <key>=<literal>`, or
// `<layer> <key>` without `=` for an unset.
func (c change) trailer() string {
	if c.unset {
		return "Lighthouse-Setting: " + string(c.layer) + " " + c.key
	}
	return "Lighthouse-Setting: " + string(c.layer) + " " + c.key + "=" + c.lit
}

// setProject applies c on the settings round of repo, under the lock of the repository.
func setProject(ctx context.Context, d Deps, repo Repo, c change) (Settings, error) {
	loc, err := locate(repo.Root)
	if err != nil {
		return Settings{}, err
	}
	lock, err := lockRepo(loc)
	if err != nil {
		return Settings{}, err
	}
	defer func() { _ = flock.Release(lock) }()
	heads, err := d.Forge.PullHeads(ctx)
	if err != nil {
		return Settings{}, errorf(http.StatusBadGateway, "forge: %v", err)
	}
	r, err := openRound(ctx, d, loc, heads, true)
	if err != nil {
		return Settings{}, err
	}
	if err := r.apply(d, repo, c); err != nil {
		return Settings{}, errors.Join(err, r.restore())
	}
	d.Status.update(repo.Slug, func(cached *Cached) {
		cached.PR, cached.CheckedAt = r.prInfo(), d.Now()
	})
	return Read(ctx, d, repo, false)
}

// prInfo is the open PR of the round, nil without one.
func (r *round) prInfo() *PRInfo {
	if r.open == nil {
		return nil
	}
	return &PRInfo{Number: r.open.Number, State: r.open.State}
}

// apply runs the pack proof, writes c, runs init and commits; with an open PR it pushes too. A
// round behind origin/<default> catches up first (proof on the new base included): after a pack
// change on main, the old pack of the round says nothing about the binary.
func (r *round) apply(d Deps, repo Repo, c change) error {
	if err := r.prove(d, repo); err != nil {
		return err
	}
	if err := writeChange(r.loc.wt, c); err != nil {
		return err
	}
	if code, _, errOut := runInit(d, r.loc.wt); code != 0 {
		return errorf(http.StatusUnprocessableEntity, "%s: init --upgrade refused the change: %s", c.key, initError(errOut))
	}
	if err := r.commit(c); err != nil {
		return err
	}
	if r.open == nil {
		return nil
	}
	if err := r.catchUp(d, repo); err != nil {
		return err
	}
	return r.push()
}

// writeChange writes c into lighthouse.toml of the worktree, only when the new text passes the
// checks of config.Parse and of [controller].
func writeChange(wt string, c change) error {
	path := filepath.Join(wt, "lighthouse.toml")
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var next []byte
	if c.unset {
		next, err = projectconfig.UnsetKey(src, c.key)
	} else {
		next, err = projectconfig.SetKey(src, c.key, c.lit)
	}
	if err == nil {
		_, err = config.Parse(next, path)
	}
	if err == nil {
		err = repoconfig.ValidateController(path, next)
	}
	if err != nil {
		return errorf(http.StatusUnprocessableEntity, "%s: %v", c.key, err)
	}
	return os.WriteFile(path, next, st.Mode().Perm())
}
