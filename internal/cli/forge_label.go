package cli

import (
	"context"
	"os"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/prbody"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// defaultLabelForge opens the forge for `init --labels`: tokens from the environment, then
// `gh auth token` for a GitHub repo (`glab auth git-credential get`, then `git credential
// fill` for a GitLab repo), and a GitHub API URL only when it is loopback.
func defaultLabelForge() func(root string) forge.Forge {
	o := newForgeOpener(os.Getenv, prbody.LoopbackAPIURL(os.Getenv(prbody.GitHubAPIURLEnv)))
	o.tokenFallback = forgeTokenFallback
	return labelForgeWith(o)
}

// labelForgeWith opens the forge of the lighthouse.toml that config.Path names. It returns nil
// when the forge cannot be opened (no configuration, no forge.repo, no token): init never fails
// on that, it prints the missing labels instead.
func labelForgeWith(o *forgeOpener) func(root string) forge.Forge {
	return func(string) forge.Forge {
		path, err := config.Path()
		if err != nil {
			return nil
		}
		repo, err := repoconfig.LoadFile(path)
		if err != nil || repo.Slug == "" {
			return nil
		}
		rf, err := o.forRepo(context.Background(), repo)
		if err != nil {
			return nil
		}
		return rf.Forge
	}
}

// defaultSecurityForge opens the forge for the security settings of init, with the same tokens
// and loopback rule as defaultLabelForge.
func defaultSecurityForge() func(root, repo string) forge.Forge {
	o := newForgeOpener(os.Getenv, prbody.LoopbackAPIURL(os.Getenv(prbody.GitHubAPIURLEnv)))
	o.tokenFallback = forgeTokenFallback
	return securityForgeWith(o)
}

// securityForgeWith opens the GitHub forge of repo (owner/name), the repo init already knows for
// its plan: on a first init the lighthouse.toml that labelForgeWith reads does not exist yet. The
// token is the one labels use, forge.token_env of the lighthouse.toml in root when it names one.
// It returns nil without a repo or a token: init then says the visibility is not readable.
func securityForgeWith(o *forgeOpener) func(root, repo string) forge.Forge {
	return func(root, repo string) forge.Forge {
		if repo == "" {
			return nil
		}
		r := repoconfig.Repo{Slug: repo, Kind: "github", TokenEnv: repoconfig.LenientTokenEnv(root)}
		rf, err := o.forRepo(context.Background(), r)
		if err != nil {
			return nil
		}
		return rf.Forge
	}
}
