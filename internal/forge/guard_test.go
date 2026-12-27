package forge

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/protocol"
)

const secretText = "SECRET-TEXT-9731"

// countingForge counts every write that reaches it; a method it does not override panics on the
// nil Forge, so a read that leaks through a refusal fails loudly.
type countingForge struct {
	Forge
	calls []string
}

func (c *countingForge) CreateComment(context.Context, int, string) (protocol.Comment, error) {
	c.calls = append(c.calls, "CreateComment")
	return protocol.Comment{}, nil
}
func (c *countingForge) CreateChangeComment(context.Context, int, string) (protocol.Comment, error) {
	c.calls = append(c.calls, "CreateChangeComment")
	return protocol.Comment{}, nil
}
func (c *countingForge) CreateIssue(context.Context, NewIssue) (Issue, error) {
	c.calls = append(c.calls, "CreateIssue")
	return Issue{}, nil
}
func (c *countingForge) CreateChange(context.Context, NewPR) (Change, error) {
	c.calls = append(c.calls, "CreateChange")
	return Change{}, nil
}
func (c *countingForge) CreatePR(context.Context, NewPR) (PR, error) {
	c.calls = append(c.calls, "CreatePR")
	return PR{}, nil
}
func (c *countingForge) CreateAdvisory(context.Context, NewAdvisory) (Advisory, error) {
	c.calls = append(c.calls, "CreateAdvisory")
	return Advisory{}, nil
}
func (c *countingForge) EditIssue(context.Context, int, IssueEdit) (Issue, error) {
	c.calls = append(c.calls, "EditIssue")
	return Issue{}, nil
}
func (c *countingForge) UpdateIssueBody(context.Context, int, string) error {
	c.calls = append(c.calls, "UpdateIssueBody")
	return nil
}
func (c *countingForge) UpdatePRBody(context.Context, int, string) error {
	c.calls = append(c.calls, "UpdatePRBody")
	return nil
}
func (c *countingForge) UpdatePRTitle(context.Context, int, string) error {
	c.calls = append(c.calls, "UpdatePRTitle")
	return nil
}
func (c *countingForge) CloseIssue(context.Context, int, string) error {
	c.calls = append(c.calls, "CloseIssue")
	return nil
}
func (c *countingForge) ReopenIssue(context.Context, int, string) error {
	c.calls = append(c.calls, "ReopenIssue")
	return nil
}
func (c *countingForge) ClosePR(context.Context, int, string) error {
	c.calls = append(c.calls, "ClosePR")
	return nil
}
func (c *countingForge) CreateMilestone(context.Context, string, string) (Milestone, error) {
	c.calls = append(c.calls, "CreateMilestone")
	return Milestone{}, nil
}
func (c *countingForge) EditMilestone(context.Context, int, *string, *string, *string) (Milestone, error) {
	c.calls = append(c.calls, "EditMilestone")
	return Milestone{}, nil
}
func (c *countingForge) CreateLabel(context.Context, string, string) error {
	c.calls = append(c.calls, "CreateLabel")
	return nil
}
func (c *countingForge) RenameLabel(context.Context, string, string) error {
	c.calls = append(c.calls, "RenameLabel")
	return nil
}
func (c *countingForge) API(context.Context, APIRequest) ([]byte, error) {
	c.calls = append(c.calls, "API")
	return nil, nil
}

// recordGuard records what it was asked and answers err.
type recordGuard struct {
	err    error
	gotCtx GuardCtx
	fields []GuardField
}

func (g *recordGuard) Check(_ context.Context, c GuardCtx, fs []GuardField) error {
	g.gotCtx, g.fields = c, fs
	return g.err
}

func refuseGuard() *recordGuard {
	return &recordGuard{err: &RefusedError{Detail: "body:1: token"}}
}

func sp(s string) *string { return &s }

