package cli

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

// The security forge opens the repo init hands it, with the token labels use: no repo or no
// token is nil, so init reports the visibility as not readable instead of failing.
func TestSecurityForgeNeedsRepoAndToken(t *testing.T) {
	root := t.TempDir()
	none := func(string) string { return "" }
	withToken := func(name string) func(string) string {
		return func(k string) string {
			if k == name {
				return "tok"
			}
			return ""
		}
	}

	if f := securityForgeWith(newForgeOpener(withToken("GITHUB_TOKEN"), ""))(root, ""); f != nil {
		t.Errorf("forge = %#v without a repo, want nil", f)
	}

	o := newForgeOpener(none, "")
	o.tokenFallback = func(context.Context, string, string) string { return "" }
	if f := securityForgeWith(o)(root, "o/r"); f != nil {
		t.Errorf("forge = %#v without any token, want nil", f)
	}

	f := securityForgeWith(newForgeOpener(withToken("GITHUB_TOKEN"), ""))(root, "o/r")
	gh, ok := f.(*forge.GitHub)
	if !ok || f.Kind() != "github" || gh.Repo != "o/r" || gh.Token != "tok" {
		t.Errorf("forge = %#v, want a GitHub for o/r with the GITHUB_TOKEN", f)
	}
}

// forge.token_env in the lighthouse.toml of root names the only variable read, as for labels.
func TestSecurityForgeReadsTokenEnvOfRoot(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "lighthouse.toml"), []byte("[forge]\ntoken_env = \"WORK_GH\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	getenv := func(k string) string {
		switch k {
		case "WORK_GH":
			return "work"
		case "GITHUB_TOKEN":
			return "default"
		}
		return ""
	}
	gh, ok := securityForgeWith(newForgeOpener(getenv, ""))(root, "o/r").(*forge.GitHub)
	if !ok || gh.Token != "work" {
		t.Errorf("want a GitHub with the token of WORK_GH")
	}
}
