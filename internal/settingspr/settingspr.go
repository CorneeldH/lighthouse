// Package settingspr shows and changes the settings of a repository in three layers:
// lighthouse.toml, the stand per component, and host.toml of this machine. A change to the
// repository becomes a branch and a pull request; a change to host.toml is written directly.
// The CLI and the serve endpoints call the same functions.
package settingspr

import (
	"sync"
	"time"
)

// Layer names where a setting lives.
type Layer string

// The three layers of a setting.
const (
	LayerProject Layer = "lighthouse.toml"
	LayerStand   Layer = "stand"
	LayerHost    Layer = "host.toml"
)

// Row is one setting as the UI and `config --all --json` show it.
type Row struct {
	Layer Layer  `json:"layer"`
	Key   string `json:"key"`
	// Kind is "str", "int", "bool", "float", "choice", "list[str]", "list[int]", "table" or
	// "unknown".
	Kind     string `json:"kind"`
	Active   any    `json:"active"`   // the value in effect; nil when the key is not set
	Proposed any    `json:"proposed"` // the value on the settings branch; nil without a proposal
	// State is "active", "local" (on the branch, no PR yet), "pr-open", "merged" or "closed".
	State    string   `json:"state"`
	Editable bool     `json:"editable"`
	Reason   string   `json:"reason"`  // why the UI cannot edit the row; "" when Editable
	CLI      string   `json:"cli"`     // the command that does change it, when there is one
	Choices  []string `json:"choices"` // the allowed values of kind "choice"
}

// Settings is every row of one repository plus the state of its settings branch.
type Settings struct {
	Repo      string      `json:"repo"`
	Available bool        `json:"available"`
	Reason    string      `json:"reason"` // why the repository is not available
	Rows      []Row       `json:"rows"`
	Branch    BranchState `json:"branch"`
	CheckedAt time.Time   `json:"checked_at"` // when the branch and PR state were last looked at
}

// BranchState is the settings branch of a repository.
type BranchState struct {
	Exists bool    `json:"exists"`
	Name   string  `json:"name"`
	Ahead  int     `json:"ahead"` // commits ahead of the default branch
	PR     *PRInfo `json:"pr"`
	// PackOK is the outcome of the last pack proof; false with an empty PackReason means no
	// proof is known.
	PackOK     bool   `json:"pack_ok"`
	PackReason string `json:"pack_reason"`
}

// PRInfo is the pull request of the settings branch.
type PRInfo struct {
	Number int    `json:"number"`
	State  string `json:"state"`
	URL    string `json:"url"`
	// The struct-wide override makes the type nullable in the schema (BranchState.PR is nil
	// without a pull request); huma panics on nullable:"true" on an object field.
	_ struct{} `nullable:"true"`
}

// Cached is what serve last learned about the settings round of one repository: its pull
// request, when it looked, and the outcome of the last pack proof.
type Cached struct {
	PR         *PRInfo
	CheckedAt  time.Time
	PackOK     bool
	PackReason string
}

// StatusCache holds a Cached per repository slug; it is safe for concurrent use. Set, CreatePR
// and the refresher of serve write it, Read reads it.
type StatusCache struct {
	mu    sync.Mutex
	items map[string]Cached
}

// Get is the entry of slug, and false when there is none.
func (c *StatusCache) Get(slug string) (Cached, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.items[slug]
	return v, ok
}

// Put replaces the entry of slug.
func (c *StatusCache) Put(slug string, v Cached) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.items == nil {
		c.items = map[string]Cached{}
	}
	c.items[slug] = v
}

// update changes the entry of slug with change, under the lock; a nil cache does nothing.
func (c *StatusCache) update(slug string, change func(*Cached)) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.items == nil {
		c.items = map[string]Cached{}
	}
	v := c.items[slug]
	change(&v)
	c.items[slug] = v
}
