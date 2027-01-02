package report

import (
	"context"
	"database/sql"
	"time"

	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

// Reader serves the telemetry reports of the UI from db, loading a fresh
// Dataset at now() for every call so rows written since the last call show.
// An unmigrated database (Dataset.Missing) is never an error: the lists are
// empty, the detail is not found and Coverage reports it.
type Reader struct {
	db  *sql.DB
	now func() time.Time
}

// NewReader returns a Reader of db; db is meant to be a read-only live
// connection (store.OpenReadOnlyLive).
func NewReader(db *sql.DB, now func() time.Time) *Reader {
	return &Reader{db: db, now: now}
}

func (r *Reader) load(ctx context.Context) (*Dataset, error) {
	return Load(ctx, r.db, r.now())
}

// Components aggregates the dataset under f; no blocks when tables are missing.
func (r *Reader) Components(ctx context.Context, f Filter) (ComponentsReport, error) {
	d, err := r.load(ctx)
	if err != nil {
		return ComponentsReport{}, err
	}
	if len(d.Missing) > 0 {
		return ComponentsReport{Blocks: []Block{}, Options: options(d)}, nil
	}
	rep := Components(d, f)
	if rep.Validation, err = validationStates(ctx, r.db, validationRepos(rep.Options.Repos, f)); err != nil {
		return ComponentsReport{}, err
	}
	return rep, nil
}

// Timeline builds the weekly timeline under f.
func (r *Reader) Timeline(ctx context.Context, f Filter) (TimelineReport, error) {
	d, err := r.load(ctx)
	if err != nil {
		return TimelineReport{}, err
	}
	return Timeline(ctx, d, r.db, f)
}

// Trajectories lists the trajectories under f.
func (r *Reader) Trajectories(ctx context.Context, f Filter) ([]ListRow, error) {
	d, err := r.load(ctx)
	if err != nil {
		return nil, err
	}
	return Trajectories(d, f), nil
}

// Detail reads trajectory id; false when there is none or the database lacks
// a table LoadDetail reads.
func (r *Reader) Detail(ctx context.Context, id int64) (Detail, bool, error) {
	missing, err := missingTables(ctx, r.db)
	if err != nil {
		return Detail{}, false, err
	}
	if len(missing) > 0 {
		return Detail{}, false, nil
	}
	return LoadDetail(ctx, r.db, id, r.now())
}

// Machines lists the machines that sent to this database; none when it has no hub_machines table.
func (r *Reader) Machines(ctx context.Context) ([]MachineSeen, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'hub_machines'`).Scan(&n)
	if err != nil || n == 0 {
		return []MachineSeen{}, err
	}
	return store.ListMachines(ctx, r.db)
}

// Coverage lists the gaps for repo ("" is every repo).
func (r *Reader) Coverage(ctx context.Context, repo string) (CoverageReport, error) {
	d, err := r.load(ctx)
	if err != nil {
		return CoverageReport{}, err
	}
	return Coverage(ctx, d, r.db, repo)
}

// Compare reads the parser/agentsview differences and the compared sessions of repo.
func (r *Reader) Compare(ctx context.Context, repo string) ([]telemetry.SourceDiff, int, *time.Time, error) {
	diffs, err := telemetry.ReadSourceDiffs(ctx, r.db, repo)
	if err != nil {
		return nil, 0, nil, err
	}
	sessions, first, err := telemetry.ReadCompared(ctx, r.db, repo)
	if err != nil {
		return nil, 0, nil, err
	}
	return diffs, sessions, first, nil
}
