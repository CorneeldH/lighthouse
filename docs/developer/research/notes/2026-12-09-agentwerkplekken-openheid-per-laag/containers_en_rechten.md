# Container isolation and permission models in agent workplaces, compared to lighthouse's direction

State as of 2026-12-09. Scope: the isolation unit, the permission model and the openness of agent
workplaces and orchestrators, against the lighthouse direction: runs in containers with broad
autonomy inside, special agents for elevated rights (workflow push, forge write, secrets), and
strategy constraint S5 "no own sandbox: podman, systemd and Unix permissions suffice".

Lighthouse baseline used for the comparison (internal sources, read-only):

- S5 is listed under "Bewust niet" and points at the Isolatie milestone — [strategie.md](../../../../../docs/developer/strategie.md).
- Milestone 15 "Isolatie: runs zonder toegang tot geheimen van de host" (open, "in shaping"). Its problem
  statement: `software` runs share one rootless podman devcontainer under the user's UID; nobody has
  checked whether a run can read the `gh` keyring token (scope `workflow`), the workplace env-file or
  another secret; a run sees the worktrees of other runs; tools are missing in the container so gates
  skip silently. First direction: trim mounts to the worktree plus what a run needs; a fine-grained
  run token without *Workflows* permission, the workflow token and the #396 pusher stay on the host;
  a separate Unix user only where the container does not suffice; a canary run that tries to read a
  host secret and must fail. No-go: "Geen eigen sandbox-techniek bouwen; podman, systemd en
  Unix-rechten volstaan." Open: container per run or shared container; separate Unix user; how the
  container gets its own Claude/codex login — `gh api repos/CorneeldH/lighthouse/milestones/15`.
- Today a run starts with `--permission-mode auto`, `--strict-mcp-config` and a fixed `--allowedTools`;
  a scheduled run gets `unset` of `GH_TOKEN`, `GITHUB_TOKEN`, `GITLAB_TOKEN` and `token_env`. The doc
  states "Geen isolatie van credentials op de lokale werkplek": `env -u` removes only the variables,
  the agent runs as the same user as the tick and can read `gh`'s `hosts.yml`, git credentials and
  `/proc` — [workplace.md](../../../../../docs/workplace.md).
- The local adapter: "De run heeft dus de rechten van de dispatcher: wie `GH_TOKEN` heeft, heeft ze
  ook in `claude`." — [workplace.md](../../../../../docs/workplace.md).
- The workflow pusher (#396) already runs each reviewer under `bwrap` and refuses with
  `COULD NOT CHECK: bwrap is not on PATH; no reviewer runs without a sandbox` — `internal/pusher/review.go:101-103`.
  The #396 spec lists "een harde grens tegen een run die het token bewust zoekt (mounts van de
  devcontainer, een eigen Unix-gebruiker)" as a non-goal for a separate issue — [#396 spec](../../../../../docs/developer/planning/specs/2026-11-16-issue-396-workflow-pusher-design.md).
- The local-workplace spec rejected "een container per run" because one acceptance criterion was
  "zonder `podman`" — [werkplek zonder kenn-forge](../../../../../docs/developer/planning/specs/2026-11-07-werkplek-zonder-kenn-forge-design.md).

Prior profiles of Kenn Forge, T3 Code, Orca and the alternatives are in
[de eerdere notities](../2026-12-09-agentwerkplekken-en-lighthouse-strategie/); this file adds only the isolation and
permission layer.

## Per tool: isolation unit, runtime, rootless podman

### Takeaway
The field splits in three: worktree-only tools (T3 Code, Orca local, Agent Orchestrator, Archon,
Multica, Kenn Forge workspaces), container tools that assume Docker (Sculptor, OpenHands, Paseo
image, GitLab Duo runners, Claude Code devcontainer) and VM/microVM tools (Docker Sandboxes, Claude
Code cloud, Copilot cloud agent, Orca cloud VM recipes, Coder with gVisor/Kata). Explicit rootless
podman support is rare; the only first-party rootless podman driver found is NVIDIA OpenShell. Kenn
Forge devboxes isolate per Linux account, not per container.

