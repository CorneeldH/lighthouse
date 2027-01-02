// Package hostconfig locates host.toml, the per-host settings file outside the repository.
package hostconfig

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/BurntSushi/toml"

	"github.com/CorneeldH/lighthouse/internal/otelcollector"
)

// HomeRel is the default location of host.toml, relative to the home directory.
const HomeRel = ".config/lighthouse/host.toml"

// Path returns $LIGHTHOUSE_HOST_TOML, else ~/HomeRel, and "" without a home directory.
func Path() string {
	if p := os.Getenv("LIGHTHOUSE_HOST_TOML"); p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, filepath.FromSlash(HomeRel))
}

// Workplace adapters a host.toml [dispatch] workplace key can choose.
const (
	WorkplaceKennForge = "kenn-forge"
	WorkplaceLocal     = "local"
)

// Dispatch holds the [dispatch] settings of host.toml that lighthouse tick reads.
type Dispatch struct {
	Repos             []string // absolute paths of the repositories the tick serves
	Slots             int      // maximum concurrent runs
	MaxSoftware       int      // maximum concurrent software runs
	MinMemAvailableGB int      // free memory below which no run starts
	ReservePerRunGB   int      // memory reserved per running run
	MemoryMaxGB       int      // memory limit of the unit of a run, in GiB; 0 passes none
	MaxMemPressurePct float64  // PSI memory "full" avg60 percentage above which no run starts; 0 is off
	MaxCPUPressurePct float64  // PSI cpu "some" avg60 percentage above which no run starts; 0 is off
	Night             string   // night window as "HH:MM-HH:MM"
	MaxRuntime        time.Duration
	MaxWait           time.Duration
	FaultAlertAfter   time.Duration // how long a brake fault stays closed before it is reported
	AnswerPermissions []string      // forge permissions allowed to answer a run
	TranscriptURL     string        // template with {session} for the transcript link of a return; "" is off
	Workplace         string        // workplace adapter: WorkplaceKennForge or WorkplaceLocal
	Forge             DispatchForge
	Profiles          map[string]Profile
	Nodes             map[string]Node           // [dispatch.nodes.<name>]; nil without nodes
	WorkflowPush      *WorkflowPush             // [dispatch.workflow_push]; nil switches the route off
	QuestionJudge     *QuestionJudge            // [dispatch.question_judge]; nil without the table
	Judges            map[string]*QuestionJudge // [dispatch.judges.<point>]; nil without tables
}

// judgePoints are the decision points whose agent decider is a judge, so [dispatch.judges.<point>]
// may exist for them. A test in internal/cli keeps it equal to the points of decision that run a judge.
var judgePoints = []string{"question", "resume", "adopt", "permission", "design", "ci-rerun"}

// JudgePoints returns a copy of judgePoints.
func JudgePoints() []string { return slices.Clone(judgePoints) }

// JudgeOf is the judge of a decision point: its own [dispatch.judges.<point>] table, else the
// shared [dispatch.question_judge], else nil.
func (d Dispatch) JudgeOf(point string) *QuestionJudge {
	if j := d.Judges[point]; j != nil {
		return j
	}
	return d.QuestionJudge
}

// QuestionJudge is [dispatch.question_judge]: how the judge of the question decision point runs.
// Settings is the path of a Claude settings file (a leading ~ expanded), Env the names of the
// environment variables the judge may see. Both are optional.
type QuestionJudge struct {
	Settings string
	Env      []string
}

// Review modes of [dispatch.workflow_push] review.
const (
	ReviewShadow  = "shadow"
	ReviewEnforce = "enforce"
)

// DefaultPushTimeout is [dispatch.workflow_push] timeout when host.toml sets none.
const DefaultPushTimeout = 30 * time.Minute

// MinPushTimeout is the smallest [dispatch.workflow_push] timeout: the pusher keeps a post window
// and a margin before it (pusher.workDeadline), and needs time left for the floor and the review.
const MinPushTimeout = 10 * time.Minute

// WorkflowPush is [dispatch.workflow_push]: the tokens and the reviewers of the workflow pusher.
// TokenFile, the TokenFiles and the Binds of a reviewer have a leading ~ expanded.
type WorkflowPush struct {
	TokenFile string
	// TokenFiles is [dispatch.workflow_push.token_files]: the token file per repo owner, keyed by
	// the owner in lower case; an owner without an entry uses TokenFile. Nil without the table.
	TokenFiles map[string]string
	Review     string // ReviewShadow or ReviewEnforce
	Timeout    time.Duration
	Reviewers  []Reviewer
	Intent     *Reviewer // [dispatch.workflow_push.intent]: the intent check; Topic empty, nil without the table
}

// TokenFileFor is the token file for the repo slug owner/name: the entry of its owner in
// TokenFiles, compared without case as the forge does, or TokenFile.
func (w *WorkflowPush) TokenFileFor(slug string) string {
	owner, _, _ := strings.Cut(slug, "/")
	for o, file := range w.TokenFiles {
		if owner != "" && strings.EqualFold(o, owner) {
			return file
		}
	}
	return w.TokenFile
}

// AllTokenFiles is TokenFile followed by the TokenFiles sorted by owner: every token file no
// reviewer may reach.
func (w *WorkflowPush) AllTokenFiles() []string {
	owners := slices.Sorted(maps.Keys(w.TokenFiles))
	files := []string{w.TokenFile}
	for _, o := range owners {
		files = append(files, w.TokenFiles[o])
	}
	return files
}

// Reviewer is one [[dispatch.workflow_push.reviewers]] entry. Command holds the placeholder
// {out} (the path of the output file) and "-" for stdin. Env lists names of environment
// variables the reviewer inherits, never a workflow token.
type Reviewer struct {
	Topic   string // supply-chain, secrets or injection
	Command []string
	Binds   []string
	Env     []string
}

// Node is a kenn-forge node under [dispatch.nodes.<name>]: the node's id on the fleet hub and
// the number of concurrent runs it takes. The node of [dispatch.forge] itself is "self", the
// empty node id, and is not listed here.
type Node struct {
	NodeID         string
	Slots          int
	ServeURL       string // base URL of lighthouse serve on the node
	ServeTokenFile string // absolute path of the bearer token file for ServeURL
}

// SelfNode is the reserved name of the node of [dispatch.forge].
const SelfNode = "self"

