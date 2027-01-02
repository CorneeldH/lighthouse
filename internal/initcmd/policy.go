package initcmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"

	"github.com/BurntSushi/toml"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/policy"
	"github.com/CorneeldH/lighthouse/internal/projectconfig"
)

// policyFetcher holds the git calls of the policy layer, so a test can replace them.
var policyFetcher = struct {
	latest func(policy.Source) (string, error)
	ensure func(cacheRoot string, src policy.Source, ref string) (string, error)
}{latest: policy.Latest, ensure: policy.Ensure}

// policyKeys is [policy] source and ref of lighthouse.toml.
type policyKeys struct{ source, ref string }

// planPolicy sets the [policy] keys policyTable wants in out. A repo without [policy], without
// --policy and without a host source to propose makes no git call.
func planPolicy(o Options, out []byte) ([]byte, error) {
	host := ""
	if o.Policy == "" && !o.Upgrade {
		var err error
		if host, err = config.HostPolicySource(o.HostTOML); err != nil {
			return nil, err
		}
	}
	t, err := policyTable(o, out, host)
	if err != nil || t == nil {
		return out, err
	}
	for _, kv := range t.Keys {
		if out, err = projectconfig.SetKey(out, t.Name+"."+kv.Key, kv.Value); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// policyTable returns the [policy] keys of lighthouse.toml that change, or nil. --policy always
// sets source and the newest ref; an existing [policy] moves ref to the newest commit only
// interactively or with --policy-update; a first init proposes hostSource. The ref that stays
// is fetched into the cache and its policy.toml read, or the run fails.
func policyTable(o Options, old []byte, hostSource string) (*projectconfig.Table, error) {
	cur, err := currentPolicy(old)
	if err != nil {
		return nil, err
	}
	want, err := wantedPolicy(o, cur, hostSource)
	if err != nil || want.ref == "" {
		return nil, err
	}
	if err := fetchPolicy(o.Err, want); err != nil {
		return nil, err
	}
	return changedPolicy(cur, want), nil
}

// currentPolicy reads [policy] of lighthouse.toml; a missing table is empty keys.
func currentPolicy(old []byte) (policyKeys, error) {
	var v struct {
		Policy struct {
			Source string `toml:"source"`
			Ref    string `toml:"ref"`
		} `toml:"policy"`
	}
	if _, err := toml.Decode(string(old), &v); err != nil {
		return policyKeys{}, fmt.Errorf("lighthouse.toml: [policy]: %w", err)
	}
	return policyKeys{v.Policy.Source, v.Policy.Ref}, nil
}

// wantedPolicy decides source and ref; an empty ref means no [policy] to fetch or write. Only a
// [policy] with both keys is a policy; with one of them it stays off and nothing is proposed.
func wantedPolicy(o Options, cur policyKeys, hostSource string) (policyKeys, error) {
	switch {
	case o.Policy != "":
		ref, err := latestRef(o.Policy)
		return policyKeys{o.Policy, ref}, err
	case cur.source != "" && cur.ref != "":
		return bumpedPolicy(o, cur), nil
	case cur.source != "" || cur.ref != "":
		return policyKeys{}, nil
	case hostSource != "":
		return hostPolicy(o.Err, hostSource), nil
	}
	return policyKeys{}, nil
}

// bumpedPolicy moves ref to the newest commit unless --yes stands without --policy-update.
// A source that cannot be reached keeps ref, with a notice.
func bumpedPolicy(o Options, cur policyKeys) policyKeys {
	if o.Yes && !o.PolicyUpdate {
		return cur
	}
	ref, err := latestRef(cur.source)
	if err != nil {
		_, _ = fmt.Fprintf(o.Err, "note: policy: newest commit of %s unknown, ref stays: %v\n", cur.source, err)
		return cur
	}
	return policyKeys{cur.source, ref}
}

// hostPolicy proposes the source of host.toml at its newest commit; an unreachable source is
// not proposed, with a notice.
func hostPolicy(w io.Writer, source string) policyKeys {
	ref, err := latestRef(source)
	if err != nil {
		_, _ = fmt.Fprintf(w, "note: policy: [policy] source of host.toml not proposed: %v\n", err)
		return policyKeys{}
	}
	return policyKeys{source, ref}
}

func latestRef(source string) (string, error) {
	src, err := policy.ParseSource(source)
	if err != nil {
		return "", err
	}
	return policyFetcher.latest(src)
}

// fetchPolicy makes sure the policy of k is in the cache and readable, and reports it.
func fetchPolicy(w io.Writer, k policyKeys) error {
	src, err := policy.ParseSource(k.source)
	if err != nil {
		return err
	}
	root := policy.CacheRoot(os.Getenv)
	if root == "" {
		return errors.New("policy cache: no absolute XDG_STATE_HOME or HOME")
	}
	dir, err := policyFetcher.ensure(root, src, k.ref)
	if err != nil {
		return err
	}
	if _, err := policy.Read(dir); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(w, "policy: %s@%s\n", k.source, k.ref[:12])
	return nil
}

// changedPolicy is the [policy] table of the keys want sets differently from cur, or nil.
func changedPolicy(cur, want policyKeys) *projectconfig.Table {
	t := projectconfig.Table{Name: "policy"}
	if want.source != cur.source {
		t.Keys = append(t.Keys, projectconfig.KV{Key: "source", Value: strconv.Quote(want.source)})
	}
	if want.ref != cur.ref {
		t.Keys = append(t.Keys, projectconfig.KV{Key: "ref", Value: strconv.Quote(want.ref)})
	}
	if len(t.Keys) == 0 {
		return nil
	}
	return &t
}