### Cited Findings
- **Kenn Forge workspaces**: each workspace is a git worktree from a Forge-managed bare clone; Forge strips tokens from agent environments and applies per-agent `env` on top — [configuration.md](https://github.com/kenn-io/forge/blob/main/docs/configuration.md), [workspace-apis.md](https://github.com/kenn-io/forge/blob/main/context/workspace-apis.md).
- **Kenn Forge devboxes**: a shared Linux machine that holds worktrees, tools, agent processes and tmux sessions; "is not a container sandbox"; "Each developer gets a separate non-root Linux account", with no sudo or privileged supplementary groups; Codex needs the distribution's `bubblewrap` package — [devboxes.md](https://github.com/kenn-io/forge/blob/main/docs/devboxes.md).
- **Kenn Forge fleet**: "Keep each repository, worktree, process, and tmux session on the machine that runs it"; "Run federation only inside one operator-controlled private network"; an activated hub and its spokes "share one administrative trust domain"; no containers, podman or devcontainers mentioned — [federated-fleet.md](https://github.com/kenn-io/forge/blob/main/docs/federated-fleet.md).
- **T3 Code**: worktree per thread with setup/settle/cleanup scripts (`t3.json`); an issue "On-demand cloud task environments through an external sandbox broker" (#14793) closed as completed on 2026-10-02, but no user doc for it found — [issue #14793](https://github.com/pingdotgg/t3code/issues/14793) (from prior notes `t3_code.md`).
- **Orca**: run modes Local / SSH target / Remote Orca Server / Cloud VM; per-workspace Cloud VM recipes with your own provider; "Orca does **not** sell managed VPS hosting"; no official container image yet (#38800) — [Ways to run](https://orca.dev/docs/ways-to-run), [#38800](https://github.com/stablyai/orca/issues/38800) (from prior notes `orca.md`).
- **Agent Orchestrator (Orchestrator.inc)**: "every task gets its own agent, branch, and worktree"; optional hosted cloud workspaces ("The code, worktrees, and agents all live in the cloud"); self-hosted remote on "your own Linux VM" is experimental; the README does not describe a container isolation layer — [README](https://github.com/OrchestratorInc/agent-orchestrator).
- **Archon**: every workflow run gets its own git worktree under `~/.archon/workspaces/{owner}/{repo}/worktrees/{branch}`; a Docker image ships Claude Code — [README](https://raw.githubusercontent.com/coleam00/Archon/HEAD/README.md), [DeepWiki](https://deepwiki.com/coleam00/Archon/5.1-isolationresolver-and-worktreeprovider) (third-party summary).
- **Multica**: a local daemon detects agent CLIs and registers them as runtimes ("your laptop, or a cloud box"); isolation in the docs is per workspace (organizational), no container or sandbox around agent processes found — [CLI_AND_DAEMON.md](https://raw.githubusercontent.com/multica-ai/multica/HEAD/CLI_AND_DAEMON.md), [README](https://raw.githubusercontent.com/multica-ai/multica/HEAD/README.md).
- **Paseo**: the official image runs the daemon as a non-root user, and agents it launches run under that user; "The container is the isolation boundary for agents"; the image bundles no agent CLIs (add them in a child image) — [docker.md](https://raw.githubusercontent.com/getpaseo/paseo/main/docs/docker.md).
- **Sculptor (Imbue)**: each agent runs in its own Docker container; requires Docker 27+; relies on frequent `docker commit` snapshots, slow with containerd storage; supports dev containers but not Nix-based dev container images — [docs.imbue.com containers](https://docs.imbue.com/features/containers), [Docker configuration](https://docs.imbue.com/getting-started/docker-configuration). No podman support found.
- **container-use (Dagger)**: "Each agent gets a fresh container in its own git branch", exposed as MCP; README says archived and unmaintained — [README](https://github.com/dagger/container-use).
- **OpenHands**: sandbox providers Docker (default, "Runs the agent server inside a Docker container"), process ("No container isolation") and remote (managed deployments); the env knob may still be `RUNTIME` — [runtimes overview](https://docs.openhands.dev/openhands/usage/runtimes/overview). OpenHands Enterprise runs each agent in a containerized sandbox in your VPC or on-prem cluster — [OpenHands blog, 2026-07-22](https://www.openhands.dev/blog/agent-sandboxing-what-openai-got-wrong-with-the-huggingface-hack). No podman/`DOCKER_HOST` statement found.
- **Coder**: workspaces are the sandbox; kernel isolation options are VMs, gVisor, Kata Containers and AWS Nitro Sandboxes; "Containers share the node's kernel, so a kernel exploit can escape to the node"; the page is Kubernetes-centred (RuntimeClass); Kata needs bare metal or nested virtualization — [sandbox agents](https://coder.com/docs/@main/templates/extending-templates/sandbox-agents).
- **Claude Code**: isolation options are the sandboxed Bash tool, the sandbox runtime (`srt`, whole process, no Docker), a dev container (Docker), a custom container (any Docker/OCI image), a VM (incl. Firecracker), and cloud sessions in an Anthropic-managed VM — [sandbox environments](https://code.claude.com/docs/en/sandbox-environments). Linux sandboxing uses `bubblewrap` and `socat` — [sandboxing](https://code.claude.com/docs/en/sandboxing). Bubblewrap inside an unprivileged container fails to mount `/proc`; `enableWeakerNestedSandbox: true` is the fix, "only when the outer container already provides the isolation boundary you need" — [sandboxing](https://code.claude.com/docs/en/sandboxing).
- **Codex CLI**: on Linux/WSL2 it uses `bwrap` ("Codex uses the first `bwrap` executable it finds on `PATH`"), with a bundled fallback that needs unprivileged user namespaces; macOS uses Seatbelt — [sandboxing](https://learn.chatgpt.com/docs/sandboxing).
- **Copilot cloud agent**: runs on a GitHub Actions runner or a cloud sandbox — [firewall](https://docs.github.com/en/copilot/how-tos/use-copilot-agents/coding-agent/customize-the-agent-firewall). Self-hosting is ARC-only; persistent runners are not recommended; the native firewall is not compatible with self-hosted runners — [customize the environment](https://docs.github.com/en/copilot/how-tos/use-copilot-agents/coding-agent/customize-the-agent-environment), [ARC with DinD](https://github.github.com/gh-aw/guides/arc-dind-copilot-agent/).
- **GitLab Duo Agent Platform**: remote flows run on a GitLab Runner; bring-your-own runners need the `gitlab--duo` tag and an executor that supports Docker images (docker, docker-autoscaler, kubernetes); the sandbox activates on a compatible image that contains Anthropic Sandbox Runtime (SRT); without SRT on a custom image no network restrictions apply — [environment sandbox](https://docs.gitlab.com/user/duo_agent_platform/environment_sandbox/), [flow execution](https://docs.gitlab.com/user/duo_agent_platform/flows/execution). Older docs instead said any custom image skips the sandbox; sources conflict by version.
- **Docker Sandboxes**: each agent in a microVM with its own kernel; "The primary trust boundary is the microVM"; the agent has full control inside, including sudo — [security](https://docs.docker.com/ai/sandboxes/security/).
- **NVIDIA OpenShell**: compute drivers `docker`, `podman` ("rootless Linux workstations without a Docker daemon"; Podman 5.x, cgroups v2, `systemctl --user start podman.socket`), `vm` (KVM, "VM sandboxes have no network interface"), `kubernetes` — [OpenShell runtimes](https://docs.nvidia.com/openshell/latest/how-it-works/sandboxes/runtimes).
- **gVisor**: MAGI demo runs each agent as a Docker container with `--runtime=runsc`; all examples use Docker; gVisor is "necessary, but not sufficient" — [gVisor blog, 2026-04-15](https://gvisor.dev/blog/2026/04/15/magi-multi-agent-gvisor-isolation).
- **Rootless podman with devcontainers** works with workarounds: `--userns=keep-id` maps the host UID inside the container, set via `runArgs` or a `dockerPath` wrapper, plus `updateRemoteUserUID: false`; a Podman issue says you must choose between `userns=auto` for all containers and `keep-id` — [zenn.dev guide](https://zenn.dev/musou1500/articles/21cba817accce6?locale=en), [podman-troubleshooting(7)](https://manpages.debian.org/testing/podman/podman-troubleshooting.7.en.html) (community sources, not devcontainer CLI docs).

### Inferences
- Worktree is the universal floor; it isolates files, not processes or credentials. Every tool that offers a real boundary delegates it to Docker, a VM or a cloud runner.
- "Rootless podman" is a first-class target in only one product found (OpenShell). For the rest, podman is possible only where the tool speaks to a Docker-compatible socket or accepts a plain OCI image; none of the coding-workplace tools document that.
- Kenn Forge devboxes are the closest match to S5 in spirit: Unix accounts plus a broker, no container. Lighthouse's own milestone already considers both (container and separate Unix user).

### Gaps
- Sculptor, Paseo and OpenHands with podman (via `podman.socket` as `DOCKER_HOST`): no documentation found; untested.
- Orca Cloud VM recipe details (which isolation inside the VM, which credentials) were not re-checked here.
- T3 Code's external sandbox broker: closed issue, no user docs; whether it shipped is unclear.
- Agent Orchestrator's container adapter (named in prior notes) is not described in the current README; `docs/self-hosted-remote.md` was not read.

## Permission model: who decides, per run or role, privileged special agents

### Takeaway
Three layers recur: (1) harness permission rules and modes (Claude Code, Codex), (2) an OS or
container boundary with an egress allowlist, and (3) credential scoping outside the sandbox. The
mature pattern for "special agents" is not a more trusted agent in the same sandbox but a separate
job or process that holds the write credential (Copilot's push-only credential, gh-aw's read-only
agent job vs safe-outputs, Kenn Forge's broker, Claude Code cloud's GitHub proxy, Docker Sandboxes'
header-injecting proxy). Per-role configuration exists in Coder (immutable sandbox profiles), gh-aw
(per-job broker policy) and Codex (permission profiles); most desktop workplaces offer only a
per-session permission mode.

### Cited Findings
- **Claude Code layers**: "Sandboxing, permission rules, and permission modes are complementary layers"; permission rules decide whether a tool runs, the sandbox restricts what a running process can reach "regardless of what the model chose to run" — [sandboxing](https://code.claude.com/docs/en/sandboxing).
- Claude Code sandbox defaults: writes only to the working directory, temp and added dirs; reads "the entire computer, except certain denied directories", including `~/.ssh` unless denied; writes to `.claude/settings*.json`, `.mcp.json` and shell startup files are denied; "A sandboxed command has no direct route to the network" — a proxy checks hostnames against `network.allowedDomains` — [sandboxing](https://code.claude.com/docs/en/sandboxing).
- Claude Code credential keys: `sandbox.credentials.envVars` with mode `deny`, or `mask`, which substitutes a per-session sentinel and the proxy applies the real value — [sandboxing](https://code.claude.com/docs/en/sandboxing).
- Claude Code escape hatch: Claude may retry with `dangerouslyDisableSandbox`; in auto mode a classifier decides; `allowUnsandboxedCommands: false` makes Claude Code ignore it; `excludedCommands` run "with your full access" — [sandboxing](https://code.claude.com/docs/en/sandboxing).
- Claude Code unattended guidance: "Always run `--dangerously-skip-permissions` sessions inside a container, a VM, or the sandbox runtime"; auto mode's classifier "is a per-action control, not an isolation boundary"; the sandboxed Bash tool alone "is not sufficient for fully unattended runs in either mode"; Claude Code refuses the skip flag as root — [sandbox environments](https://code.claude.com/docs/en/sandbox-environments).
- Claude Code devcontainer warning: with `--dangerously-skip-permissions`, "dev containers do not prevent a malicious project from exfiltrating anything accessible inside the container, including the Claude Code credentials stored in `~/.claude`"; "Avoid mounting host secrets such as `~/.ssh` … prefer repository-scoped or short-lived tokens"; the reference container adds `NET_ADMIN`/`NET_RAW` for `init-firewall.sh`; policy in `/etc/claude-code/managed-settings.json` can be removed by anyone with repo write access — [devcontainer](https://code.claude.com/docs/en/devcontainer).
- Claude Code cloud sessions: "a separate proxy holds your GitHub token outside the sandbox while issuing scoped credentials for repository access inside it"; self-hosted environments leave isolation, egress and git credentials to the operator — [sandbox environments](https://code.claude.com/docs/en/sandbox-environments).
- **Codex**: sandbox modes `read-only`, `workspace-write`, `danger-full-access`; approval policies `on-request`, `never`; `approvals_reviewer` = `user` or `auto_review`; `sandbox_workspace_write.writable_roots`; named permission profiles in `config.toml` selectable via `/permissions`; rules allow/prompt/forbid command prefixes — [sandboxing](https://learn.chatgpt.com/docs/sandboxing).
- Codex cloud: "By default, Codex blocks internet access during the agent phase"; setup scripts run with internet; per-environment allowlist; optional restriction to `GET`, `HEAD`, `OPTIONS` — [internet access](https://learn.chatgpt.com/docs/cloud/internet-access).
- **Copilot cloud agent**: "only has the ability to push to a single branch" (the PR branch or a new `copilot/` branch); "can only perform simple push operations", no direct `git push`; only users with write access can trigger it; "Workflows are not triggered until Copilot cloud agent's code is reviewed"; it cannot approve or merge its own PR; internet access restricted — [risks and mitigations](https://docs.github.com/en/copilot/concepts/agents/coding-agent/risks-and-mitigations). Firewall: org owners set the firewall, recommended allowlist and custom rules; org entries cannot be removed at repo level; it covers Bash-started processes but "does not apply directly to other MCP servers" nor setup steps; "Sophisticated attacks may bypass the firewall" — [firewall](https://docs.github.com/en/copilot/how-tos/use-copilot-agents/coding-agent/customize-the-agent-firewall).
- **gh-aw Token Broker spec v2.0.0 (2026-11-19, experimental draft)**: trades a GitHub Actions OIDC token for a short-lived credential; "removes the need to distribute long-lived capability credentials"; GitHub-tool consumers get read-only installation tokens; safe-output consumers get only the permissions their approved effects need, with reader and writer as separate policy entries; the shared `github-app` capability name "MUST NOT authorize credential reuse between these job contexts"; scope, repos, permissions and lifetime come "from enrolled policy, never from caller-selected scope fields"; no PAT fallback; implementation is partial — [token broker spec](https://github.github.com/gh-aw/specs/token-broker-specification/).
- **Kenn Forge devbox broker**: runs under its own service account, which alone reads the GitHub App private key; "Development accounts receive short-lived tokens"; "The broker requests a GitHub App installation token scoped to that single repository"; read for clone/fetch, write adds push; tokens go to git via a helper, cached in memory, re-checked per request; the broker listens only on a local Unix socket; App permissions include Contents, Workflows and Pull requests read/write; branch protection must come from rulesets; "Your personal GitHub credentials stay on the controller"; "Administrators can read account data and installed agent credentials" — [devboxes.md](https://github.com/kenn-io/forge/blob/main/docs/devboxes.md).
- **GitHub App installation tokens**: "will expire after 1 hour"; `repositories`/`repository_ids` and `permissions` in the request narrow the token; "cannot be granted permissions that the app was not granted" — [GitHub docs](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/generating-an-installation-access-token-for-a-github-app).
- **OpenHands**: a security analyzer plus a confirmation policy (`AlwaysConfirm`, `NeverConfirm`, `ConfirmRisky` default); `LLMSecurityAnalyzer` is the default analyzer; both must be configured; `conversation.execute_tool()` bypasses them — [SDK security guide](https://docs.openhands.dev/sdk/guides/security). OpenHands argues "The safest sandbox design does not give an agent any outbound network path at all, even through a proxy", recommends human approval for secret access, outbound requests, package changes and pushes, and to "mount only the credentials and filesystem paths the agent legitimately needs" — [OpenHands blog](https://www.openhands.dev/blog/agent-sandboxing-what-openai-got-wrong-with-the-huggingface-hack).
- **Coder**: sandbox = kernel + network + secrets isolation, each a template building block; profiles set RuntimeClass, allowed hosts and token scopes; immutable after creation ("Coder rejects any later build that changes an immutable parameter"); Coder Agents could still pick a looser profile unless options are restricted by group; "An agent can use any credential it can read"; `api_key_scope = "no_user_data"` stops the workspace token from fetching the owner's git key; just-in-time credentials (Vault STS) expire; AI Gateway, service accounts and audit logs are Premium — [sandbox agents](https://coder.com/docs/@main/templates/extending-templates/sandbox-agents). AI Bridge was renamed AI Gateway and Agent Boundaries renamed Agent Firewall — [Coder blog](https://coder.com/blog/launch-dec-2025-agent-boundaries).
- **Docker Sandboxes**: "API keys are injected into HTTP headers by the host-side proxy"; "The raw credential values never enter the VM"; outbound TCP via the host proxy, deny-by-default, rules via `sbx policy ls`; local stdio MCP servers run on the host with host permissions — [security](https://docs.docker.com/ai/sandboxes/security/).
- **GitLab Duo flows**: network isolation checks outbound requests against an allowlist, by default only the GitLab instance; an option "Don't run flows when the sandbox is unavailable" enforces it, otherwise only a CI log warning — [environment sandbox](https://docs.gitlab.com/user/duo_agent_platform/environment_sandbox/).
- **gVisor MAGI**: "credentials can live outside the core sandbox", and the policy engine should sit outside it so the agent cannot weaken its own policies — [gVisor blog](https://gvisor.dev/blog/2026/04/15/magi-multi-agent-gvisor-isolation).
- **Paseo**: the SDK passes Claude `settings` with `permissions` (allow/ask/deny) and a nested `sandbox` — [provider options](https://paseo.sh/docs/sdk/provider-options).
- **Orca**: permission modes Manual, Auto or Yolo for new Claude/Codex sessions; orchestrator can `approve`/`deny` worker permission prompts — [Orchestration doc](https://orca.dev/docs/cli/orchestration) (from prior notes `orca.md`).
- **Agent Orchestrator**: approval requests reach the phone; `gh auth login` "still needs a person" — [README](https://github.com/OrchestratorInc/agent-orchestrator).

### Inferences
- "Broad autonomy inside, special agents for elevated rights" is the mainstream design, but the industry implements the special agent as a *separate credential holder* (proxy, broker, second job), not as a second LLM agent with more rights. Copilot and gh-aw even keep the writer non-agentic (safe outputs) or narrow (single branch push). Lighthouse's workflow pusher (#396), with a deterministic gate plus bwrapped reviewers, already fits this pattern.
- Per-role scoping is easiest with GitHub App installation tokens: one App per role (or one App with per-request `permissions`), minted per run for one repo, 1 hour. A fine-grained PAT per role (the milestone's first direction) is static and long-lived by comparison.
- The Claude Code harness permission mode is a weak boundary for unattended runs per Anthropic's own docs; lighthouse's `--permission-mode auto` needs the container to carry the real boundary.
- Anthropic's devcontainer warning applies directly: the Claude login in `~/.claude` (lighthouse's `claude-state` volume) is readable by any run in the shared container.

### Gaps
- Copilot cloud agent's exact token mechanism (how "simple push operations" are mediated) is not documented publicly.
- How Kenn Forge's own `[[agents]]` launch (not devboxes) isolates credentials beyond stripping env tokens was not found.
- OpenHands V1 per-role or per-agent sandbox policy beyond the analyzer/confirmation pair: not found.

## How open and configurable; lock-in

### Takeaway
The open, portable layer is devcontainer.json plus OCI images, and the harness-level settings of
Claude Code (`sandbox.*`, managed settings) and Codex (`config.toml` profiles). Hosted options
(Copilot cloud agent, Claude Code cloud, Codex cloud, Agent Orchestrator cloud, Docker Sandboxes)
bind isolation to the vendor runtime. Tools that delegate to Docker are portable in format but often
Docker-specific in practice (Sculptor needs Docker 27 and its storage driver).

### Cited Findings
- Claude Code installs into "any dev container" via the Dev Container Feature; works with any tool that supports the Dev Containers spec — [devcontainer](https://code.claude.com/docs/en/devcontainer). Custom container: "any Docker or OCI container image with your own network policies, mounted volumes, and seccomp profiles" — [sandbox environments](https://code.claude.com/docs/en/sandbox-environments).
- `@anthropic-ai/sandbox-runtime` (`srt`) is an open source package; config in `~/.srt-settings.json`; a beta research preview whose "configuration format may change"; on Linux it applies write grants only to existing paths and builds the deny list once at launch — [sandbox environments](https://code.claude.com/docs/en/sandbox-environments).
- Only the built-in Bash sandbox is enforced by Claude Code itself; dev containers are "a convention rather than an enforcement boundary" — [sandbox environments](https://code.claude.com/docs/en/sandbox-environments).
- GitLab Duo uses Anthropic's SRT as its sandbox inside runner images — [environment sandbox](https://docs.gitlab.com/user/duo_agent_platform/environment_sandbox/).
- Copilot cloud agent: self-host only via ARC (Kubernetes); firewall unavailable on self-hosted runners — [customize the environment](https://docs.github.com/en/copilot/how-tos/use-copilot-agents/coding-agent/customize-the-agent-environment).
- Claude Code cloud sessions require a Claude subscription; self-hosted environments shift isolation to the operator — [sandbox environments](https://code.claude.com/docs/en/sandbox-environments).
- Coder: open core; the sandbox building blocks are templates (Terraform) on your infra; AI Gateway, service accounts, audit logs are Premium — [sandbox agents](https://coder.com/docs/@main/templates/extending-templates/sandbox-agents).
- OpenShell: open compute-driver model incl. rootless podman — [OpenShell runtimes](https://docs.nvidia.com/openshell/latest/how-it-works/sandboxes/runtimes).
- Paseo: bring-your-own image (child image adds agent CLIs) — [docker.md](https://raw.githubusercontent.com/getpaseo/paseo/main/docs/docker.md). Sculptor: bring-your-own devcontainer, Docker only — [docs.imbue.com](https://docs.imbue.com/features/containers).
- gh-aw token broker: protocol is a spec, "does not define a public minting API or provide a server implementation", and is tied to GitHub Actions OIDC — [token broker spec](https://github.github.com/gh-aw/specs/token-broker-specification/).

### Inferences
- Lock-in risk is low at the devcontainer/OCI layer and at the GitHub App layer; it is high only if isolation is bought as a hosted runtime. Lighthouse's S5 avoids that by construction.
- SRT is a candidate *existing* tool that fits S5's spirit (no own sandbox tech; bubblewrap underneath), and lighthouse already uses bwrap directly in the pusher. Whether "bwrap/SRT" counts as allowed under S5 ("podman, systemd en Unix-rechten") is a wording question for the user, not a technical one.

### Gaps
- The license and governance of NVIDIA OpenShell and its support for Claude Code/Codex were not verified.
- No public spec found for a harness-neutral "agent permission profile" format; each harness has its own.

## Fit with "podman + systemd + Unix permissions, no own sandbox"; what lighthouse must still build

### Takeaway
No orchestrator delivers lighthouse's target out of the box on rootless podman with role-based
credentials. The best-fitting building blocks are: a per-run rootless podman container from a
devcontainer.json/OCI image (Claude Code's reference devcontainer as template, with
`--dangerously-skip-permissions` or `auto` inside), a systemd user unit per run, and a credential
broker modelled on Kenn Forge's devbox broker / gh-aw's token broker that mints per-role GitHub App
installation tokens on a Unix socket outside the container. Lighthouse would still build the role
policy and the broker glue itself (thin, on standard primitives), the canary, and the egress policy.

### Cited Findings
- Kenn Forge's devbox design (separate non-root accounts, broker under its own service account, Unix socket, per-repo App tokens, no container) is the closest published design to "systemd + Unix permissions" — [devboxes.md](https://github.com/kenn-io/forge/blob/main/docs/devboxes.md).
- Anthropic: run unattended sessions in a container/VM/`srt`; avoid mounting host secrets; prefer short-lived repo-scoped tokens — [devcontainer](https://code.claude.com/docs/en/devcontainer), [sandbox environments](https://code.claude.com/docs/en/sandbox-environments).
- Anthropic and Docker both keep the forge/API credential in a host-side proxy rather than inside the sandbox — [sandbox environments](https://code.claude.com/docs/en/sandbox-environments), [Docker Sandboxes security](https://docs.docker.com/ai/sandboxes/security/).
- gh-aw separates reader and writer credentials per job, scopes from server policy only — [token broker spec](https://github.github.com/gh-aw/specs/token-broker-specification/).
- Coder makes the sandbox profile immutable per workspace and warns an agent could pick a looser profile — [sandbox agents](https://coder.com/docs/@main/templates/extending-templates/sandbox-agents).
- Rootless podman runtime drivers exist (OpenShell `podman` via `podman.socket`) — [OpenShell runtimes](https://docs.nvidia.com/openshell/latest/how-it-works/sandboxes/runtimes).
- OpenHands: egress through a proxy is still attack surface; prefer no outbound path plus internal mirrors — [OpenHands blog](https://www.openhands.dev/blog/agent-sandboxing-what-openai-got-wrong-with-the-huggingface-hack).
- Containers share the host kernel; gVisor/Kata/VMs add kernel isolation — [Coder sandbox agents](https://coder.com/docs/@main/templates/extending-templates/sandbox-agents); gVisor "necessary, but not sufficient" — [gVisor blog](https://gvisor.dev/blog/2026/04/15/magi-multi-agent-gvisor-isolation).

### Inferences
- **Fit ranking for S5** (best first):
  1. *Own composition* on rootless podman + systemd user units + devcontainer.json image (Claude Code reference devcontainer as base). Fully within S5. This is what milestone 15 already sketches.
  2. *Kenn Forge devbox pattern* (Unix account per role + broker). Within S5 without containers; matches the milestone's "aparte Unix-gebruiker" option, at the cost of separate Claude/codex logins per account (a risk the milestone names).
  3. *NVIDIA OpenShell* with the `podman` driver: the only found product with first-class rootless podman, but adds a gateway/supervisor layer — arguably "sandbox technology" S5 excludes.
  4. Docker-bound tools (Sculptor, Paseo image, OpenHands, container-use): format-compatible (OCI, devcontainer) but not documented for podman; adoption would mean a Docker daemon or an untested `podman.socket` shim.
  5. Hosted runtimes (Copilot cloud agent, Claude Code cloud, Codex cloud, Docker Sandboxes, Agent Orchestrator cloud): conflict with S5 and with running on own hosts.
- **What lighthouse must still build** (none of it new sandbox tech):
  - A role table: run (contents + PR write on one repo, no Workflows), workflow pusher (Workflows write, host only), merger, scheduled/read-only (no token). Map each role to a GitHub App permission set; mint installation tokens with `repository_ids` + `permissions` per run, 1 hour.
  - A broker on a Unix socket owned by a separate user (or the tick), reachable from the container only for the run's own role, delivering tokens through a git credential helper, never via env or mount. This replaces `env -u` and the fine-grained PAT idea. GitLab has no equivalent of App installation tokens in the found sources; that path stays open.
  - Per-run container instead of the shared one (removes the "run sees other runs' worktrees" problem): mounts = worktree + a per-run Claude state dir; no `~/.config/gh`, no keyring, no D-Bus, no env-file.
  - The Claude/codex model login inside the container: either a per-container `CLAUDE_CODE_OAUTH_TOKEN`/API key (readable by the run, per Anthropic's warning) or a host-side header-injecting proxy, as Docker Sandboxes and Claude Code `mask` mode do. Claude Code's `sandbox.credentials` `mask` mode is the in-harness option.
  - Egress: an allowlist (Anthropic's `init-firewall.sh` with `NET_ADMIN` inside the container, or nftables/slirp4netns/pasta rules on the host side) — rootless podman specifics were not verified.
  - The canary test (milestone DoD) as the proof, run after each workplace change.
- The "special agent" in lighthouse terms should be a role on the credential broker, not a container with more mounts. That keeps every LLM run in the same broad-autonomy box and puts the elevated right in a narrow, mostly deterministic step, as the #396 pusher already does.

### Gaps
- Rootless podman egress filtering in practice (pasta/slirp4netns plus nftables, or `NET_ADMIN` inside a user namespace running `init-firewall.sh`) was not verified against sources.
- Whether Claude Code's `--dangerously-skip-permissions` vs `auto` changes behaviour of lighthouse hooks inside a container was not checked.
- GitLab-side short-lived, role-scoped tokens (project access tokens via API, CI job tokens) were not researched.
- Startup cost of a per-run podman container versus the shared one was not measured.
