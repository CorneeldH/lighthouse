package forgetest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The write routes below keep their state in the exported fields, so the next GET shows it.
// They refuse a field GitHub would not take, so a test cannot pass on a field GitHub ignores.

var (
	issueFields = []string{"title", "body", "labels", "milestone", "state", "assignees"}
	pullFields  = []string{"title", "body", "head", "base", "draft", "maintainer_can_modify"}
)

func (s *Server) decode(w http.ResponseWriter, r *http.Request, allowed []string) (map[string]any, bool) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"message": "Problems parsing JSON"})
		return nil, false
	}
	for k := range body {
		if !slices.Contains(allowed, k) {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"message": "Validation Failed: unknown field " + k})
			return nil, false
		}
	}
	return body, true
}

// nextNumber is the next free issue or pull request number. Caller holds s.mu.
func (s *Server) nextNumber() int {
	n := 0
	for k := range s.Issues {
		n = max(n, k)
	}
	for _, p := range s.Pulls {
		n = max(n, int(commentID(p["number"])))
	}
	return n + 1
}

// milestoneObject is the milestone with this number, as the issue shape embeds it. Caller holds s.mu.
func (s *Server) milestoneObject(v any) (any, bool) {
	if v == nil {
		return nil, true
	}
	num, ok := v.(float64)
	if !ok {
		return nil, false
	}
	for _, m := range s.Milestones {
		if fmt.Sprint(m["number"]) == strconv.Itoa(int(num)) {
			return m, true
		}
	}
	return nil, false
}

func labelObjects(names []string) []any {
	out := make([]any, 0, len(names))
	for _, n := range names {
		out = append(out, map[string]any{"name": n})
	}
	return out
}

// labelNames reads the label names of an issue in either shape a test may have written.
func labelNames(v any) []string {
	var out []string
	switch ls := v.(type) {
	case []any:
		for _, l := range ls {
			if m, ok := l.(map[string]any); ok {
				out = append(out, fmt.Sprint(m["name"]))
			}
		}
	case []map[string]any:
		for _, m := range ls {
			out = append(out, fmt.Sprint(m["name"]))
		}
	}
	return out
}

func (s *Server) createIssue(w http.ResponseWriter, r *http.Request) {
	body, ok := s.decode(w, r, issueFields)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ms, ok := s.milestoneObject(body["milestone"])
	if !ok {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"message": "Validation Failed: milestone does not exist"})
		return
	}
	var names []string
	if ls, ok := body["labels"].([]any); ok {
		for _, l := range ls {
			names = append(names, fmt.Sprint(l))
		}
	}
	n := s.nextNumber()
	if s.Issues == nil {
		s.Issues = map[int]map[string]any{}
	}
	repo := r.PathValue("owner") + "/" + r.PathValue("name")
	it := map[string]any{"number": n, "id": 9000 + n, "node_id": fmt.Sprintf("I_%d", n), "title": body["title"], "body": body["body"], "state": "open",
		"html_url": fmt.Sprintf("https://github.com/%s/issues/%d", repo, n), "labels": labelObjects(names),
		"milestone": ms, "created_at": time.Now().UTC().Format(time.RFC3339), "user": map[string]any{"login": s.Login}}
	s.Issues[n] = it
	writeJSON(w, http.StatusCreated, it)
}

// target is the issue or pull request with this number, whose issue-side fields (title,
// milestone, labels) PATCH and the label routes change. Caller holds s.mu.
func (s *Server) target(r *http.Request) map[string]any {
	n, err := strconv.Atoi(r.PathValue("number"))
	if err != nil {
		return nil
	}
	if it, ok := s.Issues[n]; ok {
		return it
	}
	for _, p := range s.Pulls {
		if p["number"] == n {
			return p
		}
	}
	return nil
}

func (s *Server) patchIssue(w http.ResponseWriter, r *http.Request) {
	body, ok := s.decode(w, r, issueFields)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	it := s.target(r)
	if it == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "Not Found"})
		return
	}
	for k, v := range body {
		if k == "milestone" {
			ms, ok := s.milestoneObject(v)
			if !ok {
				writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"message": "Validation Failed: milestone does not exist"})
				return
			}
			v = ms
		}
		it[k] = v
		// A pull request kept apart in Issues and Pulls shows the change on both sides.
		if pi := s.pullIndex(int(commentID(it["number"]))); pi >= 0 {
			s.Pulls[pi][k] = v
		}
	}
	writeJSON(w, http.StatusOK, it)
}