// writeCases calls every guarded method with secretText in each text it sends.
var writeCases = []struct {
	method string
	call   func(Forge) error
}{
	{"CreateComment", func(f Forge) error { _, err := f.CreateComment(context.Background(), 1, secretText); return err }},
	{"CreateChangeComment", func(f Forge) error { _, err := f.CreateChangeComment(context.Background(), 1, secretText); return err }},
	{"CreateIssue", func(f Forge) error {
		_, err := f.CreateIssue(context.Background(), NewIssue{Title: secretText, Body: secretText, Labels: []string{secretText}, Milestone: secretText})
		return err
	}},
	{"CreateChange", func(f Forge) error {
		_, err := f.CreateChange(context.Background(), NewPR{Title: secretText, Body: secretText, Milestone: secretText})
		return err
	}},
	{"CreatePR", func(f Forge) error {
		_, err := f.CreatePR(context.Background(), NewPR{Title: secretText, Body: secretText, Milestone: secretText})
		return err
	}},
	{"CreateAdvisory", func(f Forge) error {
		_, err := f.CreateAdvisory(context.Background(), NewAdvisory{Title: secretText, Body: secretText})
		return err
	}},
	{"EditIssue", func(f Forge) error {
		_, err := f.EditIssue(context.Background(), 1, IssueEdit{Title: sp(secretText), Body: sp(secretText), AddLabels: []string{secretText}})
		return err
	}},
	{"UpdateIssueBody", func(f Forge) error { return f.UpdateIssueBody(context.Background(), 1, secretText) }},
	{"UpdatePRBody", func(f Forge) error { return f.UpdatePRBody(context.Background(), 1, secretText) }},
	{"UpdatePRTitle", func(f Forge) error { return f.UpdatePRTitle(context.Background(), 1, secretText) }},
	{"CloseIssue", func(f Forge) error { return f.CloseIssue(context.Background(), 1, secretText) }},
	{"ReopenIssue", func(f Forge) error { return f.ReopenIssue(context.Background(), 1, secretText) }},
	{"ClosePR", func(f Forge) error { return f.ClosePR(context.Background(), 1, secretText) }},
	{"CreateMilestone", func(f Forge) error {
		_, err := f.CreateMilestone(context.Background(), secretText, secretText)
		return err
	}},
	{"EditMilestone", func(f Forge) error {
		_, err := f.EditMilestone(context.Background(), 1, sp(secretText), sp(secretText), nil)
		return err
	}},
	{"CreateLabel", func(f Forge) error { return f.CreateLabel(context.Background(), secretText, "ffffff") }},
	{"RenameLabel", func(f Forge) error { return f.RenameLabel(context.Background(), "old", secretText) }},
	{"API", func(f Forge) error {
		_, err := f.API(context.Background(), APIRequest{Method: "POST", Path: "x", Fields: []APIField{{Name: "body", Value: secretText}}})
		return err
	}},
}

func TestGuarded_RefusesEveryTextWrite(t *testing.T) {
	for _, tc := range writeCases {
		t.Run(tc.method, func(t *testing.T) {
			inner := &countingForge{}
			err := tc.call(Guarded(inner, refuseGuard()))
			var re *RefusedError
			if !errors.As(err, &re) {
				t.Fatalf("error = %v, want *RefusedError", err)
			}
			if re.Method != tc.method {
				t.Errorf("Method = %q, want %q", re.Method, tc.method)
			}
			if len(inner.calls) != 0 {
				t.Errorf("inner calls = %v, want none", inner.calls)
			}
			if strings.Contains(err.Error(), secretText) {
				t.Errorf("Error() contains the text: %q", err.Error())
			}
		})
	}
}

func TestGuarded_AllowsWhenGuardAllows(t *testing.T) {
	for _, tc := range writeCases {
		t.Run(tc.method, func(t *testing.T) {
			inner := &countingForge{}
			if err := tc.call(Guarded(inner, &recordGuard{})); err != nil {
				t.Fatalf("error = %v, want nil", err)
			}
			if !slices.Equal(inner.calls, []string{tc.method}) {
				t.Errorf("inner calls = %v, want [%s]", inner.calls, tc.method)
			}
		})
	}
}

func TestGuarded_WrapsPlainGuardError(t *testing.T) {
	g := &recordGuard{err: errors.New("could not check")}
	err := Guarded(&countingForge{}, g).UpdatePRTitle(context.Background(), 1, "x")
	var re *RefusedError
	if !errors.As(err, &re) || re.Method != "UpdatePRTitle" || re.Detail != "could not check" {
		t.Errorf("error = %#v, want RefusedError UpdatePRTitle/could not check", err)
	}
}

func TestGuarded_NilGuardReturnsInner(t *testing.T) {
	inner := &countingForge{}
	if got := Guarded(inner, nil); got != Forge(inner) {
		t.Errorf("Guarded(inner, nil) = %T, want inner", got)
	}
}

func TestGuarded_TableCoversEveryForgeMethod(t *testing.T) {
	ft := reflect.TypeOf((*Forge)(nil)).Elem()
	seen := map[string]bool{}
	for _, name := range slices.Concat(guardedMethods, exemptMethods) {
		if seen[name] {
			t.Errorf("method %s is in the tables twice", name)
		}
		seen[name] = true
		if _, ok := ft.MethodByName(name); !ok {
			t.Errorf("table names %s, which Forge does not have", name)
		}
	}
	for i := 0; i < ft.NumMethod(); i++ {
		if name := ft.Method(i).Name; !seen[name] {
			t.Errorf("Forge method %s is in neither guardedMethods nor exemptMethods: choose", name)
		}
	}
	// Every guarded method has a refusal case above, which proves the override exists.
	for _, name := range guardedMethods {
		if !slices.ContainsFunc(writeCases, func(tc struct {
			method string
			call   func(Forge) error
		}) bool {
			return tc.method == name
		}) {
			t.Errorf("guarded method %s has no case in writeCases", name)
		}
	}
}

