package waitdate

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

type fakeForge struct {
	forge.Forge
	roles    map[string]string
	roleErr  error
	calls    map[string]int
	comments []protocol.Comment
}

func (f *fakeForge) Role(_ context.Context, user string) (string, error) {
	if f.calls == nil {
		f.calls = map[string]int{}
	}
	f.calls[user]++
	return f.roles[user], f.roleErr
}

func (f *fakeForge) Comments(_ context.Context, _ int) ([]protocol.Comment, error) {
	return f.comments, nil
}

func TestTrusted(t *testing.T) {
	f := &fakeForge{roles: map[string]string{
		"a": "admin", "m": "maintain", "w": "write", "r": "read", "t": "triage",
	}}
	tr := NewTrust(f)
	cases := map[string]bool{"a": true, "m": true, "w": true, "r": false, "t": false, "unknown": false, "": false}
	for login, want := range cases {
		got, err := tr.Trusted(context.Background(), login)
		if err != nil || got != want {
			t.Errorf("Trusted(%q) = %v, %v; want %v", login, got, err, want)
		}
	}
	if f.calls[""] != 0 {
		t.Error("empty login must not reach the forge")
	}
	for i := 0; i < 3; i++ {
		_, _ = tr.Trusted(context.Background(), "a")
	}
	if f.calls["a"] != 1 {
		t.Errorf("Role calls for a = %d, want 1", f.calls["a"])
	}
}

func TestTrustedRoleError(t *testing.T) {
	boom := errors.New("boom")
	tr := NewTrust(&fakeForge{roleErr: boom})
	if _, err := tr.Trusted(context.Background(), "x"); !errors.Is(err, boom) {
		t.Errorf("err = %v, want boom", err)
	}
}

func TestTrustedComments(t *testing.T) {
	f := &fakeForge{
		roles: map[string]string{"a": "admin", "w": "write", "r": "read"},
		comments: []protocol.Comment{
			{ID: 1, Author: "a"}, {ID: 2, Author: "r"}, {ID: 3, Author: ""}, {ID: 4, Author: "w"}, {ID: 5, Author: "ghost"},
		},
	}
	got, err := TrustedComments(context.Background(), f, 7, NewTrust(f))
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, c := range got {
		ids = append(ids, c.ID)
	}
	if !slices.Equal(ids, []int64{1, 4}) {
		t.Errorf("ids = %v, want [1 4]", ids)
	}
}

func TestTrustedCommentsRoleError(t *testing.T) {
	f := &fakeForge{roleErr: errors.New("boom"), comments: []protocol.Comment{{ID: 1, Author: "a"}}}
	if _, err := TrustedComments(context.Background(), f, 7, NewTrust(f)); err == nil {
		t.Error("want error")
	}
}
