package backlogjudge

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

const noDirectionError = "no direction documents: no judgment"

// ErrBusy means another judgment of the repo holds the slot.
var ErrBusy = errors.New("backlog judgment already running")

// Exec runs the judge on a prompt and returns its raw output; the caller injects it.
type Exec func(ctx context.Context, prompt string) ([]byte, error)

// Source is everything one judgment reads and runs with. Model is the name the caller also gives
// the judge spec, so the stored model and the judge that ran share one source.
type Source struct {
	Repo     string
	Forge    forge.Forge
	Root     string
	Paths    repoconfig.Paths
	Language string
	Model    string
	Exec     Exec
	Log      io.Writer
}

// Run takes the slot of src.Repo and runs one judgment; ErrBusy when the slot is held.
func Run(ctx context.Context, db *sql.DB, src Source, now func() time.Time) error {
	c, ok, err := TakeSlot(ctx, db, src.Repo, now())
	if err != nil {
		return err
	}
	if !ok {
		return ErrBusy
	}
	return RunClaimed(ctx, db, c, src, now)
}

// RunClaimed runs one judgment for a caller that took the slot itself, and always releases it.
// On a failure the previous judgment stays, the one-line error is the last error of the slot and
// goes to src.Log, and the error is returned.
func RunClaimed(ctx context.Context, db *sql.DB, c Claim, src Source, now func() time.Time) error {
	ctx, cancel := context.WithTimeout(ctx, StaleAfter)
	defer cancel()
	save, lastErr, err := judge(ctx, src, now)
	if err != nil {
		lastErr = oneLine(err)
		if src.Log != nil {
			// A failing log writer must not hide the judgment error.
			_, _ = fmt.Fprintf(src.Log, "%s\n", lastErr)
		}
		save = nil
	}
	if rerr := Release(ctx, db, c, now(), lastErr, save); rerr != nil {
		return errors.Join(err, rerr)
	}
	return err
}

// judge returns what to save and, when there is nothing to judge, the note for last_error.
func judge(ctx context.Context, src Source, now func() time.Time) (*Stored, string, error) {
	if src.Exec == nil {
		return nil, "", errors.New("backlog judgment: no judge configured")
	}
	in, err := Gather(ctx, src.Forge, src.Root, src.Paths, src.Language, src.Log)
	if err != nil {
		return nil, "", err
	}
	if len(in.Direction) == 0 {
		return nil, noDirectionError, nil
	}
	res := nonNil(Result{})
	if len(in.Issues) > 0 {
		if res, err = ask(ctx, src, in); err != nil {
			return nil, "", err
		}
	}
	payload, err := json.Marshal(res)
	if err != nil {
		return nil, "", fmt.Errorf("backlog judgment: %w", err)
	}
	return &Stored{Repo: src.Repo, GeneratedAt: stamp(now()), Model: src.Model, Payload: payload}, "", nil
}

func ask(ctx context.Context, src Source, in Input) (Result, error) {
	out, err := src.Exec(ctx, Prompt(in, nonce))
	if err != nil {
		return Result{}, fmt.Errorf("backlog judgment: %w", err)
	}
	return Decode(out, in)
}

func nonce() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Sprintf("backlog judgment: random nonce: %v", err))
	}
	return hex.EncodeToString(b)
}

// oneLine is the error on one line, as last_error and the log carry it.
func oneLine(err error) string {
	return strings.Join(strings.Fields(err.Error()), " ")
}
