<img src="h-l2.svg" width="80" alt="human logo">

[![CI](https://github.com/gethuman-sh/human/actions/workflows/ci.yml/badge.svg)](https://github.com/gethuman-sh/human/actions/workflows/ci.yml)
[![codecov](https://codecov.io/gh/gethuman-sh/human/branch/main/graph/badge.svg)](https://codecov.io/gh/gethuman-sh/human)
[![Go Report Card](https://goreportcard.com/badge/github.com/gethuman-sh/human)](https://goreportcard.com/report/github.com/gethuman-sh/human)
[![Go Reference](https://pkg.go.dev/badge/github.com/gethuman-sh/human.svg)](https://pkg.go.dev/github.com/gethuman-sh/human)
[![Latest Release](https://img.shields.io/github/v/release/gethuman-sh/human)](https://github.com/gethuman-sh/human/releases/latest)
[![Dependabot](https://img.shields.io/badge/dependabot-enabled-blue?logo=dependabot)](https://github.com/gethuman-sh/human/network/updates)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://github.com/gethuman-sh/human/blob/main/LICENSE)

# human

[https://gethuman.sh](https://gethuman.sh)

**human is your team's AI dev rig** — everything your AI development needs, best of breed, already wired. Trackers, docs, designs, analytics, a secure sandbox, and the lifecycle workflow, in one open-source install, configured the right way around the coding agent you already run. Nothing to research, assemble, or keep up with.

- **Secure by default** — outbound firewall, secret-redacting filesystem, vault-resolved credentials, isolated devcontainer. The AI works on your code, never sees your tokens.
- **Saving Tokens** — structural code navigation and signal-extracted tracker data: up to 95% fewer tokens than raw APIs or MCP servers.
- **Context engineering** — connectors for every source (trackers, Notion, Figma, Amplitude) with one cross-source search and codebase indexing, so the AI builds from real requirements, not guesses.
- **Best of breed, one install** — the best tool in every category, integrated and tested together. No MCP hunting, one credential system, we keep it current.
- **You in control** — live dashboard of agents, tokens, and pipeline state, guardrails and policy rules, and a full audit trail.
- **Automatic development** — lifecycle skills from ideate to review, plus optional autonomous bug-fixing. Turn autonomy up when you're ready.

### Architecture

<img src="architecture.svg" width="960" alt="human architecture">

## Install

```bash
curl -sSfL gethuman.sh/install.sh | bash
```

Or with Homebrew:

```bash
brew install --cask gethuman-sh/tap/human
```

> Since v0.20.0 `human` ships as a Homebrew **cask** (previously a formula). If you
> installed an earlier version, `brew upgrade` will not cross the formula→cask
> boundary — reinstall once to migrate:
>
> ```bash
> brew uninstall human && brew install --cask gethuman-sh/tap/human
> ```

Or with [mise](https://mise.jdx.dev):

```bash
mise use -g github:gethuman-sh/human
```

Or with Go:

```bash
go install github.com/gethuman-sh/human@latest
```

Or add as a [devcontainer Feature](https://github.com/gethuman-sh/treehouse):

```json
{ "features": { "ghcr.io/gethuman-sh/treehouse/human:1": {} } }
```

## Quick start

```bash
human init
```

The wizard configures your services, generates `devcontainer.json` with daemon, Chrome proxy, firewall, and installs the Claude Code integration. Set the API tokens it prints, then start:

```bash
human daemon start
devcontainer up --workspace-folder .
```

## What's included

| Category | Services |
|----------|----------|
| Issue Trackers | Jira, GitHub, GitLab, Linear, Azure DevOps, Shortcut, ClickUp, or a local SQLite tracker with no account |
| Docs & Knowledge | Notion (search, pages, databases), ClickUp (Docs, wikis, knowledge base) |
| Design | Figma (files, components, comments, export) |
| Analytics | Amplitude (events, funnels, retention, cohorts) |
| Messaging | Telegram (bot messages as task inbox), Slack (notifications) |
| Infrastructure | Daemon mode, HTTPS proxy/firewall, Chrome Bridge, OAuth forwarding |
| Governance | Declarative policy rules in `.humanconfig` (block/confirm agent operations) |
| Skills | Ideate, sprint, ready, brainstorm, plan, execute, review, done, findbugs, security |
| Search | Cross-tracker and Notion full-text index |

## Module features

Each module ships a short `README.md` describing what it does for you, in plain language.

**Issue trackers & forges**

- [Issue Trackers](internal/tracker/README.md) — Jira, Linear, GitHub, GitLab, Shortcut, Azure DevOps, ClickUp, and a local SQLite tracker
- [Code Forges](internal/forge/README.md) — open pull requests (GitHub)
- [Marker Protocol](internal/marker/README.md) — post/read the structured `[human:*]` pipeline handoff comments
- [Pipeline Runtime](internal/pipeline/README.md) — shared state, race-free finding IDs, and cleanup for multi-agent scans
- [Agent State](internal/agentstate/README.md) — working memory one agent hands to the next; stage claims and takeover
- [Run Capabilities](internal/capabilities/README.md) — what a run may do (push, PR, deploy), so prompts stop branching on context

**Docs, design & analytics**

- [Knowledge & Insights](internal/knowledge/README.md) — Notion docs, Figma designs, Amplitude analytics

**Messaging & agents**

- [Messaging](internal/messaging/README.md) — Slack and Telegram send/receive
- [Message Dispatch](internal/dispatch/README.md) — route chat messages to idle agents
- [Code Navigation](internal/codenav/README.md) — index code; def/refs/call-graph/impact for agents
- [AI Developer Agents](internal/agent/README.md) — run Claude Code in isolated containers
- [Claude Code Integration](internal/claude/README.md) — skills, agents, and live monitoring
- [Activity Statistics](internal/stats/README.md) — rolling record of agent tool usage
- [Cost Ledger](internal/costledger/README.md) — durable per-ticket cost (dollars) and time, whole-life, for the board detail panel

**User interfaces**

- [Workflow Board (desktop)](desktop/README.md) — drag-to-trigger pipeline board that builds, reviews, and ships (Wails)
- [Project Starters](internal/starter/README.md) — scaffold empty directories from starter templates

**Infrastructure & security**

- [Audit Trail](internal/audit/README.md) — structured, queryable record of every agent action against trackers
- [Background Daemon](internal/daemon/README.md) — holds credentials, answers commands fast, runs the preflight doctor (`human doctor`, board health LED)
- [Dev Containers](internal/devcontainer/README.md) — reproducible sandbox for agents
- [HTTPS Proxy](internal/proxy/README.md) — filter outbound agent traffic by domain
- [Chrome Bridge](internal/chrome/README.md) — drive host Chrome from a container
- [OAuth Sign-In](internal/oauth/README.md) — handle localhost OAuth callbacks
- [Browser Opener](internal/browser/README.md) — open links in your default browser
- [Secret-Redacting Filesystem](internal/fusefs/README.md) — hide secrets from agents
- [Secret Vault](internal/vault/README.md) — resolve `1pw://` references at startup

**Core & utilities**

- [Project Configuration](internal/config/README.md) — `.humanconfig.yaml` and credentials
- [Cross-Tracker Search](internal/recall/README.md) — local full-text index over all issues
- [Git Repository](internal/gitrepo/README.md) — detect forge and project from git
- [Bot Identity](internal/botidentity/README.md) — configurable git identity attributing agent commits
- [Tracker Connections](internal/apiclient/README.md) — shared networking for every backend
- [Setup Wizard](internal/init/README.md) — guided `human init` onboarding
- [Update Notifications](internal/update/README.md) — background new-release checks
- [Per-Request Settings](internal/env/README.md) — isolated settings per daemon request
- [Command Flags](internal/cliflags/README.md) — consistent CLI option parsing
- [Platform Detection](internal/platform/README.md) — adapt behavior per operating system
- [CLI Banner](internal/logo/README.md) — the gradient `human` startup banner

## CLI usage

Quick commands auto-detect the tracker from the key format. Use `--table` for human-readable output.

```bash
human get KAN-1                        # get an issue
human list --project=KAN               # list issues
human status KAN-1 "Done"             # set status
human jira issue start KAN-1           # transition + assign
human jira issue edit KAN-1 --title "New title"
human jira issue comment add KAN-1 "Shipped"

human bug create "Login button does nothing on Safari"       # file a bug auto-scoped to the configured PM group (bug-typed; needs the daemon)
human bug create "Lost update on save" --scan findbugs --finding "store/save.go::Store.Save::concurrency"  # a scan finding: filed once, skipped while its ticket is open or after it was declined
human security create "Auth token leaks in error logs"       # file a security ticket on the configured PM group (needs the daemon)

human pr create --head fix-login --title "Fix login" --body "Closes #42"  # open a PR; forge + repo derived from the git origin remote
human github pr state --number 42      # read a PR's state and check results as JSON (headRef/baseRef/headSHA/mergeable/checks)

human search "retry logic"             # cross-tracker search
human notion search "quarterly report" # Notion
human figma file get <file-key>        # Figma
human amplitude events list            # Amplitude
human telegram list                    # Telegram
```

## Devcontainer / Remote mode

> **Quick start:** Use the [treehouse devcontainer Feature](https://github.com/gethuman-sh/treehouse) — it installs `human`, sets up OAuth browser forwarding, and optionally configures the HTTPS proxy. Add it to your `devcontainer.json` and you're done.

AI agents running inside devcontainers need access to issue trackers, Notion, Figma, and Amplitude, but credentials should stay on the host. The daemon mode splits `human` into two roles: a **daemon** on the host (holds credentials, executes commands) and a **client** inside the container (forwards CLI args, prints results). You need `human` installed on both sides: on the host (via Homebrew, curl, etc.) to run the daemon, and inside the container (via the devcontainer Feature) as the client. It's the same binary — the mode is determined by the `HUMAN_DAEMON_ADDR` environment variable.

On the host:

```bash
human daemon start          # prints token, listens on :19285
human daemon token          # print token for copy/paste
human daemon status         # check if daemon is reachable
human daemon stop           # stop the running daemon
human daemon restart        # stop it and start the binary now on disk in its place
```

In `devcontainer.json`, add the [devcontainer Feature](https://github.com/gethuman-sh/treehouse) to install `human` and configure the daemon connection:

```json
{
  "features": {
    "ghcr.io/gethuman-sh/treehouse/human:1": {}
  },
  "forwardPorts": [19285, 19286],
  "remoteEnv": {
    "HUMAN_DAEMON_ADDR": "host.docker.internal:19285",
    "HUMAN_DAEMON_TOKEN": "<paste from 'human daemon token'>",
    "HUMAN_CHROME_ADDR": "host.docker.internal:19286",
    "BROWSER": "human-browser"
  }
}
```

Inside the container, all commands work transparently:

```bash
human jira issues list --project=KAN       # forwarded to host daemon
human figma file get ABC123                # forwarded to host daemon
human notion search "quarterly report"     # forwarded to host daemon
```

### Chrome Bridge

When using Claude Code inside a devcontainer, the Chrome MCP bridge needs a Unix socket that Claude can discover. The `chrome-bridge` command creates this socket and tunnels traffic to the daemon on the host.

```bash
human chrome-bridge                        # daemonizes, prints PID and socket path
claude                                     # runs immediately after
```

The bridge requires `HUMAN_CHROME_ADDR` and `HUMAN_DAEMON_TOKEN` environment variables (included in the `devcontainer.json` example above). Use `--foreground` for debugging. Logs are written to `~/.human/chrome-bridge.log`.

### OAuth / browser forwarding

Tools like Claude Code require OAuth authentication, which needs to open a browser on the host. The [treehouse Feature](https://github.com/gethuman-sh/treehouse) handles this automatically by creating a `human-browser` symlink and setting `BROWSER=human-browser`. When Claude Code triggers OAuth, `human-browser` forwards the request to the daemon, which opens the real browser on the host and relays the callback back to the container.

If you're not using the treehouse Feature, add `"BROWSER": "human-browser"` to your `remoteEnv` and ensure the `human-browser` symlink exists in the container (pointing to the `human` binary).

### HTTPS proxy

The daemon includes a transparent HTTPS proxy on port 19287 that filters outbound traffic from devcontainers by domain. It reads the SNI from TLS ClientHello — no certificates needed, no traffic decryption.

Configure allowed domains in `.humanconfig.yaml`:

```yaml
proxy:
  mode: allowlist    # or "blocklist"
  domains:
    - "*.github.com"
    - "github.com"
    - "api.openai.com"
    - "registry.npmjs.org"
```

- `allowlist`: only listed domains pass, everything else blocked
- `blocklist`: only listed domains blocked, everything else passes
- No `proxy:` section: block all (safe default)
- Wildcard `*.example.com` matches subdomains but not `example.com` itself — list the apex separately when it is needed (git remotes use `github.com`)

Enable in `devcontainer.json` using the [treehouse](https://github.com/gethuman-sh/treehouse) devcontainer Feature:

```json
{
  "features": {
    "ghcr.io/gethuman-sh/treehouse/human:1": {
      "proxy": true
    }
  },
  "capAdd": ["NET_ADMIN"],
  "remoteEnv": {
    "HUMAN_DAEMON_ADDR": "host.docker.internal:19285",
    "HUMAN_DAEMON_TOKEN": "<paste from 'human daemon token'>",
    "HUMAN_CHROME_ADDR": "host.docker.internal:19286",
    "HUMAN_PROXY_ADDR": "host.docker.internal:19287",
    "BROWSER": "human-browser"
  },
  "forwardPorts": [19285, 19286],
  "postStartCommand": "sudo human-proxy-setup"
}
```

See the [treehouse README](https://github.com/gethuman-sh/treehouse#https-proxy) for full setup instructions.

### Logs and rotation

The daemon writes four append-mode logs under `~/.human/`:

- `daemon.log` — the daemon's own diagnostics
- `chrome-bridge.log` — the Chrome MCP bridge
- `audit.log` — every tracker call, as JSON lines
- `destructive.log` — destructive tracker operations (deletes, edits, transitions), as JSON lines

The running daemon rotates these in place so they never grow without bound and rotation never disturbs the process holding them open. A rotated generation is named with a numeric suffix **after** the full filename — `daemon.log.1`, `daemon.log.2`, … — where **`.1` is the most recent** rotation and higher numbers are older. Generations are left uncompressed so they stay directly greppable.

The two log kinds are retained differently on purpose:

- **Diagnostic logs** (`daemon.log`, `chrome-bridge.log`) are size-capped, and their oldest generations are discarded once a handful have accumulated. Old diagnostics are not worth keeping forever.
- **Accountability trails** (`audit.log`, `destructive.log`) rotate only so an old trail stays readable — **no generation is ever discarded by the unattended daemon.** The durable record also lives in the audit database (SQLite, with a rolling retention window), but the on-disk trail is the local, offline copy and the daemon will not be the thing that deletes it. Prune these yourself if you decide you no longer need old generations.

## Claude Code skills

Install the Claude Code skills and agents into your project:

```bash
human install --agent claude
```

This writes skill and agent files to `.claude/` in the current directory. Re-run after upgrading `human` to pick up changes.

| Skill | Description |
|-------|-------------|
| `/human-ideate` | Challenge an idea with forcing questions and create a ready PM ticket — or evolve a captured idea ticket in place (same key, idea label removed) |
| `/human-sprint` | Run the full pipeline in one command: ideate → plan → execute → review |
| `/human-ready` | Evaluates a ticket against a Definition of Ready checklist |
| `/human-brainstorm` | Explores the codebase and generates 2-3 implementation approaches |
| `/human-plan` | Fetches a ticket and produces a structured implementation plan — attached as a separate engineering ticket (split topology) or as a `[human:plan]` comment on the ticket itself (`human plan show <KEY>` prints it) |
| `/human-bug-plan` | Analyzes a bug ticket for root cause and writes a fix plan |
| `/human-autofix` | Autonomously triages, root-causes, fixes, verifies, reviews, and ships a bug end to end — a passing review merges the PR, the whole trail recorded on the tracker |
| `/human-security-fix` | The security counterpart to `/human-autofix`: threat-models, root-causes, fixes, verifies the exploit is closed, security-reviews, and ships a vulnerability end to end |
| `/human-execute` | Loads a plan, executes step by step, runs a review checkpoint |
| `/human-review` | Diffs the current branch against acceptance criteria |
| `/human-findbugs` | Multi-agent pipeline to find logic errors, error-handling and concurrency bugs, API contract bugs, time and number bugs (time zones, date arithmetic, units, overflow), and lifecycle bugs (stuck states, missing transitions, work that outlives its owner) |
| `/human-security` | Deep security audit with attack chain analysis, OWASP Top 10 coverage, prompt injection and agent authority (OWASP LLM Top 10), abuse and rate limits, and personal data in logs and telemetry |
| `/human-gardening` | Multi-agent hygiene pipeline: the domain model (imbalanced, duplicated and missing domain concepts), architecture coherence (declared rules, one concern solved in different styles in different areas), duplication, complexity, conventions, maintainability (untested risky areas, fragile modules, small changes that touch many places) and performance debt. Scheduled with `scans: gardening:`, it files up to 10 tickets per run, one per finding, each fixed by `/human-refactor` |
| `/human-refactor` | Applies one fix from a gardening ticket behind a proof. Tests pinning today's behaviour are committed first; a refactoring then keeps them untouched and passing with coverage not lower, a tests-only fix changes no production code, and a performance fix must beat its committed benchmark by at least 10%. Only a proven fix goes to review |
| `/human-deps` | Finds vulnerable and outdated dependencies in every manager the project uses, in any language, and commits the upgrades the project's own gate accepts. Fresh releases wait out a 7-day cooldown, breaking changes get a bounded migration attempt, and refused upgrades go to the fix pipeline. Scheduled with `scans: deps:`, it files one ticket per run whose fix run lands the upgrades through review and a pull request |
| `/human-features` | Generate `FEATURE.json` — a grouped, human-readable map of what the codebase can do, with per-feature tickets and recent-change markers |
| `/human-mockups` | Create annotated static HTML mockups exploring N distinct UI options for a feature, matched to the project's real look; iterate any option into variation groups (`--variation`) and mark a winner the board hands to planning/execution |

```bash
# Full pipeline in one command
/human-sprint "add rate limiting to the API"

# Or step by step
/human-ideate "add rate limiting"  # challenge idea, create PM ticket
/human-plan 42                     # attach an engineering plan (separate ticket or plan comment, per topology)
/human-execute HUM-43              # implement the plan
/human-review HUM-43               # review changes
```

All outputs are saved to `.human/` (plans, reviews, done reports, bug analyses, security audits, health reports).

### Autonomous bug fixing

`/human-autofix` runs the full bug-fix pipeline autonomously — pointed at a bug ticket, it never asks the user a question:

```bash
/human-autofix SC-86               # triage, root-cause, fix, verify, review — a passing review merges the PR
```

It moves through seven phases: triage and reproduce the bug down to its root cause, gate on the verdict, plan a regression-test-first fix (attached as a linked engineering ticket in split topology, or as a `[human:plan]` comment on the bug ticket itself with a single tracker), write the failing regression test then fix the root cause and push, verify the fix is "done done", chain into a review by the reviewer agent, and — on a passing verdict — deploy: open the PR, gate on CI, and merge.

Triage returns one of three verdicts, posted as a `[human:bug-verdict]` comment on the ticket — the ticket's permanent root-cause record, opening with a plain-language explanation a non-engineer can follow, then the minimal reproduction, the cause chain (symptom → proximate cause → underlying cause, with file:line evidence), the regression window (the commit that introduced the defect, when it can be found), and any sibling occurrences of the same defect pattern elsewhere in the codebase:

- **`confirmed`** — the bug is reproduced; the pipeline proceeds to fix it.
- **`not-a-bug`** — the ticket is closed or reclassified, with no code changes.
- **`undetermined`** — the ticket is left open, with no code changes.

A `not-a-bug` or `undetermined` verdict is a **successful terminal outcome**, not a failure: the run posts a `[human:no-fix-needed]` marker and stops cleanly. On the board this surfaces the card as *resolved* ("no fix needed"), never as a red/failed run — the failure watcher recognizes the marker instead of mistaking the missing review handoff for a crash and looping forever re-triaging.

Only a `confirmed` bug that passes the verification gate moves on. To run the quality suite exactly once per fix (SC-782), the tiers are split: the fixer iterates on the **fast test+lint tier** to go green, and the **verify gate runs the one authoritative full-suite pass** — regression test fails before the fix, passes after, the full suite green — recording that result as a commit-bound `## Evidence` block (branch/commit/command/result) on the ticket. The fix lands on an `autofix/` branch with commits referencing the ticket trail (both the PM and engineering keys in split topology, the single bug key otherwise), and a `[human:ready-for-review]` comment is posted on the PM ticket carrying the `branch:` and `commits:` lines — plus an `engineering:` line in split topology; when that line is absent, reviewers review the PM ticket itself.

The run then chains into the review, exactly like the kanban flow chains a clean build: the **human-reviewer** agent reviews the branch against the plan and acceptance criteria, **trusts the recorded full-suite Evidence when it is bound to the reviewed commit** (re-running only the tests its own findings put in doubt, instead of repeating the whole suite), and posts the verdict as a `[human:review-complete]` comment. A `pass` (or `pass with notes`) drives the same deploy pipeline as the board's Deploy stage — PR opened, CI gate, merge, branch deleted, ticket moved to done, `[human:deployed]` posted. A `fail` gets one rework cycle (fixer → verify → re-review); if it still fails, the run stops honestly with the handoff standing for a human and no PR merged. When autofix runs *as a board stage agent* (dropped on the Bugs pane's Fix column), the review runs **inline in the same warm implementation container** (SC-782) — one container startup, not two — so the board shows one continuous run instead of two sequential containers; only the deploy is left to the Bugs pane's Deploy button, which ships the reviewed fix. CI remains the final gate on every merge.

The whole trail lives on the trackers — root-cause comment, plan (engineering ticket or plan comment), review verdict, deploy markers; the only `.human/` working file is the reviewer's report. If the build, tests, review, or CI gate aren't green, the pipeline stops and reports honestly rather than claiming success.

## Configuration

The fastest way to get started:

```bash
human init
```

The interactive wizard lets you pick trackers and tools, then writes `.humanconfig.yaml` and prints the environment variables to set.

Alternatively, configure manually:

```yaml
# Issue trackers
jiras:
  - name: work
    url: https://work.atlassian.net
    user: me@work.com
    key: your-api-token

githubs:
  - name: oss
    token: ghp_abc123

linears:
  - name: work
    projects:
      - ENG

# Tools
notions:
  - name: work
    token: ntn_abc123

figmas:
  - name: design
    token: figd_abc123

amplitudes:
  - name: product
    url: https://analytics.eu.amplitude.com

# Messaging
telegrams:
  - name: bot
    allowed_users:
      - 12345678

# Outbound proxy
proxy:
  mode: allowlist
  domains:
    - "*.github.com"
    - "github.com"

# Bot identity attributed to pipeline agent commits (defaults to humanbot),
# so authorship alone separates agent work from developer work.
bot:
  name: humanbot
  email: humanbot@users.noreply.gethuman.sh
```

Tokens can also be set via environment variables using the pattern `<TRACKER>_<NAME>_TOKEN` (e.g. `JIRA_WORK_KEY`, `NOTION_WORK_TOKEN`, `FIGMA_DESIGN_TOKEN`, `AMPLITUDE_PRODUCT_KEY` + `AMPLITUDE_PRODUCT_SECRET`).

See [documentation.md](docs/documentation.md) for full configuration details.

## Build

```bash
make build
```

This builds the `human` binary for your host and, alongside it,
`bin/human-linux-<arch>` — the linux build that agent containers run. The
container gets that binary copied in at launch, so building the two together is
what keeps the CLI inside a container at the same version as the daemon outside
it.

An installed `human` (Homebrew or `install.sh`) has no linux build on disk at
all. There the daemon downloads the linux archive **for its own version** from
the GitHub release the first time it launches a container, verifies it against
that release's `checksums.txt`, and caches it at
`~/.human/bin/human-<version>-linux-<arch>` — so the second launch performs no
network request, and a daemon upgrade fetches the matching build rather than
reusing the previous one. A source checkout keeps using its own
`bin/human-linux-<arch>` and downloads nothing. With no network and no cached
binary the launch fails before the container is created, naming the version it
wanted: an agent container is never handed a `human` older than its daemon.

### Desktop app (workflow board)

The desktop GUI is the interactive workflow board with five columns (Ideas → Product backlog → Engineering backlog → Code → Ready to Deploy) plus a terminal **Deploy** drop zone: every column names a state that is true of each card in it, and dragging a card forward launches that transition's `human` agent. Code holds the whole build-and-review cycle — dropping an engineering-backlog card there launches the executor, and when the build lands the review starts automatically, no gesture. A passing review releases the card into Ready to Deploy on its own; a failing verdict pins it in Code with a warning icon and the findings as a ticket comment (re-drop it on Code to rebuild against them). Dropping a reviewed card on Deploy ships it: branch pushed, PR opened, merged once CI is green, ticket closed — the card leaves the board, which shows only work in flight. On merge-deploy platforms (Scalingo, Heroku, Vercel, …) that drop puts the change in production. Right-click a card for Close ticket / Open in tracker; Product-backlog cards also offer Create mocks (UI mockups for the ticket via `/human-mockups`), which becomes View mocks once the set exists — opening a navigable tree where any mockup can spawn free-text-guided variation groups at any depth, a leaf can be marked the winner (the highlighted root→leaf path is the chosen design), and that winner is handed to planning and execution automatically. The Ideas queue is an idea space — one rounded rectangle five invisible lanes wide: drag ideas left or right to sort looser ones left and concrete ones right — placement is saved locally, never on the ticket. Its `+` quick-captures a title-only ticket labeled `human/idea` into the leftmost sub-column and fires a background drafter that writes that ticket's PM description while it sits there, leaving every gap it would have had to guess at as an inline `[TBA: …]` question (the card face shows how many are unanswered); dragging an idea onto the Product backlog removes the idea label — no agent turn, the title is never touched — and opens the chat-assisted description editor on that draft, where the assistant challenges the scope and works through the `[TBA: …]` questions with you rather than answering them itself. It runs on macOS, Windows and Linux.

It must be built via the Wails CLI, **never** plain `go build ./desktop/` — Wails v2 requires build tags that only `wails build` (or `wails dev`) injects, and the whole `desktop/` package is behind a `wailsapp` build tag so the default `make build`/`make check` stay green on a plain toolchain.

Prerequisites (per-OS webview toolchain — see [docs/desktop-app.md](docs/desktop-app.md)):

```bash
make desktop-deps   # installs the pinned Wails CLI
# macOS:   xcode-select --install
# Linux:   sudo apt-get install -y libgtk-3-dev libwebkit2gtk-4.1-dev
# Windows: WebView2 runtime (preinstalled on current images)
```

Then build (current OS only — cgo backends cannot be cross-compiled):

```bash
make desktop
```

CI builds all three OSes on a native-runner matrix (`.github/workflows/desktop.yml`). See [docs/desktop-app.md](docs/desktop-app.md) for details, the regression guard, and why `go build` is not a valid smoke test.

## Star History

<a href="https://www.star-history.com/#gethuman-sh/human&Date">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=gethuman-sh/human&type=Date&theme=dark" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=gethuman-sh/human&type=Date" />
   <img alt="Star History Chart" src="https://api.star-history.com/svg?repos=gethuman-sh/human&type=Date" />
 </picture>
</a>