// DispatchForge locates the forge and its token. URL is where lighthouse talks to the forge
// API; WebURL is where a browser opens the forge dashboard, for instance a tailscale serve
// address, and is empty when unset. UnitPrefix is the systemd unit-name prefix of the
// kenn-forge adapter, including the trailing dash; it has no default, and the adapter fails
// when it is empty.
type DispatchForge struct {
	URL        string
	WebURL     string
	TokenFile  string
	UnitPrefix string
}

// LinkURL returns the forge address for a link in the browser: WebURL, else URL.
func (f DispatchForge) LinkURL() string {
	if f.WebURL != "" {
		return f.WebURL
	}
	return f.URL
}

// Profile is a run profile under [dispatch.profiles.<name>].
type Profile struct {
	TargetKey string `toml:"target_key"`
	MCPConfig string `toml:"mcp_config"`
	Node      string `toml:"node"` // name of a [dispatch.nodes] entry; "" is self
	// PermissionMode is "" (the default, also written "auto") or PermissionBypass.
	PermissionMode string `toml:"permission_mode"`
	// ScratchTmpdir says that the target takes CLAUDE_CODE_TMPDIR in the carrier env and that the
	// scratchpad directory is writable for the run at the same path. The default is false: a target
	// may refuse a carrier with an env key it does not know.
	ScratchTmpdir bool `toml:"scratch_tmpdir"`
	// Model and Effort are the --model and --effort of every run on the profile; "" passes none.
	// Model is an alias of Claude Code or a full model id, Effort one of its effort levels.
	Model  string `toml:"model"`
	Effort string `toml:"effort"`
}

