package forgetest

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"
)

// Keys of an issue map that this file reads more than twice.
const (
	fieldLabels = "labels"
	fieldState  = "state"
)

// AddIssueLabels adds the label names to issue number, which must be in Issues, as the
// issue's own labels; a name it has already stays once.
func (s *Server) AddIssueLabels(number int, names ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	it, ok := s.Issues[number]
	if !ok {
		s.t.Errorf("forgetest: AddIssueLabels(%d): no such issue", number)
		return
	}
	have := labelNames(it[fieldLabels])
	for _, n := range names {
		if !slices.Contains(have, n) {
			have = append(have, n)
		}
	}
	it[fieldLabels] = labelObjects(have)
}

// setLabels serves PUT .../issues/{number}/labels: the whole label set of the issue is replaced
// by the names in the body, as GitHub does. A label the repo does not have is created (a default
// colour on real GitHub; the fake is stricter and keeps the label out of the repo's own list).
func (s *Server) setLabels(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Labels []string `json:"labels"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeMessage(w, http.StatusUnprocessableEntity, "Problems parsing JSON")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	it := s.target(r)
	if it == nil {
		writeMessage(w, http.StatusNotFound, "Not Found")
		return
	}
	it[fieldLabels] = labelObjects(req.Labels)
	it["updated_at"] = time.Now().UTC().Format(time.RFC3339)
	writeJSON(w, http.StatusOK, it[fieldLabels])
}

// labelIssues serves the LabelIssues query of label mode: the issues of Issues in the states of
// $states, those of a closed list updated at or after $since, in pages of 100. An issue without
// updated_at counts as updated at its closed_at, or now. Its closing pull requests are empty.
func (s *Server) labelIssues(vars map[string]any) any {
	states := map[string]bool{}
	list, _ := vars["states"].([]any)
	for _, v := range list {
		st, _ := v.(string)
		states[strings.ToUpper(st)] = true
	}
	var since time.Time
	if raw, ok := vars["since"].(string); ok {
		var err error
		if since, err = time.Parse(time.RFC3339, raw); err != nil {
			s.t.Errorf("forgetest: LabelIssues since %q is no RFC 3339 time", raw)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var nodes []map[string]any
	for _, n := range slices.Sorted(maps.Keys(s.Issues)) {
		it := s.Issues[n]
		if node := s.labelIssueNode(n, it); states[node["state"].(string)] && !issueUpdatedAt(it).Before(since) {
			nodes = append(nodes, node)
		}
	}
	issues := s.connection("LabelIssues", vars["after"], nodes, nil)
	return map[string]any{"repository": map[string]any{"issues": issues}}
}

// labelIssueNode is issue it, number n, as a node of the LabelIssues query. Caller holds s.mu.
func (s *Server) labelIssueNode(n int, it map[string]any) map[string]any {
	state, _ := it[fieldState].(string)
	if state == "" {
		state = "open"
	}
	return map[string]any{
		"number": n, "title": it["title"], "state": strings.ToUpper(state),
		"updatedAt": issueUpdatedAt(it).Format(time.RFC3339),
		fieldLabels: map[string]any{
			"pageInfo": map[string]any{"hasNextPage": false},
			"nodes":    labelObjects(labelNames(it[fieldLabels])),
		},
		"blockedBy": map[string]any{"totalCount": len(s.BlockedBy[n])},
		"closedByPullRequestsReferences": map[string]any{
			"pageInfo": map[string]any{"hasNextPage": false}, "nodes": []any{},
		},
	}
}

// issueUpdatedAt is the updated_at of an issue, else its closed_at, else now.
func issueUpdatedAt(it map[string]any) time.Time {
	for _, key := range []string{"updated_at", "closed_at"} {
		if raw, ok := it[key].(string); ok {
			if t, err := time.Parse(time.RFC3339, raw); err == nil {
				return t
			}
		}
	}
	return time.Now().UTC()
}
