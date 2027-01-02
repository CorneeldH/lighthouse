// Package server builds the HTTP handler of lighthouse serve.
package server

import (
	"context"
	"io/fs"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/CorneeldH/lighthouse/internal/backlogjudge"
	"github.com/CorneeldH/lighthouse/internal/brakefaults"
	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/hubsync"
	"github.com/CorneeldH/lighthouse/internal/inboxact"
	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/usage"
	"github.com/CorneeldH/lighthouse/internal/version"
	"github.com/CorneeldH/lighthouse/internal/web"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

type usageOutput struct{ Body usage.Report }

type healthOutput struct {
	Body struct {
		Version  string `json:"version"`
		UICommit string `json:"ui_commit"` // last commit of web/ the embedded UI was built from; empty without a stamp
		UIStatus string `json:"ui_status"` // ok, stale, unknown or release
	}
}

// Deps are the sources the API reads from.
type Deps struct {
	UI     web.Info // the embedded UI's build commit and status, inspected once at start
	Report func(context.Context) usage.Report
	Forge  []overview.RepoSource // the repos of the forge endpoints, in the order shown
	// Overview is the strict forge overview the questions and returned endpoints read
	// (RepoCache.Strict in serve): never older data after a failed build.
	Overview  func(context.Context) (overview.Overview, error)
	Leftovers func(context.Context) ([]workplace.Leftover, error)
	// Cache holds the overview and the planning per repo that /api/priorities and /api/inbox
	// read and the milestone-rank endpoint patches. nil, or one without repos, answers those
	// two with 503 and leaves the rank endpoint out.
	Cache *RepoCache
	// PriorityForges is the forge per repo slug the milestone-rank endpoint writes to; nil
	// leaves that endpoint out.
	PriorityForges map[string]forge.Forge
	Runs           func(context.Context) ([]dispatch.RunView, []dispatch.DeferredView, []dispatch.WaitingView, error)
	RunsMeta       RunsMeta
	Node           http.Handler // the node-API under /api/node/; nil without [node] in host.toml
	// Telemetry serves the telemetry endpoints; nil leaves them out.
	Telemetry TelemetryReader
	// Levels serves the level endpoints; nil leaves them out.
	Levels LevelReader
	// Direction reads the direction of a repo; nil leaves /api/direction out.
	Direction DirectionReader
	// ScheduledFailures lists the unseen failed scheduled runs of the served repos; nil leaves
	// the scheduled endpoints out.
	ScheduledFailures func(context.Context) ([]runs.Failure, error)
	// MarkScheduledSeen marks the failures of schedule in repo through the ended_at through as
	// seen and returns the new list; ErrUnknownRepo or runs.ErrNotAFailure refuses the mark. nil
	// leaves the scheduled endpoints out.
	MarkScheduledSeen func(ctx context.Context, repo, schedule, through string) ([]runs.Failure, error)
	// BrakeFaults lists the visible brake fault periods; nil leaves the brake endpoints out.
	BrakeFaults func(context.Context) ([]brakefaults.Fault, error)
	// MarkBrakeFault marks fault id seen and returns the new list; brakefaults.ErrStillOpen or
	// brakefaults.ErrUnknown refuses the mark. nil leaves the brake endpoints out.
	MarkBrakeFault func(ctx context.Context, id int64) ([]brakefaults.Fault, error)
	// HubIngest serves POST /api/hub/ingest; nil leaves the route out.
	HubIngest http.Handler
	// HubLevel reads the level log counts of one repo slug, since derived by the closure; nil
	// leaves the endpoint out.
	HubLevel func(context.Context, string) (hubsync.HubLevelReport, error)
	// Settings serves the settings endpoints; nil leaves them out.
	Settings SettingsAPI
	// AnswerInbox answers the open question of an issue of repo (inboxact.Answer, with the role
	// checked again); an *inboxact.Refusal refuses it. nil, or a nil DoneInbox, leaves the inbox
	// action endpoints out.
	AnswerInbox func(ctx context.Context, repo string, req inboxact.AnswerRequest) (inboxact.Result, error)
	// DoneInbox reports an issue of repo done (inboxact.Done): questionID its open question, 0 its
	// needs_action label.
	DoneInbox func(ctx context.Context, repo string, nr int, questionID int64) (inboxact.Result, error)
	// AnswerRole is the role of the token checked at the start of serve, which /api/inbox
	// reports; nil leaves it out of the body (answering off).
	AnswerRole func(context.Context) InboxRole
	// Now is the clock /api/inbox takes today from, for a check_on wait date; nil is time.Now.
	Now func() time.Time
	// BacklogSuggestions reads the last backlog judgment of repo, filtered against the cached
	// planning; ErrUnknownRepo or ErrNoPlanning refuses it. nil, or a nil BacklogJudge, leaves the
	// backlog endpoints out.
	BacklogSuggestions func(ctx context.Context, repo string) (backlogjudge.Report, error)
	// BacklogJudge claims the judgment slot of repo and starts the judgment in the background;
	// backlogjudge.ErrBusy, ErrUnknownRepo or the database error of the claim refuses it.
	BacklogJudge func(ctx context.Context, repo string) error
}

// New returns the handler: the JSON API under /api/ and site as SPA elsewhere, behind the Host check.
func New(site fs.FS, d Deps) http.Handler {
	mux := http.NewServeMux()
	cfg := huma.DefaultConfig("lighthouse", version.String())
	cfg.OpenAPIPath = "/api/openapi"
	cfg.DocsPath = "/api/docs"
	cfg.SchemasPath = "/api/schemas"
	cfg.CreateHooks = nil // no "$schema" field in response bodies
	api := humago.New(mux, cfg)

	huma.Get(api, "/api/health", func(context.Context, *struct{}) (*healthOutput, error) {
		out := &healthOutput{}
		out.Body.Version = version.String()
		out.Body.UICommit = d.UI.Commit
		out.Body.UIStatus = string(d.UI.Status)
		return out, nil
	}, func(op *huma.Operation) { op.OperationID = "get-health" })

	huma.Get(api, "/api/usage", func(ctx context.Context, _ *struct{}) (*usageOutput, error) {
		return &usageOutput{Body: d.Report(ctx)}, nil
	}, func(op *huma.Operation) { op.OperationID = "get-usage" })

	registerForge(api, d.Overview)
	registerLatestComment(api, d.Forge)
	registerCleanup(api, d.Leftovers)
	registerRuns(api, d.Runs, d.RunsMeta)
	registerPriorities(api, d.Cache, d.Runs)
	registerInbox(api, d.Cache, d.AnswerRole, d.Now)
	if d.AnswerInbox != nil && d.DoneInbox != nil {
		registerInboxActions(api, inboxActions{answer: d.AnswerInbox, done: d.DoneInbox, cache: d.Cache})
	}
	if d.PriorityForges != nil && d.Cache != nil {
		registerMilestoneRanks(api, d.PriorityForges, d.Cache.PatchPlanning)
	}
	if d.Telemetry != nil {
		registerTelemetry(api, d.Telemetry)
	}
	if d.Levels != nil {
		registerLevels(api, d.Levels)
	}
	if d.Direction != nil {
		registerDirection(api, d.Direction)
	}
	if d.ScheduledFailures != nil && d.MarkScheduledSeen != nil {
		registerScheduled(api, d.ScheduledFailures, d.MarkScheduledSeen)
	}
	if d.BrakeFaults != nil && d.MarkBrakeFault != nil {
		registerBrake(api, d.BrakeFaults, d.MarkBrakeFault)
	}
	if d.Settings != nil {
		registerSettings(api, d.Settings)
	}
	registerBacklog(api, d.BacklogSuggestions, d.BacklogJudge)
	registerHub(api, d)

	if d.Node != nil {
		mux.Handle("/api/node/", d.Node)
	}
	mux.Handle("/api/", http.NotFoundHandler())
	mux.Handle("/", spa(site))
	return hostGuard(mux)
}