// modelPattern accepts an alias or model id, such as sonnet, claude-sonnet-5-6 or opus[1m]. It
// never starts with "-": claude would read that as a flag.
var modelPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@-]*(\[[0-9]+[km]\])?$`)

// effortLevels are the values of claude --effort.
var effortLevels = []string{"low", "medium", "high", "xhigh", "max"}

// checkModel refuses a model or effort claude would not take, and either one on a node, where the
// run does not get them.
func (p Profile) checkModel(name string) error {
	if p.Model != "" && !modelPattern.MatchString(p.Model) {
		return fmt.Errorf("dispatch.profiles.%s.model: %q is not a model alias or id", name, p.Model)
	}
	if p.Effort != "" && !slices.Contains(effortLevels, p.Effort) {
		return fmt.Errorf("dispatch.profiles.%s.effort: %q is not one of %s", name, p.Effort, strings.Join(effortLevels, ", "))
	}
	if p.Node == "" {
		return nil
	}
	for _, kv := range [][2]string{{"model", p.Model}, {"effort", p.Effort}} {
		if kv[1] != "" {
			return fmt.Errorf("dispatch.profiles.%s.%s: a run on a node does not get it; leave it out", name, kv[0])
		}
	}
	return nil
}

// PermissionBypass is the permission_mode that lets a run skip permission prompts.
const PermissionBypass = "bypassPermissions"

// NodeID returns the node_id of the node of profile, "" for self or an unknown profile.
func (d Dispatch) NodeID(profile string) string {
	p, ok := d.Profiles[profile]
	if !ok || p.Node == "" {
		return ""
	}
	return d.Nodes[p.Node].NodeID
}

// NodeName returns the name of the node with nodeID: "self" for "", and nodeID itself when
// no node has that id.
func (d Dispatch) NodeName(nodeID string) string {
	if nodeID == "" {
		return SelfNode
	}
	for name, n := range d.Nodes {
		if n.NodeID == nodeID {
			return name
		}
	}
	return nodeID
}

// DefaultDispatch returns the built-in settings of spec section 2.
func DefaultDispatch() Dispatch {
	d := Dispatch{
		Slots:             4,
		MaxSoftware:       2,
		MinMemAvailableGB: 8,
		ReservePerRunGB:   3,
		MaxMemPressurePct: 5.0,
		MaxCPUPressurePct: 25.0,
		Night:             "21:00-08:00",
		MaxRuntime:        8 * time.Hour,
		MaxWait:           time.Hour,
		FaultAlertAfter:   30 * time.Minute,
		AnswerPermissions: []string{"admin", "maintain"},
		Workplace:         WorkplaceKennForge,
		Forge:             DispatchForge{URL: "http://127.0.0.1:8091"},
	}
	if home, err := os.UserHomeDir(); err == nil {
		d.Forge.TokenFile = filepath.Join(home, ".kenn", "forge", "auth_token")
	}
	return d
}

// rawDispatch is the [dispatch] table of host.toml as decoded: a pointer marks a key that may be
// absent, so absence keeps the default.
type rawDispatch struct {
	Repos             []string `toml:"repos"`
	Slots             *int     `toml:"slots"`
	MaxSoftware       *int     `toml:"max_software"`
	MinMemAvailableGB *int     `toml:"min_mem_available_gb"`
	ReservePerRunGB   *int     `toml:"reserve_per_run_gb"`
	MemoryMaxGB       *int     `toml:"memory_max_gb"`
	MaxMemPressurePct *float64 `toml:"max_mem_pressure_pct"`
	MaxCPUPressurePct *float64 `toml:"max_cpu_pressure_pct"`
	Night             *string  `toml:"night"`
	MaxRuntime        *string  `toml:"max_runtime"`
	MaxWait           *string  `toml:"max_wait"`
	FaultAlertAfter   *string  `toml:"fault_alert_after"`
	AnswerPermissions []string `toml:"answer_permissions"`
	TranscriptURL     *string  `toml:"transcript_url"`
	Workplace         *string  `toml:"workplace"`
	Forge             struct {
		URL        *string `toml:"url"`
		WebURL     *string `toml:"web_url"`
		TokenFile  *string `toml:"token_file"`
		UnitPrefix *string `toml:"unit_prefix"`
	} `toml:"forge"`
	Profiles map[string]Profile `toml:"profiles"`
	Nodes    map[string]rawNode `toml:"nodes"`

	WorkflowPush  *rawWorkflowPush  `toml:"workflow_push"`
	QuestionJudge *rawQuestionJudge `toml:"question_judge"`

	Judges map[string]rawQuestionJudge `toml:"judges"`
}

// rawQuestionJudge is the [dispatch.question_judge] table as decoded.
type rawQuestionJudge struct {
	Settings *string  `toml:"settings"`
	Env      []string `toml:"env"`
}

// rawNode is one [dispatch.nodes.<name>] table as decoded.
type rawNode struct {
	NodeID *string `toml:"node_id"`
	Slots  *int    `toml:"slots"`

	ServeURL       *string `toml:"serve_url"`
	ServeTokenFile *string `toml:"serve_token_file"`
}

// rawWorkflowPush is the [dispatch.workflow_push] table as decoded.
type rawWorkflowPush struct {
	TokenFile  *string           `toml:"token_file"`
	TokenFiles map[string]string `toml:"token_files"`
	Review     *string           `toml:"review"`
	Timeout    *string           `toml:"timeout"`
	Reviewers  []struct {
		Topic   string   `toml:"topic"`
		Command []string `toml:"command"`
		Binds   []string `toml:"binds"`
		Env     []string `toml:"env"`
	} `toml:"reviewers"`
	Intent *struct {
		Command []string `toml:"command"`
		Binds   []string `toml:"binds"`
		Env     []string `toml:"env"`
	} `toml:"intent"`
}

// LoadDispatch reads [dispatch], [dispatch.forge] and [dispatch.profiles.<name>] of the
// host.toml at path. A missing file, an empty path or a missing key gives the default.
// Unlike usage.LoadConfig an invalid value or an unknown key under dispatch is an error naming
// its key, because the tick must stop loudly on it. Keys outside dispatch are ignored.
func LoadDispatch(path string) (Dispatch, error) {
	d := DefaultDispatch()
	if path == "" {
		return d, nil
	}
	var raw struct {
		Dispatch rawDispatch `toml:"dispatch"`
	}
	md, err := toml.DecodeFile(path, &raw)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return d, nil
		}
		return DefaultDispatch(), fmt.Errorf("read %s: %w", path, err)
	}
	for _, key := range md.Undecoded() {
		if key[0] == "dispatch" {
			return DefaultDispatch(), fmt.Errorf("%s: unknown key in %s", key, path)
		}
	}
	if err := applyDispatch(&d, raw.Dispatch); err != nil {
		return DefaultDispatch(), err
	}
	return d, nil
}

// applyDispatch lays r over d section by section, in the order the sections are checked: the
// first error is the one LoadDispatch reports.
func applyDispatch(d *Dispatch, r rawDispatch) error {
	steps := []func(*Dispatch, rawDispatch) error{
		loadRepos, loadWorkplace, loadLimits, loadNight, loadDurations, loadAnswerPermissions,
		loadTranscriptURL, loadForge, loadNodes, loadProfiles, loadWorkflowPush, loadQuestionJudge,
	}
	for _, step := range steps {
		if err := step(d, r); err != nil {
			return err
		}
	}
	return nil
}

func loadRepos(d *Dispatch, r rawDispatch) error {
	for _, repo := range r.Repos {
		if !filepath.IsAbs(repo) {
			return fmt.Errorf("dispatch.repos: %q is not an absolute path", repo)
		}
	}
	d.Repos = r.Repos
	return nil
}

func loadWorkplace(d *Dispatch, r rawDispatch) error {
	if r.Workplace == nil {
		return nil
	}
	switch *r.Workplace {
	case WorkplaceKennForge, WorkplaceLocal:
		d.Workplace = *r.Workplace
		return nil
	}
	return fmt.Errorf("dispatch.workplace: %q is neither %q nor %q", *r.Workplace, WorkplaceKennForge, WorkplaceLocal)
}

func loadLimits(d *Dispatch, r rawDispatch) error {
	if err := setMin1("dispatch.slots", r.Slots, &d.Slots); err != nil {
		return err
	}
	if err := setMin1("dispatch.max_software", r.MaxSoftware, &d.MaxSoftware); err != nil {
		return err
	}
	if err := setNonNegative("dispatch.min_mem_available_gb", r.MinMemAvailableGB, &d.MinMemAvailableGB); err != nil {
		return err
	}
	if err := setNonNegative("dispatch.reserve_per_run_gb", r.ReservePerRunGB, &d.ReservePerRunGB); err != nil {
		return err
	}
	if err := setNonNegative("dispatch.memory_max_gb", r.MemoryMaxGB, &d.MemoryMaxGB); err != nil {
		return err
	}
	if err := setNonNegativeFloat("dispatch.max_mem_pressure_pct", r.MaxMemPressurePct, &d.MaxMemPressurePct); err != nil {
		return err
	}
	return setNonNegativeFloat("dispatch.max_cpu_pressure_pct", r.MaxCPUPressurePct, &d.MaxCPUPressurePct)
}

func loadNight(d *Dispatch, r rawDispatch) error {
	if r.Night == nil {
		return nil
	}
	if !validNight(*r.Night) {
		return fmt.Errorf("dispatch.night: %q is not HH:MM-HH:MM", *r.Night)
	}
	d.Night = *r.Night
	return nil
}

func loadDurations(d *Dispatch, r rawDispatch) error {
	if err := setDuration("dispatch.max_runtime", r.MaxRuntime, &d.MaxRuntime); err != nil {
		return err
	}
	if err := setDuration("dispatch.max_wait", r.MaxWait, &d.MaxWait); err != nil {
		return err
	}
	return setDuration("dispatch.fault_alert_after", r.FaultAlertAfter, &d.FaultAlertAfter)
}

func loadAnswerPermissions(d *Dispatch, r rawDispatch) error {
	if r.AnswerPermissions != nil {
		d.AnswerPermissions = r.AnswerPermissions
	}
	return nil
}

func loadTranscriptURL(d *Dispatch, r rawDispatch) error {
	if r.TranscriptURL == nil {
		return nil
	}
	if err := checkTranscriptURL(*r.TranscriptURL); err != nil {
		return err
	}
	d.TranscriptURL = *r.TranscriptURL
	return nil
}

func loadForge(d *Dispatch, r rawDispatch) error {
	setString(&d.Forge.URL, r.Forge.URL)
	setString(&d.Forge.WebURL, r.Forge.WebURL)
	setString(&d.Forge.TokenFile, r.Forge.TokenFile)
	setString(&d.Forge.UnitPrefix, r.Forge.UnitPrefix)
	return nil
}

// setString copies *v into dst when the key was set.
func setString(dst, v *string) {
	if v != nil {
		*dst = *v
	}
}

// sortedKeys returns the keys of m in order, so the first error does not depend on map order.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func loadNodes(d *Dispatch, r rawDispatch) error {
	ids := map[string]string{}
	for _, name := range sortedKeys(r.Nodes) {
		node, err := checkNode(name, r.Nodes[name], ids)
		if err != nil {
			return err
		}
		if d.Nodes == nil {
			d.Nodes = map[string]Node{}
		}
		d.Nodes[name] = node
	}
	return nil
}

// checkNode validates the node name and records its node_id in ids, which maps the node_ids
// seen so far to their node name.
func checkNode(name string, n rawNode, ids map[string]string) (Node, error) {
	key := "dispatch.nodes." + name
	if name == SelfNode {
		return Node{}, fmt.Errorf("%s: the name %q is reserved", key, SelfNode)
	}
	if n.NodeID == nil || *n.NodeID == "" {
		return Node{}, fmt.Errorf("%s.node_id: missing", key)
	}
	if *n.NodeID == SelfNode {
		return Node{}, fmt.Errorf("%s.node_id: %q is reserved", key, SelfNode)
	}
	if other, dup := ids[*n.NodeID]; dup {
		return Node{}, fmt.Errorf("%s.node_id: %q is also the node_id of dispatch.nodes.%s", key, *n.NodeID, other)
	}
	ids[*n.NodeID] = name
	if n.Slots == nil {
		return Node{}, fmt.Errorf("%s.slots: missing", key)
	}
	if err := setMin1(key+".slots", n.Slots, new(int)); err != nil {
		return Node{}, err
	}
	if n.ServeURL == nil || *n.ServeURL == "" {
		return Node{}, fmt.Errorf("%s.serve_url: missing; add serve_url = \"https://<node>:<port>\" to [%s]", key, key)
	}
	if err := checkServeURL(key+".serve_url", *n.ServeURL); err != nil {
		return Node{}, err
	}
	if n.ServeTokenFile == nil || *n.ServeTokenFile == "" {
		return Node{}, fmt.Errorf("%s.serve_token_file: missing; add serve_token_file = \"/absolute/path\" to [%s]", key, key)
	}
	if !filepath.IsAbs(*n.ServeTokenFile) {
		return Node{}, fmt.Errorf("%s.serve_token_file: %q is not an absolute path", key, *n.ServeTokenFile)
	}
	return Node{NodeID: *n.NodeID, Slots: *n.Slots, ServeURL: *n.ServeURL, ServeTokenFile: *n.ServeTokenFile}, nil
}

// normalizePermissionMode maps "auto" to "" and accepts "" and PermissionBypass as they are.
func normalizePermissionMode(profile, mode string) (string, error) {
	switch mode {
	case "auto":
		return "", nil
	case "", PermissionBypass:
		return mode, nil
	}
	return "", fmt.Errorf("dispatch.profiles.%s.permission_mode: %q is neither \"auto\" nor %q", profile, mode, PermissionBypass)
}

// loadProfiles keeps the profiles and checks that each node a profile names exists.
func loadProfiles(d *Dispatch, r rawDispatch) error {
	if r.Profiles != nil {
		d.Profiles = make(map[string]Profile, len(r.Profiles))
	}
	for _, name := range sortedKeys(r.Profiles) {
		p := r.Profiles[name]
		mode, err := normalizePermissionMode(name, p.PermissionMode)
		if err != nil {
			return err
		}
		p.PermissionMode = mode
		if err := p.checkModel(name); err != nil {
			return err
		}
		d.Profiles[name] = p
		if p.Node == "" {
			continue
		}
		if _, ok := d.Nodes[p.Node]; !ok {
			return fmt.Errorf("dispatch.profiles.%s.node: %q is not a node in dispatch.nodes", name, p.Node)
		}
		if p.ScratchTmpdir {
			return fmt.Errorf("dispatch.profiles.%s.scratch_tmpdir: a run on a node does not get it; leave it out", name)
		}
	}
	return nil
}

func loadWorkflowPush(d *Dispatch, r rawDispatch) error {
	w := r.WorkflowPush
	if w == nil {
		return nil
	}
	var intent *Reviewer
	if in := w.Intent; in != nil {
		intent = &Reviewer{Command: in.Command, Binds: in.Binds, Env: in.Env}
	}
	wp, err := buildWorkflowPush(w.TokenFile, w.Review, w.Timeout, len(w.Reviewers), func(i int) Reviewer {
		rv := w.Reviewers[i]
		return Reviewer{Topic: rv.Topic, Command: rv.Command, Binds: rv.Binds, Env: rv.Env}
	}, intent)
	if err != nil {
		return err
	}
	if wp.TokenFiles, err = buildTokenFiles(w.TokenFiles); err != nil {
		return err
	}
	d.WorkflowPush = wp
	return nil
}

func loadQuestionJudge(d *Dispatch, r rawDispatch) error {
	if r.QuestionJudge != nil {
		qj, err := buildJudge("dispatch.question_judge", *r.QuestionJudge)
		if err != nil {
			return err
		}
		d.QuestionJudge = qj
	}
	for _, point := range slices.Sorted(maps.Keys(r.Judges)) {
		key := "dispatch.judges." + point
		if !slices.Contains(judgePoints, point) {
			return fmt.Errorf("%s: %q is not a decision point with a judge (one of %v)", key, point, judgePoints)
		}
		qj, err := buildJudge(key, r.Judges[point])
		if err != nil {
			return err
		}
		if d.Judges == nil {
			d.Judges = map[string]*QuestionJudge{}
		}
		d.Judges[point] = qj
	}
	return nil
}

// buildJudge turns a decoded judge table into a QuestionJudge, with a leading ~ of settings expanded.
func buildJudge(key string, q rawQuestionJudge) (*QuestionJudge, error) {
	qj := &QuestionJudge{Env: q.Env}
	if q.Settings != nil {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return nil, fmt.Errorf("%s.settings: home directory unknown, cannot expand ~: %v", key, err)
		}
		qj.Settings = expandHome(*q.Settings, home)
	}
	return qj, nil
}

// buildTokenFiles validates [dispatch.workflow_push.token_files] and returns it keyed by the
// owner in lower case, with a leading ~ of each path expanded. Nil without entries.
func buildTokenFiles(raw map[string]string) (map[string]string, error) {
	const key = "dispatch.workflow_push.token_files"
	if len(raw) == 0 {
		return nil, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("%s: home directory unknown, cannot expand ~: %w", key, err)
	}
	files := make(map[string]string, len(raw))
	for _, owner := range slices.Sorted(maps.Keys(raw)) {
		path := raw[owner]
		if owner == "" || strings.Contains(owner, "/") {
			return nil, fmt.Errorf("%s: %q is not a repo owner", key, owner)
		}
		if path == "" {
			return nil, fmt.Errorf("%s.%s: missing path", key, owner)
		}
		lower := strings.ToLower(owner)
		if _, dup := files[lower]; dup {
			return nil, fmt.Errorf("%s.%s: owner listed twice, case aside", key, owner)
		}
		files[lower] = expandHome(path, home)
	}
	return files, nil
}

// buildWorkflowPush validates the raw [dispatch.workflow_push] values and expands the paths.
func buildWorkflowPush(tokenFile, review, timeout *string, n int, reviewer func(int) Reviewer, intent *Reviewer) (*WorkflowPush, error) {
	const key = "dispatch.workflow_push"
	wp := &WorkflowPush{Review: ReviewShadow, Timeout: DefaultPushTimeout}
	if tokenFile == nil || *tokenFile == "" {
		return nil, fmt.Errorf("%s.token_file: missing", key)
	}
	home, homeErr := os.UserHomeDir()
	if homeErr == nil && home == "" {
		homeErr = errors.New("empty")
	}
	if homeErr != nil {
		return nil, fmt.Errorf("%s: home directory unknown, cannot expand ~ or check binds: %w", key, homeErr)
	}
	wp.TokenFile = expandHome(*tokenFile, home)
	if review != nil {
		if *review != ReviewShadow && *review != ReviewEnforce {
			return nil, fmt.Errorf("%s.review: %q is neither %q nor %q", key, *review, ReviewShadow, ReviewEnforce)
		}
		wp.Review = *review
	}
	if err := setDuration(key+".timeout", timeout, &wp.Timeout); err != nil {
		return nil, err
	}
	if wp.Timeout < MinPushTimeout {
		return nil, fmt.Errorf("%s.timeout: %q is under the minimum of %s", key, *timeout, "10m")
	}
	protected := filepath.Join(home, ".config", "lighthouse")
	for i := range n {
		rv := reviewer(i)
		rkey := fmt.Sprintf("%s.reviewers[%d]", key, i)
		switch rv.Topic {
		case "supply-chain", "secrets", "injection":
		default:
			return nil, fmt.Errorf("%s.topic: %q is not supply-chain, secrets or injection", rkey, rv.Topic)
		}
		rv, err := checkReviewer(rkey, rv, home, protected)
		if err != nil {
			return nil, err
		}
		for _, prev := range wp.Reviewers {
			if prev.Topic == rv.Topic {
				return nil, fmt.Errorf("%s.topic: %s has a reviewer already; each reviewer needs its own topic", rkey, rv.Topic)
			}
		}
		wp.Reviewers = append(wp.Reviewers, rv)
	}
	if intent != nil {
		iv, err := checkReviewer(key+".intent", *intent, home, protected)
		if err != nil {
			return nil, err
		}
		wp.Intent = &iv
	}
	// Zero reviewers is a pusher without review: a post-merge change pushes, a pre-merge one
	// always asks. One reviewer alone is never a review (spec §4: two or three).
	if len(wp.Reviewers) == 1 {
		return nil, fmt.Errorf("%s.reviewers: one reviewer; the review needs two or three with distinct topics", key)
	}
	return wp, nil
}

// checkReviewer validates the command, env and binds of a reviewer or of the intent check and
// expands the binds; the topic is the caller's concern.
func checkReviewer(rkey string, rv Reviewer, home, protected string) (Reviewer, error) {
	if len(rv.Command) == 0 || rv.Command[0] == "" {
		return Reviewer{}, fmt.Errorf("%s.command: missing", rkey)
	}
	for _, name := range rv.Env {
		switch name {
		case "GH_TOKEN", "GITHUB_TOKEN":
			return Reviewer{}, fmt.Errorf("%s.env: %s is a token and never reaches a reviewer", rkey, name)
		}
	}
	binds := make([]string, 0, len(rv.Binds))
	for _, b := range rv.Binds {
		b = expandHome(b, home)
		if cb := filepath.Clean(b); cb == protected || strings.HasPrefix(cb, protected+string(filepath.Separator)) {
			return Reviewer{}, fmt.Errorf("%s.binds: %q is under %s", rkey, b, protected)
		}
		binds = append(binds, b)
	}
	rv.Binds = nil
	if len(binds) > 0 {
		rv.Binds = binds
	}
	return rv, nil
}

// expandHome replaces a leading ~ or ~/ in p with home; other paths stay as they are.
func expandHome(p, home string) string {
	if home == "" || (p != "~" && !strings.HasPrefix(p, "~/")) {
		return p
	}
	return filepath.Join(home, p[1:])
}

// checkServeURL accepts https, or http to a loopback host.
func checkServeURL(key, raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return fmt.Errorf("%s: %q is not a URL with a host", key, raw)
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		host := u.Hostname()
		if host == "localhost" {
			return nil
		}
		if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
			return nil
		}
		return fmt.Errorf("%s: %q uses http to a host that is not loopback; use https", key, raw)
	}
	return fmt.Errorf("%s: %q must use https (or http to loopback)", key, raw)
}

// CheckTranscriptURL is checkTranscriptURL for a template that comes from outside host.toml,
// such as the one a node reports in info.
func CheckTranscriptURL(v string) error { return checkTranscriptURL(v) }

// checkTranscriptURL accepts "" (off), or an http(s) template with {session} and no whitespace:
// the link lands as one line in a public comment.
func checkTranscriptURL(v string) error {
	const key = "dispatch.transcript_url"
	switch {
	case v == "":
		return nil
	case !strings.HasPrefix(v, "http://") && !strings.HasPrefix(v, "https://"):
		return fmt.Errorf("%s: %q does not start with http:// or https://", key, v)
	case !strings.Contains(v, "{session}"):
		return fmt.Errorf("%s: %q has no {session}", key, v)
	case strings.IndexFunc(v, unicode.IsSpace) >= 0:
		return fmt.Errorf("%s: %q contains whitespace", key, v)
	}
	return nil
}

func setMin1(key string, v *int, dst *int) error {
	if v == nil {
		return nil
	}
	if *v < 1 {
		return fmt.Errorf("%s: %d is below 1", key, *v)
	}
	*dst = *v
	return nil
}

func setNonNegative(key string, v *int, dst *int) error {
	if v == nil {
		return nil
	}
	if *v < 0 {
		return fmt.Errorf("%s: %d is negative", key, *v)
	}
	*dst = *v
	return nil
}

func setNonNegativeFloat(key string, v *float64, dst *float64) error {
	if v == nil {
		return nil
	}
	if math.IsNaN(*v) || math.IsInf(*v, 0) || *v < 0 {
		return fmt.Errorf("%s: %v is not a finite number >= 0", key, *v)
	}
	*dst = *v
	return nil
}

func setDuration(key string, v *string, dst *time.Duration) error {
	if v == nil {
		return nil
	}
	dur, err := time.ParseDuration(*v)
	if err != nil {
		return fmt.Errorf("%s: %w", key, err)
	}
	if dur <= 0 {
		return fmt.Errorf("%s: %q must be positive", key, *v)
	}
	*dst = dur
	return nil
}

// validNight reports whether s is "HH:MM-HH:MM" with valid clock times.
func validNight(s string) bool {
	from, to, ok := strings.Cut(s, "-")
	if !ok {
		return false
	}
	for _, c := range []string{from, to} {
		if _, err := time.Parse("15:04", c); err != nil {
			return false
		}
	}
	return true
}

// Telemetry is the [telemetry] table of host.toml.
type Telemetry struct {
	// ProposalsRepo is the owner/name of the repo that gets one issue per version change; ""
	// is off. It must be a repo of [dispatch] repos, which the tick checks.
	ProposalsRepo string
	// OtelDir is the absolute directory of the OTLP/JSON files that `lighthouse telemetry
	// collect` reads; "" is off.
	OtelDir string
}

