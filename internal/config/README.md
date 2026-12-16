# Project Configuration

A single `.humanconfig.yaml` file tells `human` which issue trackers and code forges you work with and how to reach them. It pulls credentials from the file, your environment, or a vault, so the right connection is ready whenever you run a command.

- Reads your `.humanconfig.yaml` from the working directory
- Keeps machine-local overrides in a separate `local/` folder
- Runs fine even with no config file present
- Configures multiple named trackers and forges at once, grouped by what a backend is rather than who makes it: one `trackers:` list whose entries carry `kind: github`, `kind: jira`, … alongside the `forges:` list, which always had that shape
- Reads the older per-vendor sections (`githubs:`, `jiras:`, …) exactly as before, and will keep doing so — a working config never has to be rewritten. `human config migrate --group` folds them into the one list when you want it, moving the entries so comments and field order come along
- Overrides any token from an environment variable
- Targets a specific named instance with per-instance variables
- Resolves `1pw://` vault references so tokens stay secret
- Skips entries missing credentials instead of failing outright
- Reads through one object. Every question about the file — a provider's section, the project name, whether this machine drives the board — is asked of the same parsed document, and the parse is cached on size and modtime because the file is read constantly and edited while the daemon runs
- Refuses to write a change that breaks the configuration, and only what the change introduced: a fault the file already had is not this edit's doing, and blocking on it would stop someone fixing an unrelated setting
- Holds the whole file as one object (`config.Document`) that can be read as typed entries, changed through methods that say what they are for (`AddTracker`, `AddForge`, `RemoveTracker`, `MoveTrackerToForge`), checked against itself, and written back without losing a comment, an ordering, or a section this binary has never heard of
- Checks a configuration against itself (`human config check`), including what two sections say **together** — the kind of rule that previously had nowhere to live and ended up smuggled into a migration command or hand-hung on one provider's loader
- Separates "will this load" from "what will this do": a missing credential is an error, and a configuration that works while quietly costing an API quota is a warning — the class no loader can catch, because it is a prediction about behaviour rather than a shape
- Sets the model every agent container for this project runs, so a team can run cheap by default on a small machine and expensive where it matters
- Schedules scans the daemon runs on its own, each with its own interval

## Agent model

```yaml
agent:
  model: sonnet     # opus | sonnet | haiku | fable
```

`agent.model` is the **top-level** model an agent container starts with — the one a sub-agent dispatch inherits when it names none. Absent, containers run whatever the account defaults to, exactly as before.

Lowering it is safe because it cannot silently demote a judgment: every dispatch the tool ships names its tier explicitly (`internal/claude/embed/shared/model-tiers.md`), enforced by `TestPrompts_EveryDispatchNamesATier`, so each one keeps running where the policy puts it whatever the container default is — and raising it cannot silently promote one either. A value this binary does not recognise is ignored — containers fall back to the account default — and `human config check` reports it.

## Scheduled scans

```yaml
scans:
  findbugs:
    every: daily    # daily | weekly | a duration such as 12h (minimum 1h)
  security:
    every: weekly
  deps:
    every: daily
  gardening:
    every: weekly
```

The daemon starts each listed scan once its interval has passed since the scan last started, whether that start was scheduled or a button press on the board. It checks every few minutes, launches at most one scan per check, and never starts a scan whose agent is still running. A daemon that was down runs an overdue scan once, not once per missed interval. The last start of each scan is kept in `~/.human/findings.db`.

The daemon also keeps an upkeep log in `~/.human/findings.db`: every scan run (full sweep or changes only) and every run that stopped before finishing, every ticket a scan filed, and what became of it — fixed, review passed or failed, fix failed or could not prove itself, needs no fix, merged, deploy failed, closed. It is read from the markers the pipeline already posts on each ticket, so tickets filed before the log existed are recorded too. The Bugs pane shows the newest entries under its rows, each as one plain line — when, the area, what happened and the ticket's title, such as "Fix merged · SC-12 Lost update on concurrent save" — with the finding's identity and the pull request on hover, and a record per area: architecture, maintainability, performance, bugs, security and dependencies, each counting the tickets it filed, merged, left open, found not needed, saw rejected and saw a fix fail on. A gardening filing names its area with `--area`; every other scan has one.

Scheduling a scan also hands its tickets to the pipeline. Each ticket a scheduled scan files starts its fix without a person, through the same transition a drop on Planning takes: a bug goes to the autofix pipeline, a security finding to the security-fix pipeline. At most 2 scan-filed tickets have a stage running at once; the oldest waiting finding starts when a slot frees. When the review of such a ticket passes, its deploy starts the same way a drop on Done would: draft pull request, machine review loop, CI, merge. A failing review never deploys. A ticket someone moved, stopped or closed is left alone.

`deps` files one ticket per run, "Upgrade dependencies", listing the upgrades it found by version. Its fix run is the dependency pipeline, not autofix: it commits what the project's gate accepts on the branch `deps/<key>` and hands it to review, and from there it ships like any other fix. A run that lands nothing closes its ticket. While a dependency ticket is open, later runs file nothing; once it is closed, the next run files a new one.

`gardening` looks at the domain model, the coherence of the architecture, duplication, complexity, conventions, maintainability and performance debt. It files one ticket per finding it is certain or fairly sure of and that does not depend on another finding, at most 10 new tickets per run, highest impact first; the rest come back on the next run. Its fix run is `/human-refactor`, which lands a refactoring only behind a proof that behaviour did not change: tests pinning today's behaviour are committed first, then the refactoring, and the branch goes to review only if the gate passes, the pinning tests are untouched and pass, and coverage of the touched lines did not drop. A finding about untested code is fixed by tests alone, proven by a branch that changes no production file. A performance finding lands only if a benchmark committed before the change improves by at least 10%. A fix that cannot be proven stops for a person. A scan started by hand from the board, with no schedule, files tickets that wait in Backlog for a person, as before.

`findbugs` and `security` also take `full:`, how often a run sweeps the whole codebase; it defaults to `weekly`. Between full sweeps a scheduled run reads only the source files changed since the commit the last finished run read, and the code that calls them, and stops at once when nothing changed. Every run reads origin's tip as fetched when it starts, in a worktree of its own, never the project checkout, so an unpushed or unmerged local change is neither scanned nor skipped. A run that stops part-way, reaped or failed, does not count: the next run reads the changes it missed as well, and the upkeep log says it stopped. To sweep everything on every run, set `full:` to the same value as `every:`; with `every: weekly` or longer, every run is full anyway. A run started from the board is always full. Whenever the previous commit is unknown or no longer in the history the run reads (after a force-push), the run is full as well.

```yaml
scans:
  findbugs:
    every: daily
    full: 72h       # default weekly
```

`full:` shorter than `every:`, or on a scan other than these two, is an error in `human config check`.

`deps`, `findbugs`, `gardening` and `security` can be scheduled today. A scan is added once what it finds ends up as tickets the pipeline can act on; the others still write a report only. A scan name outside that list, a missing `every:`, an unreadable interval and an interval under an hour are errors in `human config check`, and the entry is not scheduled. Edits take effect on the next check, with no daemon restart. The scheduler works with one registered project, like the scan buttons.
