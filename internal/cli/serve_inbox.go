package cli

import (
	"cmp"
	"context"
	"fmt"
	"path/filepath"
	"sync"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/inboxact"
	"github.com/CorneeldH/lighthouse/internal/issuestate"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/server"
)

// The answer roles and refusals of serve, in Dutch: a human reads them in the UI.
const (
	reasonRolePending = "de rol van de token wordt nog gecontroleerd"
	reasonNoRepos     = "geen repo uit [dispatch] repos om Vragen in te beantwoorden"
	reasonRoleUnread  = "de rol in %s is niet te lezen: %s"
	reasonRoleMissing = "%s mag in %s geen Vragen beantwoorden: die rol staat niet in [dispatch] answer_permissions"
	reasonNotServed   = "%s is geen repo van deze server"
)

// runStateFunc reads the state of the run of an issue (see dbRunState).
type runStateFunc func(ctx context.Context, repo string, nr int) (string, error)

// inboxActor is what serve needs to act on the inbox of one repo of [dispatch]: its opened forge,
// its lighthouse.toml and the answer_permissions of [dispatch].
type inboxActor struct {
	slug    string
	rf      repoForge
	cfgPath string
	allowed []string
}

// newInboxActor is the actor of repo r, opened as rf.
func newInboxActor(r repoconfig.Repo, rf repoForge, allowed []string) inboxActor {
	return inboxActor{slug: r.Slug, rf: rf, cfgPath: filepath.Join(r.Dir, "lighthouse.toml"), allowed: allowed}
}

// env is a fresh inboxact.Env of the repo: a new dispatch.Trust each time, so a role is read
// anew for every action and never kept between two.
func (a inboxActor) env(run runStateFunc) inboxact.Env {
	trust := dispatch.NewTrust(a.rf.Forge, a.allowed)
	return inboxact.Env{
		State: issuestate.Env{
			Config: func() (*config.Config, error) { return config.Load(a.cfgPath) },
			Forge:  func(context.Context) (forge.Forge, error) { return a.rf.Forge, nil },
			Run:    run,
		},
		Login:   func(context.Context) (string, error) { return a.rf.who() },
		Trusted: trust.Trusted,
	}
}

// inboxActs are the inbox actions of serve over the repos it acts on, in configuration order.
type inboxActs struct {
	order []string
	envs  map[string]func() inboxact.Env
}

// newInboxActs are the actions over actors, whose issue states read run.
func newInboxActs(actors []inboxActor, run runStateFunc) inboxActs {
	a := inboxActs{envs: make(map[string]func() inboxact.Env, len(actors))}
	for _, ac := range actors {
		a.order = append(a.order, ac.slug)
		a.envs[ac.slug] = func() inboxact.Env { return ac.env(run) }
	}
	return a
}

// env is a fresh env of repo, or a refusal for a repo serve does not act on.
func (a inboxActs) env(repo string) (inboxact.Env, error) {
	mk, ok := a.envs[repo]
	if !ok {
		return inboxact.Env{}, &inboxact.Refusal{Reason: fmt.Sprintf(reasonNotServed, repo)}
	}
	return mk(), nil
}

// answer is inboxact.Answer on repo.
func (a inboxActs) answer(ctx context.Context, repo string, req inboxact.AnswerRequest) (inboxact.Result, error) {
	env, err := a.env(repo)
	if err != nil {
		return inboxact.Result{}, err
	}
	return inboxact.Answer(ctx, env, req)
}

// done is inboxact.Done on repo.
func (a inboxActs) done(ctx context.Context, repo string, nr int, questionID int64) (inboxact.Result, error) {
	env, err := a.env(repo)
	if err != nil {
		return inboxact.Result{}, err
	}
	return inboxact.Done(ctx, env, nr, questionID)
}

// checkRoles is the answer role of serve: OK only when the token of every repo may answer, else
// the reason of the first repo, in order, whose role is missing or cannot be read.
func (a inboxActs) checkRoles(ctx context.Context) server.InboxRole {
	if len(a.order) == 0 {
		return server.InboxRole{Reason: reasonNoRepos}
	}
	var first string
	for _, slug := range a.order {
		login, ok, err := inboxact.Role(ctx, a.envs[slug]())
		switch {
		case err != nil:
			return server.InboxRole{Login: login, Reason: fmt.Sprintf(reasonRoleUnread, slug, oneLine(err))}
		case !ok:
			return server.InboxRole{Login: login, Reason: fmt.Sprintf(reasonRoleMissing, login, slug)}
		}
		first = cmp.Or(first, login)
	}
	return server.InboxRole{OK: true, Login: first}
}

// roleCheck holds the answer role serve checks once at its start; until the check is done it
// reports that it is still running. Every write checks the role again (inboxact).
type roleCheck struct {
	mu   sync.Mutex
	role server.InboxRole
}

func newRoleCheck() *roleCheck {
	return &roleCheck{role: server.InboxRole{Reason: reasonRolePending}}
}

// run checks the roles of a and keeps the outcome.
func (r *roleCheck) run(ctx context.Context, a inboxActs) {
	role := a.checkRoles(ctx)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.role = role
}

// get is the kept role.
func (r *roleCheck) get(context.Context) server.InboxRole {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.role
}