// rawTelemetry is the [telemetry] table as decoded.
type rawTelemetry struct {
	ProposalsRepo *string `toml:"proposals_repo"`
	OtelDir       *string `toml:"otel_dir"`
}

// LoadTelemetry reads the [telemetry] table of the host.toml at path. A missing file, an empty
// path or a missing key gives the zero value. A proposals_repo that is not owner/name or an
// unknown key under telemetry is an error naming its key. Keys outside telemetry are ignored.
func LoadTelemetry(path string) (Telemetry, error) {
	if path == "" {
		return Telemetry{}, nil
	}
	var raw struct {
		Telemetry rawTelemetry `toml:"telemetry"`
	}
	md, err := toml.DecodeFile(path, &raw)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Telemetry{}, nil
		}
		return Telemetry{}, fmt.Errorf("read %s: %w", path, err)
	}
	for _, key := range md.Undecoded() {
		if key[0] == "telemetry" {
			return Telemetry{}, fmt.Errorf("%s: unknown key in %s", key, path)
		}
	}
	var t Telemetry
	if p := raw.Telemetry.ProposalsRepo; p != nil && *p != "" {
		parts := strings.Split(*p, "/")
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return Telemetry{}, fmt.Errorf("telemetry.proposals_repo: %q is not owner/name", *p)
		}
		t.ProposalsRepo = *p
	}
	if t.OtelDir, err = absoluteOtelDir(raw.Telemetry.OtelDir); err != nil {
		return Telemetry{}, err
	}
	return t, nil
}