func (s *Server) addLabels(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Labels []string `json:"labels"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"message": "Problems parsing JSON"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	it := s.target(r)
	if it == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "Not Found"})
		return
	}
	names := labelNames(it["labels"])
	for _, l := range req.Labels {
		if !slices.Contains(names, l) {
			names = append(names, l)
		}
	}
	it["labels"] = labelObjects(names)
	writeJSON(w, http.StatusOK, it["labels"])
}

func (s *Server) removeLabel(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	it := s.target(r)
	if it == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "Not Found"})
		return
	}
	label := r.PathValue("label")
	names := labelNames(it["labels"])
	if !slices.Contains(names, label) {
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "Label does not exist"})
		return
	}
	names = slices.DeleteFunc(names, func(n string) bool { return n == label })
	it["labels"] = labelObjects(names)
	writeJSON(w, http.StatusOK, it["labels"])
}

// addBlockedBy takes issue_id as a number, the database id of the blocker, as GitHub does.
func (s *Server) addBlockedBy(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IssueID json.Number `json:"issue_id"`
	}
	n, err := strconv.Atoi(r.PathValue("number"))
	if err == nil {
		err = json.NewDecoder(r.Body).Decode(&req)
	}
	if err == nil {
		_, err = req.IssueID.Int64()
	}
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"message": "Validation Failed: issue_id must be an integer"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for num, it := range s.Issues {
		if fmt.Sprint(it["id"]) != req.IssueID.String() {
			continue
		}
		if s.BlockedBy == nil {
			s.BlockedBy = map[int][]map[string]any{}
		}
		state, _ := it["state"].(string)
		s.BlockedBy[n] = append(s.BlockedBy[n], map[string]any{"number": num, "state": state,
			"repository_url": "https://api.github.com/repos/" + r.PathValue("owner") + "/" + r.PathValue("name")})
		writeJSON(w, http.StatusCreated, it)
		return
	}
	writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"message": "Validation Failed: no issue with that id"})
}

// searchIssues serves Issues (pull requests included, which the client must drop) whose title
// or body holds the text of q after "is:issue", ignoring case.
func (s *Server) searchIssues(w http.ResponseWriter, r *http.Request) {
	_, text, _ := strings.Cut(r.URL.Query().Get("q"), "is:issue ")
	text = strings.ToLower(text)
	var nums []int
	for n := range s.Issues {
		nums = append(nums, n)
	}
	slices.Sort(nums)
	var out []any
	for _, n := range nums {
		it := s.Issues[n]
		hay := strings.ToLower(fmt.Sprint(it["title"], " ", it["body"]))
		if strings.Contains(hay, text) {
			out = append(out, it)
		}
	}
	s.pageAs(w, r, out, func(items []any) any {
		return map[string]any{"total_count": len(out), "items": items}
	})
}

// createPull refuses any field POST pulls does not take, milestone included. The pull request
// is also an issue, as on GitHub: Issues holds the same map under its number, so the issue
// routes change it and the issues list shows it with a pull_request key.
func (s *Server) createPull(w http.ResponseWriter, r *http.Request) {
	body, ok := s.decode(w, r, pullFields)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.nextNumber()
	repo := r.PathValue("owner") + "/" + r.PathValue("name")
	url := fmt.Sprintf("https://github.com/%s/pull/%d", repo, n)
	draft, _ := body["draft"].(bool)
	p := map[string]any{"number": n, "node_id": fmt.Sprintf("PR_%d", n), "title": body["title"], "body": body["body"],
		"state": "open", "draft": draft, "merged_at": nil, "html_url": url,
		"created_at": time.Now().UTC().Format(time.RFC3339), "user": map[string]any{"login": s.Login},
		"head": map[string]any{"ref": body["head"], "sha": fmt.Sprintf("sha-%d", n)}, "base": map[string]any{"ref": body["base"]},
		"labels": []any{}, "milestone": nil, "pull_request": map[string]any{"url": url}}
	s.Pulls = append(s.Pulls, p)
	if s.Issues == nil {
		s.Issues = map[int]map[string]any{}
	}
	s.Issues[n] = p
	writeJSON(w, http.StatusCreated, p)
}

// patchPull changes the title, body, state or base of a pull request, and of its issue side
// when Issues holds that apart.
func (s *Server) patchPull(w http.ResponseWriter, r *http.Request) {
	body, ok := s.decode(w, r, []string{"title", "body", "state", "base", "maintainer_can_modify"})
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	n, _ := strconv.Atoi(r.PathValue("number"))
	pi := s.pullIndex(n)
	if pi < 0 {
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "Not Found"})
		return
	}
	for k, v := range body {
		if k == "base" {
			v = map[string]any{"ref": v}
		}
		s.Pulls[pi][k] = v
		if it, ok := s.Issues[n]; ok && k != "base" {
			it[k] = v
		}
	}
	writeJSON(w, http.StatusOK, s.Pulls[pi])
}

func (s *Server) listMilestones(w http.ResponseWriter, r *http.Request) {
	state := r.URL.Query().Get("state")
	if state == "" {
		state = "open"
	}
	var out []any
	for _, m := range s.Milestones {
		if st, _ := m["state"].(string); state == "all" || st == state {
			out = append(out, s.withCounts(m))
		}
	}
	s.page(w, r, out)
}

// withCounts is milestone m with open_issues and closed_issues counted over the seeded issues,
// as GitHub does. Caller holds s.mu where the issues can change.
func (s *Server) withCounts(m map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = v
	}
	var open, closed int
	for _, it := range s.Issues {
		if im, _ := it["milestone"].(map[string]any); im == nil || fmt.Sprint(im["number"]) != fmt.Sprint(m["number"]) {
			continue
		}
		if it["state"] == "closed" {
			closed++
		} else {
			open++
		}
	}
	out["open_issues"], out["closed_issues"] = open, closed
	return out
}

func (s *Server) milestone(w http.ResponseWriter, r *http.Request) {
	for _, m := range s.Milestones {
		if fmt.Sprint(m["number"]) == r.PathValue("number") {
			writeJSON(w, http.StatusOK, s.withCounts(m))
			return
		}
	}
	writeJSON(w, http.StatusNotFound, map[string]any{"message": "Not Found"})
}

func (s *Server) createMilestone(w http.ResponseWriter, r *http.Request) {
	body, ok := s.decode(w, r, []string{"title", "description", "state", "due_on"})
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, m := range s.Milestones {
		if v, ok := m["number"].(int); ok {
			n = max(n, v)
		}
	}
	m := map[string]any{"number": n + 1, "title": body["title"], "state": "open", "description": body["description"]}
	s.Milestones = append(s.Milestones, m)
	writeJSON(w, http.StatusCreated, m)
}

func (s *Server) patchMilestone(w http.ResponseWriter, r *http.Request) {
	body, ok := s.decode(w, r, []string{"title", "description", "state", "due_on"})
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if st, set := body["state"]; set && st != "open" && st != "closed" {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"message": "Validation Failed: state is invalid"})
		return
	}
	for _, m := range s.Milestones {
		if fmt.Sprint(m["number"]) == r.PathValue("number") {
			for k, v := range body {
				m[k] = v
			}
			writeJSON(w, http.StatusOK, s.withCounts(m))
			return
		}
	}
	writeJSON(w, http.StatusNotFound, map[string]any{"message": "Not Found"})
}

func (s *Server) labels(w http.ResponseWriter, r *http.Request) {
	var out []any
	for _, n := range s.Labels {
		out = append(out, map[string]any{"name": n})
	}
	s.page(w, r, out)
}

var labelColor = regexp.MustCompile(`^[0-9a-fA-F]{6}$`)

// createLabel stores a label as GitHub does: the colour is six hex digits without a "#", and a
// name that exists (case-insensitive) answers 422 with errors[].code already_exists.
func (s *Server) createLabel(w http.ResponseWriter, r *http.Request) {
	body, ok := s.decode(w, r, []string{"name", "color", "description"})
	if !ok {
		return
	}
	name, _ := body["name"].(string)
	color, _ := body["color"].(string)
	if name == "" || (color != "" && !labelColor.MatchString(color)) {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"message": "Validation Failed",
			"errors": []any{map[string]any{"resource": "Label", "code": "invalid", "field": "color"}}})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, n := range s.Labels {
		if strings.EqualFold(n, name) {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"message": "Validation Failed",
				"errors": []any{map[string]any{"resource": "Label", "code": "already_exists", "field": "name"}}})
			return
		}
	}
	s.Labels = append(s.Labels, name)
	if s.LabelColors == nil {
		s.LabelColors = map[string]string{}
	}
	s.LabelColors[name] = color
	writeJSON(w, http.StatusCreated, map[string]any{"name": name, "color": color})
}

// deleteLabel removes a label from the repository and from every issue; an unknown name answers 404.
func (s *Server) deleteLabel(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("label")
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.Index(s.Labels, name)
	if i < 0 {
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "Not Found"})
		return
	}
	s.Labels = slices.Delete(s.Labels, i, i+1)
	delete(s.LabelColors, name)
	for _, it := range s.Issues {
		it["labels"] = labelObjects(slices.DeleteFunc(labelNames(it["labels"]), func(n string) bool { return n == name }))
	}
	w.WriteHeader(http.StatusNoContent)
}

// renameLabel renames a label in place, as GitHub does with new_name: the issues that carry it
// keep it under the new name. An unknown name answers 404, a taken new name 422 already_exists.
func (s *Server) renameLabel(w http.ResponseWriter, r *http.Request) {
	body, ok := s.decode(w, r, []string{"new_name", "color", "description"})
	if !ok {
		return
	}
	name := r.PathValue("label")
	to, _ := body["new_name"].(string)
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.Index(s.Labels, name)
	if i < 0 {
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "Not Found"})
		return
	}
	if to == "" {
		writeJSON(w, http.StatusOK, map[string]any{"name": name})
		return
	}
	for _, n := range s.Labels {
		if n != name && strings.EqualFold(n, to) {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"message": "Validation Failed",
				"errors": []any{map[string]any{"resource": "Label", "code": "already_exists", "field": "name"}}})
			return
		}
	}
	s.Labels[i] = to
	if c, ok := s.LabelColors[name]; ok {
		delete(s.LabelColors, name)
		s.LabelColors[to] = c
	}
	for _, it := range s.Issues {
		names := labelNames(it["labels"])
		if j := slices.Index(names, name); j >= 0 {
			names[j] = to
			it["labels"] = labelObjects(names)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"name": to})
}

// commit answers a sha in Commits with 200 and any other with 404.
func (s *Server) commit(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	known := slices.Contains(s.Commits, r.PathValue("sha"))
	s.mu.Unlock()
	if !known {
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "Not Found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sha": r.PathValue("sha")})
}

// SetCompare makes GET .../compare/{sha}...{branch} answer status; "invalid" answers 404, as
// GitHub does for a pair it cannot compare.
func (s *Server) SetCompare(sha, branch, status string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Compares == nil {
		s.Compares = map[string]string{}
	}
	if status != "invalid" {
		s.Compares[sha+"..."+branch] = status
	}
}

func (s *Server) compare(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	status, ok := s.Compares[r.PathValue("spec")]
	s.mu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "Not Found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": status})
}

var advisoryFields = []string{"summary", "description", "severity", "vulnerabilities"}

// createAdvisory answers a draft security advisory with a ghsa_id and an html_url. It refuses
// a body with an unknown field, or with an empty summary, description or severity, with 422.
// It does not check that the severity is one of the four levels.
func (s *Server) createAdvisory(w http.ResponseWriter, r *http.Request) {
	body, ok := s.decode(w, r, advisoryFields)
	if !ok {
		return
	}
	for _, k := range []string{"summary", "description", "severity"} {
		if v, _ := body[k].(string); v == "" {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"message": "Validation Failed: " + k + " is missing"})
			return
		}
	}
	repo := r.PathValue("owner") + "/" + r.PathValue("name")
	writeJSON(w, http.StatusCreated, map[string]any{"ghsa_id": "GHSA-abcd-efgh-ijkl", "html_url": "https://github.com/" + repo + "/security/advisories/GHSA-abcd-efgh-ijkl"})
}
