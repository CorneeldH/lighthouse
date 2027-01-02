package workplace

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/scratch"
)

// CarrierVersion is the version field of a written carrier without unset.
const CarrierVersion = 1

// CarrierVersionUnset is the version of a carrier with unset. A target must refuse a version it
// does not know; a target that knows only version 1 then refuses to start an agent whose
// environment it would not clean, instead of starting it with the token in place.
const CarrierVersionUnset = 2

// pluginCacheReadRule lets a run read the files of its plugins without a prompt. A skill
// reads its own reference files from that cache, which lies outside the working directory,
// and in auto mode the classifier can ask for a permission that no one will give (#246).
// The flag takes several values, so the rule is joined with "=" to keep the next argument
// out of it.
const pluginCacheReadRule = "--allowedTools=Read(~/.claude/plugins/cache/**)"

var (
	// A lower-case UUID v4, as runs.NewSessionID makes it.
	uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	// SafeID is a workspace id or node that may become a file name.
	SafeID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	// SafeSession is a session id that may become a path element and a pattern argument.
	SafeSession = regexp.MustCompile(`^[A-Za-z0-9-]+$`)
	// An environment variable name; it reaches an argv as `env -u <name>`.
	envNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

// Carrier is the file a forge target reads to start the agent. It never holds
// a token.
type Carrier struct {
	Version   int               `json:"version"`
	Repo      string            `json:"repo"`
	Issue     int               `json:"issue"`
	SessionID string            `json:"session_id"`
	Mode      string            `json:"mode"`
	Profile   string            `json:"profile"`
	Args      []string          `json:"args"`
	Env       map[string]string `json:"env"`
	// Unset are the variables the target removes from the agent's environment before it starts
	// it, sorted; absent for a run that removes none.
	Unset []string `json:"unset,omitempty"`
	// MemoryMax is the memory limit of the agent's unit as a systemd size ("8G"); absent when
	// host.toml sets none. A target that does not know the field ignores it.
	MemoryMax string `json:"memory_max,omitempty"`
	CreatedAt string `json:"created_at"`
}

// carrierPermissionMode returns the --permission-mode value of l: auto, or bypassPermissions
// when no deny list travels with it.
func carrierPermissionMode(l LaunchSpec) (string, error) {
	switch l.PermissionMode {
	case "", "auto":
		return "auto", nil
	case "bypassPermissions":
		if len(l.Deny) > 0 {
			return "", fmt.Errorf("carrier: permission mode %q cannot be combined with a deny list", l.PermissionMode)
		}
		return l.PermissionMode, nil
	}
	return "", fmt.Errorf("carrier: permission mode %q is neither auto nor bypassPermissions", l.PermissionMode)
}

// carrierMemoryMax is the systemd size of a limit in GiB: "" for none (0), an error for a negative one.
func carrierMemoryMax(gb int) (string, error) {
	switch {
	case gb < 0:
		return "", fmt.Errorf("carrier: memory limit %d GiB is negative", gb)
	case gb == 0:
		return "", nil
	}
	return fmt.Sprintf("%dG", gb), nil
}

// carrierUnset is names sorted without doubles; a name that is no environment variable name is an
// error.
func carrierUnset(names []string) ([]string, error) {
	var unset []string
	for _, name := range names {
		if !envNamePattern.MatchString(name) {
			return nil, fmt.Errorf("carrier: unset %q is no environment variable name", name)
		}
		unset = append(unset, name)
	}
	slices.Sort(unset)
	return slices.Compact(unset), nil
}

// carrierAllow is the --allowedTools flag of the allow rules: none without rules, else one flag
// joined with "=" and commas like --disallowedTools, beside pluginCacheReadRule (two flags both
// apply; a joined list too, proven for #1082). A rule that is empty or holds a comma or a NUL byte
// would split or widen the rule once joined: an error.
func carrierAllow(rules []string) ([]string, error) {
	if len(rules) == 0 {
		return nil, nil
	}
	for _, r := range rules {
		if r == "" || strings.ContainsAny(r, ",\x00") {
			return nil, fmt.Errorf("carrier: allow rule %q is empty or holds a comma or NUL byte", r)
		}
	}
	return []string{"--allowedTools=" + strings.Join(rules, ",")}, nil
}

// tmpdirKey is the variable that moves the scratchpads of Claude Code.
const tmpdirKey = "CLAUDE_CODE_TMPDIR"

// carrierEnv is the environment of the run: its mark, the state dir and, with a scratchDir, where
// claude puts its scratchpads (on disk instead of tmpfs).
func carrierEnv(l LaunchSpec, stateDir, scratchDir string) map[string]string {
	env := map[string]string{
		"LIGHTHOUSE_CONTROLLER_RUN": l.SessionID,
		"LIGHTHOUSE_STATE_DIR":      stateDir,
	}
	if scratchDir != "" {
		env[tmpdirKey] = scratchDir
	}
	if l.Traceparent != "" {
		env[traceparentKey] = l.Traceparent
	}
	return env
}

// traceparentKey is the variable that carries the trace context into the run.
const traceparentKey = "TRACEPARENT"

// traceparentPattern is the W3C traceparent of a run: version 00, trace id, span id, flags 00 or 01.
var traceparentPattern = regexp.MustCompile(`^00-[0-9a-f]{32}-[0-9a-f]{16}-0[01]$`)

// checkOtel validates the two OTel fields of l.
func checkOtel(l LaunchSpec) error {
	if l.SettingsFile != "" && !filepath.IsAbs(l.SettingsFile) {
		return fmt.Errorf("carrier: settings file %q is not absolute", l.SettingsFile)
	}
	if l.Traceparent != "" && !traceparentPattern.MatchString(l.Traceparent) {
		return fmt.Errorf("carrier: traceparent %q is not a W3C traceparent", l.Traceparent)
	}
	return nil
}

// carrierOptionArgs are the optional flags of l: tools, deny rules, MCP config and settings.
func carrierOptionArgs(l LaunchSpec) []string {
	var args []string
	if len(l.Tools) > 0 {
		// Evidence, claude 2.1.316: the CLI accepts --tools (`claude --tools=Read --help` runs, an
		// unknown flag fails with "unknown option"), and `claude --help` printed "--tools <tools...>
		// Specify the list of available tools from the built-in set" when this was written, which
		// another run of 2.1.316 did not show. That Bash is really unavailable under --tools is NOT
		// proven by a run: an authenticated check was not allowed here. --allowedTools is only
		// pre-approval and leaves Bash available (spec section 4), so it is no restriction. The flag is
		// variadic, so the value is joined with "=" and commas.
		// pluginCacheReadRule stays: it only pre-approves a read, so it grants nothing when Read
		// is not in Tools, and --tools stays the one thing that decides what exists.
		args = append(args, "--tools="+strings.Join(l.Tools, ","))
	}
	if len(l.Deny) > 0 {
		// A permission rule (--disallowedTools), not a PreToolUse hook: it travels in the carrier to
		// any node and needs no file in the worktree, and a deny rule holds in auto mode. Joined with
		// "=" like --tools, because the flag is variadic and would take the next argument.
		args = append(args, "--disallowedTools="+strings.Join(l.Deny, ","))
	}
	if l.MCPConfig != "" {
		args = append(args, "--mcp-config", l.MCPConfig)
	}
	if l.SettingsFile != "" {
		args = append(args, "--settings", l.SettingsFile)
	}
	return args
}

// modelArgs are --model and --effort of l. The model of the profile goes before the native lane's.
func modelArgs(l LaunchSpec) []string {
	model := l.Model
	if model == "" && l.Native {
		model = "sonnet"
	}
	var args []string
	if model != "" {
		args = append(args, "--model", model)
	}
	if l.Effort != "" {
		args = append(args, "--effort", l.Effort)
	}
	return args
}

// NewCarrier validates l and builds the carrier for it. scratchDir is the scratchpad directory of
// the process that writes the carrier (scratch.Dir); empty: no variable.
func NewCarrier(l LaunchSpec, stateDir, scratchDir string, now time.Time) (Carrier, error) {
	if !uuidPattern.MatchString(l.SessionID) {
		return Carrier{}, fmt.Errorf("carrier: session id %q is not a UUID", l.SessionID)
	}
	if l.Mode != "start" && l.Mode != "resume" {
		return Carrier{}, fmt.Errorf("carrier: mode %q is neither start nor resume", l.Mode)
	}
	if !filepath.IsAbs(l.InstructionsFile) {
		return Carrier{}, fmt.Errorf("carrier: instructions file %q is not absolute", l.InstructionsFile)
	}
	if l.MCPConfig != "" && !filepath.IsAbs(l.MCPConfig) {
		return Carrier{}, fmt.Errorf("carrier: mcp config %q is not absolute", l.MCPConfig)
	}
	if err := checkOtel(l); err != nil {
		return Carrier{}, err
	}
	if strings.ContainsRune(l.Prompt, 0) {
		return Carrier{}, fmt.Errorf("carrier: prompt contains a NUL byte")
	}
	// The prompt is the last positional argument: claude would read "-x" as a flag.
	if strings.HasPrefix(l.Prompt, "-") {
		return Carrier{}, fmt.Errorf("carrier: prompt starts with %q", "-")
	}
	if !filepath.IsAbs(stateDir) {
		return Carrier{}, fmt.Errorf("carrier: state dir %q is not absolute", stateDir)
	}
	mode, err := carrierPermissionMode(l)
	if err != nil {
		return Carrier{}, err
	}
	unset, err := carrierUnset(l.Unset)
	if err != nil {
		return Carrier{}, err
	}
	allow, err := carrierAllow(l.Allow)
	if err != nil {
		return Carrier{}, err
	}
	args := append([]string{"--permission-mode", mode, "--strict-mcp-config", pluginCacheReadRule}, allow...)
	args = append(args, carrierOptionArgs(l)...)
	args = append(args, "--append-system-prompt-file", l.InstructionsFile)
	if l.Mode == "start" {
		args = append(args, "--session-id", l.SessionID)
	} else {
		args = append(args, "--resume", l.SessionID)
	}
	args = append(args, modelArgs(l)...)
	args = append(args, l.Prompt)
	version := CarrierVersion
	if len(unset) > 0 {
		version = CarrierVersionUnset
	}
	memoryMax, err := carrierMemoryMax(l.MemoryMaxGB)
	if err != nil {
		return Carrier{}, err
	}
	return Carrier{
		Version: version, Repo: l.Repo, Issue: l.Issue,
		SessionID: l.SessionID, Mode: l.Mode, Profile: l.Profile,
		Args:      args,
		Env:       carrierEnv(l, stateDir, scratchDir),
		Unset:     unset,
		MemoryMax: memoryMax,
		CreatedAt: now.UTC().Format(time.RFC3339),
	}, nil
}

// CarrierPath is <stateDir>/carriers/<workspaceID>.json on self (node ""), and
// <stateDir>/carriers/<node>/<workspaceID>.json on another node: two nodes can hand out the same
// workspace id.
func CarrierPath(stateDir, node, workspaceID string) string {
	if node == "" {
		return filepath.Join(stateDir, "carriers", workspaceID+".json")
	}
	return filepath.Join(stateDir, "carriers", node, workspaceID+".json")
}

// checkCarrierKey checks that the workspace id, and a node other than self, are safe file names.
func checkCarrierKey(node, id string) error {
	if !SafeID.MatchString(id) {
		return fmt.Errorf("carrier: workspace id %q is not a safe file name", id)
	}
	if node != "" && !SafeID.MatchString(node) {
		return fmt.Errorf("carrier: node %q is not a safe file name", node)
	}
	return nil
}

// WriteCarrier writes c atomically with mode 0600 and returns its path. On self (node "") it first
// makes the scratchpad directory of the carrier, private (claude would make it, but with a umask).
func WriteCarrier(stateDir, node, workspaceID string, c Carrier) (string, error) {
	if err := checkCarrierKey(node, workspaceID); err != nil {
		return "", err
	}
	if err := EnsureScratchDir(node, c); err != nil {
		return "", err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return "", err
	}
	path := CarrierPath(stateDir, node, workspaceID)
	if err := WriteFileAtomic(path, data); err != nil {
		return "", err
	}
	return path, nil
}

// RemoveCarrier deletes the carrier; a missing file is no error.
func RemoveCarrier(stateDir, node, workspaceID string) error {
	if err := checkCarrierKey(node, workspaceID); err != nil {
		return err
	}
	if err := os.Remove(CarrierPath(stateDir, node, workspaceID)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// EnsureScratchDir makes the CLAUDE_CODE_TMPDIR of a carrier for self (node ""), mode 0700.
func EnsureScratchDir(node string, c Carrier) error {
	dir := c.Env[tmpdirKey]
	if node != "" || dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("carrier: scratchpad directory: %w", err)
	}
	return nil
}

// ScratchDir is the scratchpad directory of this process for NewCarrier; "" when it cannot be
// told (no variable then). A directory that cannot be made does fail WriteCarrier and the spawn.
func ScratchDir() string {
	dir, err := scratch.Dir(os.Getenv)
	if err != nil {
		return ""
	}
	return dir
}