// ErrOtelDir is the error of a telemetry.otel_dir that is not an absolute path; its text is the
// key.
var ErrOtelDir = errors.New("telemetry.otel_dir")

// absoluteOtelDir is the otel_dir value, "" when absent; a relative path is an error.
func absoluteOtelDir(d *string) (string, error) {
	if d == nil || *d == "" {
		return "", nil
	}
	if !filepath.IsAbs(*d) {
		return "", fmt.Errorf("%w: %q is not an absolute path", ErrOtelDir, *d)
	}
	return *d, nil
}

// Hub is the [hub] table of host.toml: how a work machine sends to the hub, or, on the hub, which
// machines may send.
type Hub struct {
	URL       string // base URL of the hub's lighthouse serve; "" on the hub itself
	TokenFile string // bearer token file of this machine toward URL
	Machine   string // name of this machine
	Machines  map[string]HubMachine
}

// HubMachine is one [hub.machines.<name>] entry on the hub: a machine that may send.
type HubMachine struct {
	TokenFile string
}

// rawHub is the [hub] table as decoded.
type rawHub struct {
	URL       *string                  `toml:"url"`
	TokenFile *string                  `toml:"token_file"`
	Machine   *string                  `toml:"machine"`
	Machines  map[string]rawHubMachine `toml:"machines"`
}

