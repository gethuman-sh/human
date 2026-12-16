---
name: human-deps
description: Find vulnerable and outdated dependencies in any language and land the upgrades the project's own gate accepts, using a multi-agent pipeline
---

# Dependency Upgrades

Keep this project's dependencies current with no person in the loop. The pipeline finds what is vulnerable or outdated in every dependency manager the project uses, upgrades it, and lets the project's own gate decide what lands.

The pipeline names no language. Recon finds whatever managers the project has, and each one is scanned and upgraded with its own tools. A project in a stack this file never mentions is handled the same way.

**The gate is the only reviewer.** An upgrade nothing can prove safe is reported, never committed.

## Phase 1: Recon

Initialize the pipeline:

```bash
human pipeline init deps
```

This creates `.human/deps/` and prints the pipeline paths (`root`, `candidates`, `state`). Note the `candidates` path: the upgrader needs it in Phase 3.

```
Task(subagent_type="deps-recon", model="opus", prompt="Survey this repository's dependency managers, its gate and its registries. Write the recon report to .human/deps/.deps-recon.md")
```

Wait for recon to finish. If its **Managers** table is empty, stop and tell the user that no dependency manager was found. If it found no gate, carry on: the scan is still worth having, and the upgrader will refuse to commit.

## Phase 2: Scan (parallel, one agent per manager)

Read the **Managers** table in `.human/deps/.deps-recon.md`. Launch one `deps-scan` agent per row, all **in a single message** so they run in parallel:

```
Task(subagent_type="deps-scan", model="sonnet", prompt="Read the recon report at .human/deps/.deps-recon.md, then scan manager <ID> (<manifest path>) for vulnerable and outdated dependencies. Report each upgrade with `human pipeline append deps`")
```

The append command writes every candidate into the shared candidates file race-free, so the scanners need no coordination. Wait for all of them to finish.

## Phase 3: Upgrade

Read the candidates file. Each scanner adds one `scan-summary` finding, so `human pipeline count deps` is never zero. If no finding has category `vulnerable` or `outdated`, report that everything is current, with the summaries' skipped packages, and stop.

Otherwise run the upgrader. It changes the working tree and runs the gate, so there is exactly one. If the user passed arguments to this skill (a commit prefix such as an issue reference, or an instruction to skip commit hooks), append them to its prompt verbatim:

```
Task(subagent_type="deps-upgrader", model="opus", prompt="Read the recon report at .human/deps/.deps-recon.md and every candidate in <candidates path from `human pipeline init deps`>. Verify each candidate, apply the upgrades under the policy in your instructions, commit what the gate accepts, and write the final report to the path from `human pipeline report deps`. <user arguments, if any>")
```

## Phase 4: Hand refused upgrades to the fix pipeline

Read the final report. Each upgrade under **Refused** that the upgrader could not migrate is real work: a breaking change the project's code has to absorb. When the daemon is reachable (`human ping` succeeds), file each one so the fix pipeline takes it on:

```bash
human bug create "Upgrade <name> to <version> breaks the gate" \
  --scan deps --finding "<manager ID>::<package name>" \
  --description "<the report's entry: from/to versions, the gate command, the failing output tail, what migration was tried>"
```

The finding identity is the manager and the package, without the version, so a refusal is filed once: while its ticket is open, or after it was closed without a fix, a later run files nothing new and the command prints `skipped: open` or `skipped: declined` with the earlier ticket's key. That is the expected outcome on a repeat run, not an error.

The ticket names versions and the gate failure, never advisories, and never says the old version is vulnerable. Trackers are often public, and "<package> <version> is vulnerable and still unpatched here" tells a reader what to attack. When the daemon is not reachable, list the refusals for the user instead.

## After completion

Tell the user:

- The commits that landed (SHAs), with the upgrades each carries. They are on the current branch and **not pushed**.
- How many upgrades the cooldown deferred, and the date each becomes eligible.
- Each refused upgrade with its one-line reason, and the ticket filed for it.
- Anything unchecked: managers recon found but could not scan, or a project with no gate.
- The path to the final report.
