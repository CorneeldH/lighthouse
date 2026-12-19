package forge

import (
	"errors"
	"testing"
)

func TestIssueNotFoundOnlyMatchesTheIssueField(t *testing.T) {
	nf := func(path ...any) graphqlError { return graphqlError{Type: "NOT_FOUND", Path: path} }
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"issue field", graphqlErrors{nf("repository", "issue")}, true},
		{"nested field", graphqlErrors{nf("repository", "issue", "timelineItems")}, false},
		{"repository", graphqlErrors{nf("repository")}, false},
		{"other type", graphqlErrors{{Type: "FORBIDDEN", Path: []any{"repository", "issue"}}}, false},
		{"mixed", graphqlErrors{nf("repository", "issue"), {Type: "FORBIDDEN"}}, false},
		{"not graphql", errors.New("boom"), false},
	}
	for _, c := range cases {
		if got := issueNotFound(c.err); got != c.want {
			t.Errorf("%s: issueNotFound = %v, want %v", c.name, got, c.want)
		}
	}
}