// rawHubMachine is one [hub.machines.<name>] table as decoded.
type rawHubMachine struct {
	TokenFile *string `toml:"token_file"`
}

func (m rawHubMachine) tokenFile() *string { return m.TokenFile }

var hubMachineName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// LoadHub reads the [hub] table of the host.toml at path. A missing file, an empty path or a
// missing table gives the zero value. An unknown key under hub, an invalid value, a machine
// entry without token_file, an entry named like this machine (DefaultHubMachine when unset), two
// entries with one token file, or a work machine (url set) without machine or token_file is an
// error naming its key. It is a loader of its own, so a
// broken [hub] never stops LoadDispatch or LoadTelemetry.
func LoadHub(path string) (Hub, error) {
	if path == "" {
		return Hub{}, nil
	}
	var raw struct {
		Hub rawHub `toml:"hub"`
	}
	md, err := toml.DecodeFile(path, &raw)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Hub{}, nil
		}
		return Hub{}, fmt.Errorf("read %s: %w", path, err)
	}
	for _, key := range md.Undecoded() {
		if key[0] == "hub" {
			return Hub{}, fmt.Errorf("%s: unknown key in %s", key, path)
		}
	}
	return buildHub(raw.Hub.URL, raw.Hub.TokenFile, raw.Hub.Machine, hubTokenFiles(raw.Hub.Machines))
}

// hubTokenFiles flattens the decoded [hub.machines] entries to their token_file keys.
func hubTokenFiles[V interface{ tokenFile() *string }](m map[string]V) map[string]*string {
	out := make(map[string]*string, len(m))
	for k, v := range m {
		out[k] = v.tokenFile()
	}
	return out
}

// buildHub validates the decoded [hub] values.
func buildHub(url, tokenFile, machine *string, machines map[string]*string) (Hub, error) {
	var h Hub
	setString(&h.URL, url)
	setString(&h.TokenFile, tokenFile)
	setString(&h.Machine, machine)
	if err := checkHubSelf(h, machine != nil); err != nil {
		return Hub{}, err
	}
	tokens := map[string]string{}
	for _, name := range sortedKeys(machines) {
		hm, err := checkHubMachine(name, cmp.Or(h.Machine, DefaultHubMachine), machines[name])
		if err != nil {
			return Hub{}, err
		}
		if err := checkSharedToken(tokens, name, hm.TokenFile); err != nil {
			return Hub{}, err
		}
		if h.Machines == nil {
			h.Machines = map[string]HubMachine{}
		}
		h.Machines[name] = hm
	}
	return h, nil
}

