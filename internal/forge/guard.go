package forge

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/protocol"
)

// GuardField is one text a write sends. Name is the API-level field: "title", "body", "comment",
// "label", "milestone", "description" or "api".
type GuardField struct{ Name, Text string }

// GuardCtx describes the write a Guard judges. Protocol is true when the text is a protocol
// comment (a heading that starts with the robot). ExemptValues are exact values (a worktree path,
// a transcript URL) the caller rendered from fixed sources and the pattern check may skip, never
// the name check.
type GuardCtx struct {
	Method       string
	Protocol     bool
	ExemptValues []string
}

// Guard judges the text of a write before it leaves.
type Guard interface {
	// Check returns nil to allow; any error refuses the write and nothing reaches the forge.
	// The error becomes RefusedError.Detail, so an implementation must never put the text of a
	// field in an error.
	Check(ctx context.Context, c GuardCtx, fields []GuardField) error
}

// RefusedError is a write the Guard refused. Detail holds `field:line: kind` lines only; neither
// Detail nor Error carries the text of a field.
type RefusedError struct{ Method, Detail string }

func (e *RefusedError) Error() string {
	return "forge: " + e.Method + " refused by the sensitive-reference check: " + e.Detail
}

type guardExemptKey struct{}

// WithGuardExempt marks values as exempt from the pattern check of every guarded write made with
// the returned context. The decorator hands them to the Guard as GuardCtx.ExemptValues.
func WithGuardExempt(ctx context.Context, values ...string) context.Context {
	prev, _ := ctx.Value(guardExemptKey{}).([]string)
	all := append(append([]string(nil), prev...), values...)
	return context.WithValue(ctx, guardExemptKey{}, all)
}

// guardedMethods are the Forge methods that send text; each is overridden by guarded.
var guardedMethods = []string{
	"CreateComment", "CreateChangeComment",
	"CreateIssue", "CreateChange", "CreatePR", "CreateAdvisory",
	"EditIssue", "UpdateIssueBody", "UpdatePRBody", "UpdatePRTitle",
	"CloseIssue", "ReopenIssue", "ClosePR",
	"CreateMilestone", "EditMilestone", "CreateLabel", "RenameLabel", "API",
}

// exemptMethods are the Forge methods that send no free text: reads, and writes whose only input
// is a number, sha, branch or option name. A new Forge method must be put in one of the two lists.
var exemptMethods = []string{
	"Kind", "Login", "Role", "Issue", "OpenIssues", "ClosedInMilestone", "BlockedBy", "Blocking",
	"Planning", "PrioInputs", "Comments", "Acknowledge", "Acknowledgers", "MergePR", "RerunJob",
	"DeleteBranch", "Security", "EnableSecurity", "OpenPRs", "OpenPRsWithStatus", "MergedPRs",
	"ClosedIssues", "MilestonedIssues", "BranchPRs", "ListOpenPRs", "PullHeads", "IssueClosingHeads", "BoardItems",
	"BoardStatuses", "IssueItem", "AddToBoard", "SetStatus", "Visibility", "ListIssues",
	"SearchIssues", "Change", "ListChanges", "IssueChanges", "Closer", "Reopens", "ChangeComments",
	"Checks", "ChangeFiles", "ChangedPaths", "RefChecks", "JobLog", "JobRuns", "Milestones",
	"MilestoneByNumber", "Labels", "DeleteLabel", "CommitKnown", "BranchContains", "AddBlocker",
	"FindByMarker",
}

// Guarded returns inner with every text write checked by g first; inner itself when g is nil.
// A forge that also lists label events keeps doing so.
func Guarded(inner Forge, g Guard) Forge {
	if g == nil {
		return inner
	}
	w := &guarded{Forge: inner, g: g}
	if le, ok := inner.(LabelEventer); ok {
		return &guardedLabelEvents{guarded: w, LabelEventer: le}
	}
	return w
}

type guarded struct {
	Forge
	g Guard
}

// guardedLabelEvents keeps the LabelEventer of the inner forge visible through the decorator.
type guardedLabelEvents struct {
	*guarded
	LabelEventer
}

