---
name: human-deps
description: Find vulnerable and outdated dependencies in any language and land the upgrades the project's own gate accepts, using a multi-agent pipeline
---

# Dependency Upgrades

Keep this project's dependencies current with no person in the loop. The pipeline finds what is vulnerable or outdated in every dependency manager the project uses, upgrades it, and lets the project's own gate decide what lands.

The pipeline names no language. Recon finds whatever managers the project has, and each one is scanned and upgraded with its own tools. A project in a stack this file never mentions is handled the same way.

**The gate is the only reviewer.** An upgrade nothing can prove safe is reported, never committed.

## Modes

Read `$ARGUMENTS` first. The skill runs in one of three modes, and every phase below says where a mode differs:

- **Scheduled run**: `--file-ticket`. The daemon starts this on the project's `scans:` schedule. Run Phases 1 and 2, file one ticket for the upgrades (see "Scheduled run: file the ticket"), and stop. The upgrades themselves are that ticket's fix run, so they go through review and a pull request like any other fix.
- **Board run**: `<KEY> --board`. The daemon starts this as the fix run of the ticket a scheduled run filed. Run Phases 1 to 3 on the ticket's own branch, then hand the branch on (see "Board run: hand the branch on"). The container cannot push; the daemon's deploy stage opens the pull request after the review.
- **Hand run**: anything else. Run every phase in the current checkout and commit on the current branch.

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

Otherwise run the upgrader. It changes the working tree and runs the gate, so there is exactly one.

In a **board run**, first put the work on the ticket's branch, named after the key in lower case. A retry finds the branch an earlier attempt left and continues on it:

```bash
git switch deps/<key> 2>/dev/null || git switch -c deps/<key>
human commits prefix <KEY>
```

Pass the printed prefix to the upgrader as the commit prefix, so every commit references the ticket.

In a **hand run**, if the user passed arguments to this skill (a commit prefix such as an issue reference, or an instruction to skip commit hooks), append them to its prompt verbatim:

```
Task(subagent_type="deps-upgrader", model="opus", prompt="Read the recon report at .human/deps/.deps-recon.md and every candidate in <candidates path from `human pipeline init deps`>. Verify each candidate, apply the upgrades under the policy in your instructions, commit what the gate accepts, and write the final report to the path from `human pipeline report deps`. <user arguments, if any>")
```

## Phase 4: Hand refused upgrades to the fix pipeline

**Hand run only.** A board run lists its refusals on its own ticket instead, and the next scheduled run tries them again.

Read the final report. Each upgrade under **Refused** that the upgrader could not migrate is real work: a breaking change the project's code has to absorb. When the daemon is reachable (`human ping` succeeds), file each one so the fix pipeline takes it on:

```bash
human bug create "Upgrade <name> to <version> breaks the gate" \
  --scan deps-refused --finding "<manager ID>::<package name>" \
  --description "<the report's entry: from/to versions, the gate command, the failing output tail, what migration was tried>"
```

The finding identity is the manager and the package, without the version, so a refusal is filed once: while its ticket is open, or after it was closed without a fix, a later run files nothing new and the command prints `skipped: open` or `skipped: declined` with the earlier ticket's key. That is the expected outcome on a repeat run, not an error.

The ticket names versions and the gate failure, never advisories, and never says the old version is vulnerable. Trackers are often public, and "<package> <version> is vulnerable and still unpatched here" tells a reader what to attack. When the daemon is not reachable, list the refusals for the user instead.

## Scheduled run: file the ticket

After Phase 2, read the candidates file. If no finding has category `vulnerable` or `outdated`, stop: everything is current and nothing is filed.

Otherwise file one ticket for all of them:

```bash
human bug create "Upgrade dependencies" \
  --scan deps --finding "dependency upgrades" --recurring \
  --description "<see below>"
```

The description lists each candidate as `<manager ID>: <package> <from> -> <to>`, grouped by manager, followed by these acceptance criteria:

- Every upgrade the project's gate accepts is committed on the ticket's branch.
- The gate passes on the branch.
- Each upgrade that was deferred or refused is listed with its reason.

Name versions only. Never say which candidates are vulnerable, and never name an advisory: the tracker may be public, and the list would tell a reader what to attack. The board run scans again and knows which ones come first.

`--recurring` files one ticket at a time. While the previous one is open, the command prints `skipped: open` with its key, and that is the expected outcome, not an error. Once it is closed, shipped or not, the next run files a new one.

## Board run: hand the branch on

Read the final report, then end the run in exactly one of these ways:

1. **Something landed.** Hand the branch to review. The daemon starts the reviewer, and after a passing review it opens the pull request and merges it:

   ```bash
   human handoff post <KEY> --branch deps/<key>
   ```

   Record `"exit":"done"`. Do not pass `--review inline`: this run does not review its own work.

2. **Nothing landed, and the gate passes on the untouched branch.** Every candidate was deferred or refused. Post the clean terminal first, then close the ticket, so the next scheduled run can file a fresh one:

   ```bash
   human marker post <KEY> no-fix-needed --field verdict=nothing-landed
   human close <KEY>
   ```

   Record `"exit":"done"`. If `human close` fails after the marker is posted, say so in your report and stop: the record stands. Never fall back to a raw provider status command.

3. **Nothing landed, because the gate fails on the untouched branch.** Run it once on the branch with no upgrade applied to tell this case from the previous one. The project is broken, not the upgrades, and no upgrade can land until a person or another fix repairs it:

   ```bash
   human marker post <KEY> implementation-failed \
     --field reason="the gate fails before any upgrade is applied" \
     --field kind=other \
     --field evidence="<the gate command and the last 40 lines of its output>" \
     --field attempted="ran the gate on the untouched branch" \
     --field release="make the gate pass on the default branch"
   ```

   Record `"exit":"needs-human-work"` with the matching `blocker` object.

Then post the run's account on the ticket: the report's Landed, Deferred and Refused sections, versions only, under the same rule as the ticket. It goes in the summary marker, never in a plain comment:

```bash
human marker post <KEY> fix-summary --body-file - <<'SUMMARY'
<Landed, Deferred and Refused, from the final report>
SUMMARY
```

Last, record the stage outcome:

```bash
human state set <KEY> stage.implementation --json --body-file - <<'JSON'
{"exit":"done","summary":"<one line: what landed, or why nothing did>","evidence":"<the marker just posted, and the report path>","unchecked":"<managers recon found but could not scan, or empty>","next":"<what happens next>"}
JSON
```

<!-- human:include exit-contract -->

<!-- human:include run-end -->

## After completion

In a scheduled run, report the ticket key and whether it was filed or skipped. In a board run, report how the run ended. In a hand run, tell the user:

- The commits that landed (SHAs), with the upgrades each carries. They are on the current branch and **not pushed**.
- How many upgrades the cooldown deferred, and the date each becomes eligible.
- Each refused upgrade with its one-line reason, and the ticket filed for it.
- Anything unchecked: managers recon found but could not scan, or a project with no gate.
- The path to the final report.