// DefaultHubMachine is the name the hub goes by when [hub] machine is unset: it counts its own
// logbook under it, so no [hub.machines] entry may take it.
const DefaultHubMachine = "hub"

// checkSharedToken refuses a token file that an earlier entry already has: the hub could not
// tell the two machines apart. seen maps each cleaned token file to its entry.
func checkSharedToken(seen map[string]string, name, tokenFile string) error {
	clean := filepath.Clean(tokenFile)
	if other, ok := seen[clean]; ok {
		return fmt.Errorf("hub.machines.%s.token_file: the same file as hub.machines.%s; every machine needs a token of its own", name, other)
	}
	seen[clean] = name
	return nil
}

// checkHubSelf validates url, machine and token_file of this host; machineSet is true when the
// machine key is in the file.
func checkHubSelf(h Hub, machineSet bool) error {
	if machineSet && !hubMachineName.MatchString(h.Machine) {
		return fmt.Errorf("hub.machine: %q is not lowercase letters, digits, - or _", h.Machine)
	}
	if h.URL == "" {
		return nil
	}
	if err := checkServeURL("hub.url", h.URL); err != nil {
		return err
	}
	if h.Machine == "" {
		return errors.New("hub.machine: missing; a work machine with hub.url needs a machine name")
	}
	if h.TokenFile == "" {
		return errors.New("hub.token_file: missing; a work machine with hub.url needs a token file")
	}
	return nil
}

// checkHubMachine validates one [hub.machines.<name>] entry.
func checkHubMachine(name, self string, tokenFile *string) (HubMachine, error) {
	key := "hub.machines." + name
	if !hubMachineName.MatchString(name) {
		return HubMachine{}, fmt.Errorf("%s: the name is not lowercase letters, digits, - or _", key)
	}
	if name == self {
		return HubMachine{}, fmt.Errorf("%s: the name is the machine of this host itself (hub.machine, default %q)", key, DefaultHubMachine)
	}
	if tokenFile == nil || *tokenFile == "" {
		return HubMachine{}, fmt.Errorf("%s.token_file: missing", key)
	}
	return HubMachine{TokenFile: *tokenFile}, nil
}

// AgentsView is the [agentsview] table of host.toml: the optional agentsview integration.
type AgentsView struct {
	// URL is the base URL of the agentsview server; "" when none is set.
	URL string
	// Enabled is true when the integration is on: a url is set and enabled is not false.
	Enabled bool
	// Decided is true as soon as the table is in the file, yes or no.
	Decided bool
	// Off is true when the file says `enabled = false` itself, as opposed to an empty table.
	Off bool
}

// rawAgentsView is the [agentsview] table as decoded; nil fields are keys not in the file.
type rawAgentsView struct {
	URL     *string `toml:"url"`
	Enabled *bool   `toml:"enabled"`
}

// LoadAgentsView reads the [agentsview] table of the host.toml at path. It is a table of its
// own, not a field of Dispatch, so a malformed [agentsview] never stops a tick. A missing file,
// an empty path or a missing table gives the zero value (Decided false). enabled defaults to
// true once a url is set; enabled = true without a url, a url that is not http(s), has
// whitespace or has {session}, and an unknown key under agentsview are errors naming the key.
func LoadAgentsView(path string) (AgentsView, error) {
	raw, err := decodeAgentsView(path)
	if err != nil || raw == nil {
		return AgentsView{}, err
	}
	return buildAgentsView(*raw)
}

// decodeAgentsView returns the [agentsview] table, or nil when path, file or table is absent.
func decodeAgentsView(path string) (*rawAgentsView, error) {
	if path == "" {
		return nil, nil
	}
	var raw struct {
		AgentsView *rawAgentsView `toml:"agentsview"`
	}
	md, err := toml.DecodeFile(path, &raw)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	for _, key := range md.Undecoded() {
		if key[0] == "agentsview" {
			return nil, fmt.Errorf("%s: unknown key in %s", key, path)
		}
	}
	return raw.AgentsView, nil
}

func buildAgentsView(raw rawAgentsView) (AgentsView, error) {
	a := AgentsView{Decided: true}
	if raw.URL != nil {
		if err := checkAgentsViewURL(*raw.URL); err != nil {
			return AgentsView{}, err
		}
		a.URL = *raw.URL
	}
	a.Enabled = a.URL != ""
	if raw.Enabled != nil {
		a.Enabled = *raw.Enabled
		a.Off = !a.Enabled
		if a.Enabled && a.URL == "" {
			return AgentsView{}, errors.New("agentsview.url: enabled = true needs a url")
		}
	}
	return a, nil
}

func checkAgentsViewURL(v string) error {
	const key = "agentsview.url"
	switch {
	case !strings.HasPrefix(v, "http://") && !strings.HasPrefix(v, "https://"):
		return fmt.Errorf("%s: %q does not start with http:// or https://", key, v)
	case strings.IndexFunc(v, unicode.IsSpace) >= 0:
		return fmt.Errorf("%s: %q contains whitespace", key, v)
	case strings.Contains(v, "{session}"):
		return fmt.Errorf("%s: %q must not contain {session}", key, v)
	}
	return nil
}

// DispatchKeys is every key of [dispatch] that LoadDispatch decodes, as a dotted key with its
// kind: "str", "int", "bool", "float", "list[str]", or "table" for a table of named entries
// (profiles, nodes) or an array of tables (reviewers). It is read from rawDispatch itself, so a
// new field shows up here without a second list to keep.
func DispatchKeys() map[string]string { return TableKeys[rawDispatch]("dispatch") }

// HubKeys is every key of [hub] that LoadHub decodes, as DispatchKeys describes.
func HubKeys() map[string]string { return TableKeys[rawHub]("hub") }

// TelemetryKeys is every key of [telemetry] that LoadTelemetry decodes, as DispatchKeys describes.
func TelemetryKeys() map[string]string { return TableKeys[rawTelemetry]("telemetry") }

// OtelCollector is the [otel_collector] table of host.toml: the local OTel collector that
// writes the telemetry the ingest reads and optionally forwards the raw stream.
type OtelCollector struct {
	// Enabled is true once the table says yes (an empty table is a yes).
	Enabled bool
	// Decided is true as soon as the table is in the file, yes or no.
	Decided bool
	// Off is true when the file says `enabled = false` itself.
	Off bool
	// MaxSizeMB and MaxAgeDays bound the file; 0 = the generator default.
	MaxSizeMB  int
	MaxAgeDays int
	// Forward is the endpoint to forward to; "" = none.
	Forward string
	// Protocol is "http" or "grpc"; "" = http.
	Protocol string
	// Headers are header names only, never a value.
	Headers []string
	// ClaudeEnv is the choice to let init write the OTel telemetry keys into the Claude Code user
	// settings (and maintain them on a later init or uninstall); Unset when the key is absent.
	ClaudeEnv Tristate
}