func TestGuarded_CloseIssueRefusedKeepsIssueOpen(t *testing.T) {
	inner := &countingForge{}
	err := Guarded(inner, refuseGuard()).CloseIssue(context.Background(), 5, secretText)
	if err == nil {
		t.Fatal("want a refusal")
	}
	if len(inner.calls) != 0 {
		t.Errorf("inner calls = %v: no comment and no state change may happen", inner.calls)
	}
}

func TestGuarded_EmptyCloseCommentIsNotChecked(t *testing.T) {
	g := &recordGuard{}
	inner := &countingForge{}
	if err := Guarded(inner, g).CloseIssue(context.Background(), 5, ""); err != nil {
		t.Fatal(err)
	}
	if len(g.fields) != 0 {
		t.Errorf("fields = %v, want none", g.fields)
	}
}

func TestGuarded_FieldsPerMethod(t *testing.T) {
	g := &recordGuard{}
	f := Guarded(&countingForge{}, g)
	_, _ = f.CreateIssue(context.Background(), NewIssue{Title: "t", Body: "b", Labels: []string{"l1", "l2"}, Milestone: "m"})
	want := []GuardField{{"title", "t"}, {"body", "b"}, {"label", "l1"}, {"label", "l2"}, {"milestone", "m"}}
	if !slices.Equal(g.fields, want) {
		t.Errorf("CreateIssue fields = %v, want %v", g.fields, want)
	}
	_, _ = f.EditIssue(context.Background(), 1, IssueEdit{Body: sp("b2")})
	if want := []GuardField{{"body", "b2"}}; !slices.Equal(g.fields, want) {
		t.Errorf("EditIssue fields = %v, want only the set body", g.fields)
	}
	_, _ = f.EditMilestone(context.Background(), 1, nil, sp("d"), sp("closed"))
	if want := []GuardField{{"description", "d"}}; !slices.Equal(g.fields, want) {
		t.Errorf("EditMilestone fields = %v, want only the description", g.fields)
	}
}

func TestGuarded_APIGetIsNotChecked(t *testing.T) {
	g := refuseGuard()
	inner := &countingForge{}
	if _, err := Guarded(inner, g).API(context.Background(), APIRequest{Method: "GET", Path: "x", Fields: []APIField{{Name: "q", Value: "v"}}}); err != nil {
		t.Fatalf("GET refused: %v", err)
	}
	if !slices.Equal(inner.calls, []string{"API"}) {
		t.Errorf("inner calls = %v", inner.calls)
	}
}

func TestGuarded_ProtocolFlag(t *testing.T) {
	g := &recordGuard{}
	f := Guarded(&countingForge{}, g)
	_, _ = f.CreateComment(context.Background(), 1, "plain remark")
	if g.gotCtx.Protocol {
		t.Error("plain comment flagged as protocol")
	}
	body := protocol.Robot + " Question\n\nbody"
	if _, ok := protocol.ParseHeader(body); !ok {
		t.Fatal("fixture is not a protocol header")
	}
	_, _ = f.CreateComment(context.Background(), 1, body)
	if !g.gotCtx.Protocol {
		t.Error("protocol comment not flagged")
	}
}

func TestWithGuardExempt_ReachesGuard(t *testing.T) {
	g := &recordGuard{}
	f := Guarded(&countingForge{}, g)
	ctx := WithGuardExempt(WithGuardExempt(context.Background(), "/wt/a"), "https://x/t", "/wt/b")
	_, _ = f.CreateComment(ctx, 1, "hi")
	if want := []string{"/wt/a", "https://x/t", "/wt/b"}; !slices.Equal(g.gotCtx.ExemptValues, want) {
		t.Errorf("ExemptValues = %v, want %v", g.gotCtx.ExemptValues, want)
	}
	_, _ = f.CreateComment(context.Background(), 1, "hi")
	if len(g.gotCtx.ExemptValues) != 0 {
		t.Errorf("ExemptValues without WithGuardExempt = %v, want none", g.gotCtx.ExemptValues)
	}
}

func TestGuarded_KeepsLabelEventer(t *testing.T) {
	gh := New("o/r", "t")
	if _, ok := Guarded(gh, &recordGuard{}).(LabelEventer); !ok {
		t.Error("Guarded(GitHub) lost LabelEventer")
	}
	if _, ok := Guarded(&countingForge{}, &recordGuard{}).(LabelEventer); ok {
		t.Error("Guarded invented a LabelEventer")
	}
}