// SearchURL delegates to the inner forge; "" when it is no SearchLinker.
func (w *guarded) SearchURL() string {
	if l, ok := w.Forge.(SearchLinker); ok {
		return l.SearchURL()
	}
	return ""
}

func (w *guarded) check(ctx context.Context, method string, protocol bool, fields ...GuardField) error {
	exempt, _ := ctx.Value(guardExemptKey{}).([]string)
	err := w.g.Check(ctx, GuardCtx{Method: method, Protocol: protocol, ExemptValues: exempt}, fields)
	if err == nil {
		return nil
	}
	var re *RefusedError
	if errors.As(err, &re) {
		out := *re
		out.Method = method
		return &out
	}
	return &RefusedError{Method: method, Detail: err.Error()}
}

// commentField is the comment of a write; empty text gives no field.
func commentField(text string) []GuardField {
	if text == "" {
		return nil
	}
	return []GuardField{{"comment", text}}
}

func isProtocol(body string) bool {
	_, ok := protocol.ParseHeader(body)
	return ok
}

// titledFields is the title and body of a new issue or change, plus its labels and milestone.
func titledFields(title, body, milestone string, labels []string) []GuardField {
	fs := []GuardField{{"title", title}, {"body", body}}
	fs = append(fs, labelFields(labels)...)
	if milestone != "" {
		fs = append(fs, GuardField{"milestone", milestone})
	}
	return fs
}

func labelFields(labels []string) []GuardField {
	var fs []GuardField
	for _, l := range labels {
		fs = append(fs, GuardField{"label", l})
	}
	return fs
}

func optField(name string, v *string) []GuardField {
	if v == nil {
		return nil
	}
	return []GuardField{{name, *v}}
}

func (w *guarded) CreateComment(ctx context.Context, number int, body string) (protocol.Comment, error) {
	if err := w.check(ctx, "CreateComment", isProtocol(body), GuardField{"comment", body}); err != nil {
		return protocol.Comment{}, err
	}
	return w.Forge.CreateComment(ctx, number, body)
}

func (w *guarded) CreateChangeComment(ctx context.Context, number int, body string) (protocol.Comment, error) {
	if err := w.check(ctx, "CreateChangeComment", isProtocol(body), GuardField{"comment", body}); err != nil {
		return protocol.Comment{}, err
	}
	return w.Forge.CreateChangeComment(ctx, number, body)
}

func (w *guarded) CreateIssue(ctx context.Context, in NewIssue) (Issue, error) {
	if err := w.check(ctx, "CreateIssue", false, titledFields(in.Title, in.Body, in.Milestone, in.Labels)...); err != nil {
		return Issue{}, err
	}
	return w.Forge.CreateIssue(ctx, in)
}

func (w *guarded) CreateChange(ctx context.Context, in NewPR) (Change, error) {
	if err := w.check(ctx, "CreateChange", false, titledFields(in.Title, in.Body, in.Milestone, nil)...); err != nil {
		return Change{}, err
	}
	return w.Forge.CreateChange(ctx, in)
}

func (w *guarded) CreatePR(ctx context.Context, in NewPR) (PR, error) {
	if err := w.check(ctx, "CreatePR", false, titledFields(in.Title, in.Body, in.Milestone, nil)...); err != nil {
		return PR{}, err
	}
	return w.Forge.CreatePR(ctx, in)
}

func (w *guarded) CreateAdvisory(ctx context.Context, in NewAdvisory) (Advisory, error) {
	if err := w.check(ctx, "CreateAdvisory", false, titledFields(in.Title, in.Body, "", nil)...); err != nil {
		return Advisory{}, err
	}
	return w.Forge.CreateAdvisory(ctx, in)
}

func (w *guarded) EditIssue(ctx context.Context, number int, e IssueEdit) (Issue, error) {
	var fs []GuardField
	fs = append(fs, optField("title", e.Title)...)
	fs = append(fs, optField("body", e.Body)...)
	fs = append(fs, optField("milestone", e.Milestone)...)
	fs = append(fs, labelFields(e.AddLabels)...)
	if err := w.check(ctx, "EditIssue", false, fs...); err != nil {
		return Issue{}, err
	}
	return w.Forge.EditIssue(ctx, number, e)
}