// Tristate is a yes/no choice that can also be unanswered.
type Tristate int

const (
	// Unset means the key is absent.
	Unset Tristate = iota
	// On means the key says true.
	On
	// Off means the key says false.
	Off
)

// tristateOf maps an optional bool to a Tristate.
func tristateOf(b *bool) Tristate {
	switch {
	case b == nil:
		return Unset
	case *b:
		return On
	}
	return Off
}

type rawOtelCollector struct {
	Enabled    *bool    `toml:"enabled"`
	MaxSizeMB  int      `toml:"max_size_mb"`
	MaxAgeDays int      `toml:"max_age_days"`
	Forward    string   `toml:"forward"`
	Protocol   string   `toml:"forward_protocol"`
	Headers    []string `toml:"headers"`
	ClaudeEnv  *bool    `toml:"claude_env"`
}

const (
	otelForwardKey  = "otel_collector.forward"
	otelProtocolKey = "otel_collector.forward_protocol"
)

// LoadOtelCollector reads the [otel_collector] table of the host.toml at path. Like
// LoadAgentsView it is a table of its own, so a malformed one never stops a tick. A missing
// file, an empty path or a missing table gives the zero value (Decided false). Errors name the
// key: a forward that is not http(s) or has whitespace, a forward_protocol outside http|grpc,
// a negative max_*, a headers element that is a value instead of a name, an unknown key.
func LoadOtelCollector(path string) (OtelCollector, error) {
	if path == "" {
		return OtelCollector{}, nil
	}
	var raw struct {
		Table *rawOtelCollector `toml:"otel_collector"`
	}
	md, err := toml.DecodeFile(path, &raw)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return OtelCollector{}, nil
		}
		return OtelCollector{}, fmt.Errorf("read %s: %w", path, err)
	}
	for _, key := range md.Undecoded() {
		if key[0] == "otel_collector" {
			return OtelCollector{}, fmt.Errorf("%s: unknown key in %s", key, path)
		}
	}
	if raw.Table == nil {
		return OtelCollector{}, nil
	}
	return buildOtelCollector(*raw.Table)
}

func buildOtelCollector(raw rawOtelCollector) (OtelCollector, error) {
	if err := checkOtelCollector(raw); err != nil {
		return OtelCollector{}, err
	}
	o := OtelCollector{
		Decided: true, Enabled: true, MaxSizeMB: raw.MaxSizeMB, MaxAgeDays: raw.MaxAgeDays,
		Forward: raw.Forward, Protocol: raw.Protocol, Headers: raw.Headers,
		ClaudeEnv: tristateOf(raw.ClaudeEnv),
	}
	if raw.Enabled != nil {
		o.Enabled = *raw.Enabled
		o.Off = !o.Enabled
	}
	return o, nil
}

func checkOtelCollector(raw rawOtelCollector) error {
	if raw.MaxSizeMB < 0 {
		return errors.New("otel_collector.max_size_mb: must not be negative")
	}
	if raw.MaxAgeDays < 0 {
		return errors.New("otel_collector.max_age_days: must not be negative")
	}
	if raw.Forward != "" {
		if err := checkOtelForward(raw.Forward); err != nil {
			return err
		}
	}
	switch raw.Protocol {
	case "", "http", "grpc":
	default:
		return fmt.Errorf("%s: %q is not http or grpc", otelProtocolKey, raw.Protocol)
	}
	for _, h := range raw.Headers {
		if h == "" || strings.ContainsAny(h, "= \t") {
			return errors.New("otel_collector.headers: headers must be header names, not values")
		}
	}
	return nil
}

// checkOtelForward never echoes the value: it may hold a token.
func checkOtelForward(v string) error {
	if err := otelcollector.CheckEndpoint(v); err != nil {
		return fmt.Errorf("%s: %s", otelForwardKey, strings.TrimPrefix(err.Error(), "otelcollector: forward endpoint "))
	}
	return nil
}

// AgentsViewKeys is every key of [agentsview] that LoadAgentsView decodes, as DispatchKeys describes.
func AgentsViewKeys() map[string]string { return TableKeys[rawAgentsView]("agentsview") }

// OtelCollectorKeys is every key of [otel_collector] that LoadOtelCollector decodes, as DispatchKeys describes.
func OtelCollectorKeys() map[string]string { return TableKeys[rawOtelCollector]("otel_collector") }

// NodeKeys is every key of [node] that LoadNode decodes, as DispatchKeys describes.
func NodeKeys() map[string]string { return TableKeys[rawNodeServe]("node") }

// TableKeys is every key the struct T decodes under the host.toml table, as DispatchKeys
// describes. A reader of host.toml outside this package names its own table struct with it.
func TableKeys[T any](table string) map[string]string {
	out := map[string]string{}
	walkKeys(out, table, reflect.TypeFor[T]())
	return out
}

// walkKeys adds the kind of every tagged field of the struct t under prefix; a nested struct
// is a sub-table and adds its own keys.
func walkKeys(out map[string]string, prefix string, t reflect.Type) {
	for f := range t.Fields() {
		name, _, _ := strings.Cut(f.Tag.Get("toml"), ",")
		if name == "" || name == "-" {
			continue
		}
		key := prefix + "." + name
		ft := f.Type
		if ft.Kind() == reflect.Pointer {
			ft = ft.Elem()
		}
		if ft.Kind() == reflect.Struct {
			walkKeys(out, key, ft)
			continue
		}
		out[key] = kindOfType(ft)
	}
}

// kindOfType is the settings kind of a decoded TOML value of type t: "str", "int", "bool",
// "float", "list[str]", "table" for a map or a slice of structs, and "" for any other type.
func kindOfType(t reflect.Type) string {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.String:
		return "str"
	case reflect.Int, reflect.Int64:
		return "int"
	case reflect.Bool:
		return "bool"
	case reflect.Float64:
		return "float"
	case reflect.Map:
		return "table"
	case reflect.Slice:
		return sliceKind(t.Elem())
	}
	return ""
}

func sliceKind(elem reflect.Type) string {
	switch elem.Kind() {
	case reflect.String:
		return "list[str]"
	case reflect.Struct:
		return "table"
	}
	return ""
}