func TestOpen_WrapsWhenGuardSet(t *testing.T) {
	plain, err := Open(Config{Repo: "o/r", Token: "t"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := plain.(*GitHub); !ok {
		t.Errorf("Open without Guard = %T, want *GitHub", plain)
	}
	for _, kind := range []string{"github", "gitlab"} {
		f, err := Open(Config{Kind: kind, Repo: "o/r", Token: "t", Guard: refuseGuard()})
		if err != nil {
			t.Fatal(err)
		}
		if err := f.UpdateIssueBody(context.Background(), 1, "x"); !errors.As(err, new(*RefusedError)) {
			t.Errorf("%s: UpdateIssueBody error = %v, want *RefusedError", kind, err)
		}
	}
}

func TestGuarded_APITypedFileIsRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "body.txt")
	if err := os.WriteFile(path, []byte(secretText), 0o600); err != nil {
		t.Fatal(err)
	}
	g := &recordGuard{}
	inner := &countingForge{}
	f := Guarded(inner, g)
	req := APIRequest{Method: "POST", Path: "x", Fields: []APIField{{Name: "body", Value: "@" + path, Typed: true}}}
	if _, err := f.API(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if want := []GuardField{{"api", secretText}}; !slices.Equal(g.fields, want) {
		t.Errorf("fields = %v, want the file contents", g.fields)
	}

	inner.calls = nil
	_, err := Guarded(inner, refuseGuard()).API(context.Background(), req)
	if !errors.As(err, new(*RefusedError)) || len(inner.calls) != 0 {
		t.Errorf("err = %v, inner calls = %v, want a refusal and no call", err, inner.calls)
	}
}

func TestGuarded_APIUnreadableFileRefuses(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope.txt")
	inner := &countingForge{}
	req := APIRequest{Method: "POST", Path: "x", Fields: []APIField{{Name: "body", Value: "@" + missing, Typed: true}}}
	_, err := Guarded(inner, &recordGuard{}).API(context.Background(), req)
	var re *RefusedError
	if !errors.As(err, &re) || len(inner.calls) != 0 {
		t.Fatalf("err = %v, inner calls = %v, want a refusal and no call", err, inner.calls)
	}
	if strings.Contains(err.Error(), missing) {
		t.Errorf("Error() names the path: %q", err.Error())
	}
}

func TestGuarded_TypedScalarsAreNotText(t *testing.T) {
	g := &recordGuard{}
	req := APIRequest{Method: "POST", Path: "x", Fields: []APIField{{Name: "n", Value: "5", Typed: true}, {Name: "b", Value: "true", Typed: true}}}
	if _, err := Guarded(&countingForge{}, g).API(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if len(g.fields) != 0 {
		t.Errorf("fields = %v, want none for scalars", g.fields)
	}
}

func names(fs []GuardField) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Name)
	}
	return out
}

func TestGuarded_FieldNamesPerMethod(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name string
		call func(Forge)
		want []string
	}{
		{"CreateChange", func(f Forge) { _, _ = f.CreateChange(ctx, NewPR{Title: "t", Body: "b", Milestone: "m"}) }, []string{"title", "body", "milestone"}},
		{"CreateChange no milestone", func(f Forge) { _, _ = f.CreateChange(ctx, NewPR{Title: "t", Body: "b"}) }, []string{"title", "body"}},
		{"CreatePR", func(f Forge) { _, _ = f.CreatePR(ctx, NewPR{Title: "t", Body: "b", Milestone: "m"}) }, []string{"title", "body", "milestone"}},
		{"CreateAdvisory", func(f Forge) { _, _ = f.CreateAdvisory(ctx, NewAdvisory{Title: "t", Body: "b", Severity: "high"}) }, []string{"title", "body"}},
		{"CloseIssue comment", func(f Forge) { _ = f.CloseIssue(ctx, 1, "c") }, []string{"comment"}},
		{"CloseIssue empty", func(f Forge) { _ = f.CloseIssue(ctx, 1, "") }, nil},
		{"ReopenIssue comment", func(f Forge) { _ = f.ReopenIssue(ctx, 1, "c") }, []string{"comment"}},
		{"ReopenIssue empty", func(f Forge) { _ = f.ReopenIssue(ctx, 1, "") }, nil},
		{"ClosePR comment", func(f Forge) { _ = f.ClosePR(ctx, 1, "c") }, []string{"comment"}},
		{"ClosePR empty", func(f Forge) { _ = f.ClosePR(ctx, 1, "") }, nil},
		{"CreateLabel", func(f Forge) { _ = f.CreateLabel(ctx, "n", "ffffff") }, []string{"label"}},
		{"RenameLabel", func(f Forge) { _ = f.RenameLabel(ctx, "old", "new") }, []string{"label"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &recordGuard{}
			tt.call(Guarded(&countingForge{}, g))
			if got := names(g.fields); !slices.Equal(got, tt.want) {
				t.Errorf("field names = %v, want %v", got, tt.want)
			}
		})
	}
}