func (w *guarded) UpdateIssueBody(ctx context.Context, number int, body string) error {
	if err := w.check(ctx, "UpdateIssueBody", false, GuardField{"body", body}); err != nil {
		return err
	}
	return w.Forge.UpdateIssueBody(ctx, number, body)
}

func (w *guarded) UpdatePRBody(ctx context.Context, number int, body string) error {
	if err := w.check(ctx, "UpdatePRBody", false, GuardField{"body", body}); err != nil {
		return err
	}
	return w.Forge.UpdatePRBody(ctx, number, body)
}

func (w *guarded) UpdatePRTitle(ctx context.Context, number int, title string) error {
	if err := w.check(ctx, "UpdatePRTitle", false, GuardField{"title", title}); err != nil {
		return err
	}
	return w.Forge.UpdatePRTitle(ctx, number, title)
}

func (w *guarded) CloseIssue(ctx context.Context, number int, comment string) error {
	if err := w.check(ctx, "CloseIssue", isProtocol(comment), commentField(comment)...); err != nil {
		return err
	}
	return w.Forge.CloseIssue(ctx, number, comment)
}

func (w *guarded) ReopenIssue(ctx context.Context, number int, comment string) error {
	if err := w.check(ctx, "ReopenIssue", isProtocol(comment), commentField(comment)...); err != nil {
		return err
	}
	return w.Forge.ReopenIssue(ctx, number, comment)
}

func (w *guarded) ClosePR(ctx context.Context, number int, comment string) error {
	if err := w.check(ctx, "ClosePR", isProtocol(comment), commentField(comment)...); err != nil {
		return err
	}
	return w.Forge.ClosePR(ctx, number, comment)
}

func (w *guarded) CreateMilestone(ctx context.Context, title, description string) (Milestone, error) {
	if err := w.check(ctx, "CreateMilestone", false, GuardField{"title", title}, GuardField{"description", description}); err != nil {
		return Milestone{}, err
	}
	return w.Forge.CreateMilestone(ctx, title, description)
}

func (w *guarded) EditMilestone(ctx context.Context, number int, title, description, state *string) (Milestone, error) {
	fs := append(optField("title", title), optField("description", description)...)
	if err := w.check(ctx, "EditMilestone", false, fs...); err != nil {
		return Milestone{}, err
	}
	return w.Forge.EditMilestone(ctx, number, title, description, state)
}

func (w *guarded) CreateLabel(ctx context.Context, name, color string) error {
	if err := w.check(ctx, "CreateLabel", false, GuardField{"label", name}); err != nil {
		return err
	}
	return w.Forge.CreateLabel(ctx, name, color)
}

func (w *guarded) RenameLabel(ctx context.Context, old, new string) error {
	if err := w.check(ctx, "RenameLabel", false, GuardField{"label", new}); err != nil {
		return err
	}
	return w.Forge.RenameLabel(ctx, old, new)
}

// API checks the text of every field of a request that has a body; a GET sends nothing to keep.
// A typed "@path" value is read like the request reads it, so the contents are checked; a file
// that cannot be read refuses the write.
func (w *guarded) API(ctx context.Context, r APIRequest) ([]byte, error) {
	if strings.ToUpper(r.Method) != http.MethodGet && len(r.Fields) > 0 {
		fs, err := apiFields(r.Fields)
		if err == nil {
			err = w.check(ctx, "API", false, fs...)
		}
		if err != nil {
			return nil, err
		}
	}
	return w.Forge.API(ctx, r)
}

// apiFields is the text each field sends. A failing read is a refusal that names the field, never
// its content or path.
func apiFields(fields []APIField) ([]GuardField, error) {
	var fs []GuardField
	for _, f := range fields {
		v, err := f.value()
		if err != nil {
			return nil, &RefusedError{Method: "API", Detail: "api: field " + f.Name + " could not be read"}
		}
		if text, ok := v.(string); ok {
			fs = append(fs, GuardField{"api", text})
		}
	}
	return fs, nil
}
