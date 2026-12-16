---
name: human-findbugs
description: Scan the codebase for bugs using an iterative multi-agent pipeline
---

# AI-Powered Bug Scanner

Scan this codebase for bugs using an iterative agent pipeline: reconnaissance once, then repeated deep analysis passes that accumulate candidate bugs, followed by triage when no new bugs are found.

## Scope

A scheduled run may be scoped: its arguments carry `--since <sha>`, the commit the previous run started on. Without `--since`, the run sweeps the whole codebase, as does every run started by hand.

For a scoped run, list what changed:

```bash
git merge-base --is-ancestor <sha> HEAD && git diff --name-only <sha> HEAD
```

- If the command fails, the commit is unknown here or not in this branch's history: sweep the whole codebase, and say in the report that the scope could not be computed. A scope you cannot compute is not an empty scope.
- If it lists no source file (only docs, or nothing), there is nothing new to look at. Do not initialise the pipeline; report that nothing changed since `<sha>` and stop.
- Otherwise the changed source files are this run's **scope**. Bugs live in the changed lines and in the code that calls them, so the run reads those and nothing else. A run that misses code nobody changed loses nothing: the periodic full sweep reads it.

## Phase 1: Reconnaissance

Initialize the pipeline workspace, then run the recon agent. Set the status to
`running` immediately so the desktop Bugs pane's hunt indicator lights up during
recon, before the iterative analysis phase:

```bash
human pipeline init bugs
human pipeline state set bugs status running
```

```
Task(subagent_type="findbugs-recon", model="opus", prompt="Perform reconnaissance on this codebase. Write your recon report to .human/bugs/.findbugs-recon.md")
```

For a scoped run, append to that prompt: `This run is scoped to the changes since <sha>. Changed files: <the scope>. Assign only these files and the files that call into them directly (find them with human codenav callers, or Grep for the changed exported names), and say in the report that the run is scoped.`

Wait for the recon agent to finish before proceeding.

## Phase 2: Initialize pipeline state

```bash
human pipeline state set bugs iterations 0
human pipeline state set bugs status running
```

Candidates are managed by `human pipeline append` — the analysis agents report findings through it, and it accumulates them in `.human/bugs/.bugs-candidates.md`.

## Phase 3: Iterative Deep Analysis

Repeat the following iteration block. Stop when an iteration finds zero new candidates.

### Iteration step

Read the iteration number and record the candidate count before the round:

```bash
ITER_NUM=$(human pipeline state get bugs iterations)
ITER_NUM=$((ITER_NUM + 1))
BEFORE=$(human pipeline count bugs)
echo "Starting iteration $ITER_NUM (candidates so far: $BEFORE)"
```

Launch all 6 analysis agents **in a single message** so they run in parallel:

```
Task(subagent_type="findbugs-logic", model="sonnet", prompt="Read the recon report at .human/bugs/.findbugs-recon.md and existing candidates at .human/bugs/.bugs-candidates.md. This is iteration ITER_NUM. Analyze the codebase for logic bugs. Report each NEW finding via `human pipeline append bugs` as described in your instructions.")

Task(subagent_type="findbugs-errors", model="sonnet", prompt="Read the recon report at .human/bugs/.findbugs-recon.md and existing candidates at .human/bugs/.bugs-candidates.md. This is iteration ITER_NUM. Analyze the codebase for error handling bugs. Report each NEW finding via `human pipeline append bugs` as described in your instructions.")

Task(subagent_type="findbugs-concurrency", model="sonnet", prompt="Read the recon report at .human/bugs/.findbugs-recon.md and existing candidates at .human/bugs/.bugs-candidates.md. This is iteration ITER_NUM. Analyze the codebase for concurrency bugs. Report each NEW finding via `human pipeline append bugs` as described in your instructions.")

Task(subagent_type="findbugs-api", model="sonnet", prompt="Read the recon report at .human/bugs/.findbugs-recon.md and existing candidates at .human/bugs/.bugs-candidates.md. This is iteration ITER_NUM. Analyze the codebase for API and security bugs. Report each NEW finding via `human pipeline append bugs` as described in your instructions.")

Task(subagent_type="findbugs-time", model="sonnet", prompt="Read the recon report at .human/bugs/.findbugs-recon.md and existing candidates at .human/bugs/.bugs-candidates.md. This is iteration ITER_NUM. Analyze the codebase for time and number bugs: time zones, date arithmetic, duration units, integer overflow and floating point. Report each NEW finding via `human pipeline append bugs` as described in your instructions.")

Task(subagent_type="findbugs-lifecycle", model="sonnet", prompt="Read the recon report at .human/bugs/.findbugs-recon.md and existing candidates at .human/bugs/.bugs-candidates.md. This is iteration ITER_NUM. Analyze the codebase for lifecycle and state bugs: stuck states, missing and illegal transitions, work that outlives its owner, and cleanup on one path only. Report each NEW finding via `human pipeline append bugs` as described in your instructions.")
```

For a scoped run, append to every analysis agent's prompt: `This run is scoped to the changes since <sha>: analyze only the files assigned to you, and read other files only to follow a call into or out of them. In later iterations, vary your approach within those files rather than widening to the rest of the codebase.`

Wait for all 6 agents to finish.

### Check convergence

Compare the candidate count against the pre-round count and update state:

```bash
AFTER=$(human pipeline count bugs)
NEW_TOTAL=$((AFTER - BEFORE))
human pipeline state set bugs iterations $ITER_NUM
echo "Iteration $ITER_NUM: $NEW_TOTAL new candidates. Total: $AFTER"
```

**Decision point:**
- If `NEW_TOTAL` is **0** → proceed to Phase 4 (Triage)
- If `NEW_TOTAL` is **> 0** → go back to "Iteration step" and repeat

## Phase 4: Triage

Update state to triaging:

```bash
human pipeline state set bugs status triaging
```

Take the report path once. `human pipeline report bugs` names a new timestamped
file on every call, so the triage agent and the filing phase must share this one:

```bash
REPORT=$(human pipeline report bugs)
```

Run the triage agent to validate, deduplicate, and produce the final report:

```
Task(subagent_type="findbugs-triage", model="opus", prompt="Read all candidate findings from .human/bugs/.bugs-candidates.md and the recon report from .human/bugs/.findbugs-recon.md. Validate each finding against the actual code, deduplicate, assign final severity, and write the final report to <$REPORT>. Do NOT clean up — the skill files tickets from your report first and cleans up as its final step.")
```

## Phase 5: File confirmed bugs as tickets

Every finding that survived triage becomes a bug ticket so it appears in the
Bugs pane for triage or an autonomous fix run. Do this only for findings the
triage report kept (never for the excluded false positives).

This scan may run every day. The daemon remembers which ticket carries each
finding, keyed by the finding's **identity**, so a finding is filed once: while
its ticket is open, or after it was closed without a shipped fix, nothing new is
filed; if its fix shipped and the finding is back, it is filed again as a
regression. That only works if the identity is the same on every run:

    <file path>::<enclosing symbol>::<category>

- **file path**: repository-relative, as in the report.
- **enclosing symbol**: the function, method or type that contains the defect,
  as the language names it (`Store.Save`, `parseConfig`, `UserController#update`).
  For a defect at file level (a package variable, a config key), use `-`.
- **category**: the report's category, in lower case (`logic`, `error-handling`,
  `concurrency`, `api-security`).

Never put a line number or the title's wording into the identity: both change
between runs while the defect stays the same.

1. Read the final report written by triage, at `$REPORT`.

2. For EACH finding in the report, in report order (Critical → High → Medium →
   Low; the report is already ranked by severity and confidence), file one bug
   ticket.

   **Authoring principle:** describe the *outcome* and the *evidence* for it.
   Name the parts involved, but do not dictate the remedy — a prescribed fix
   silently becomes the reviewer's acceptance criterion, so a cheaper or more
   correct approach reads as a deviation from spec. Do not rely on a `file:line`
   to carry meaning either: it rots between scan and fix, and a stale pointer
   must not read as a failed criterion. State what must become true and let the
   fixer choose how.

    ```bash
    human bug create "<finding title>" \
      --scan findbugs \
      --finding "<file path>::<enclosing symbol>::<category>" \
      --description "$(cat <<'BUG_EOF'
    **Severity**: <severity> · **Confidence**: <confidence>
    **Observed at** (as of the scan; may have moved — a pointer, not a spec): <file>:<line> in <symbol> (<category>)

    <description>

    **Impact**: <impact>

    **Evidence**:
    ```
    <evidence>
    ```

    **Expected behaviour** (what must become true, however achieved): <outcome>

    **Required approach** (only when an approach is mandatory — state the reason): <constraint + why>

    _Filed automatically by the Findbugs sweep._
    BUG_EOF
    )"
    ```

   Emit the `**Required approach**` line only when a specific approach is
   genuinely mandatory (state the reason); omit it entirely otherwise.

   `human bug create` files on the configured PM group with the tracker's native
   defect type, so each ticket lands in the Bugs pane exactly like a hand-filed
   bug. It prints one tab-separated line:

   - `<key>  <url>`: filed.
   - `<key>  <url>  regression of <old key>`: filed; the earlier fix did not hold.
   - `<key>  <url>  skipped: open` or `skipped: declined`: nothing filed;
     `<key>` is the earlier ticket that already covers this finding. This is the
     expected outcome on a repeat run, not an error.

   If the command fails, for example because no daemon is reachable, file nothing
   more and report the findings that were not filed. Do not fall back to creating
   tickets another way: without the daemon's record of what was filed, every
   repeat run would file the same findings again.

3. If the report contains **zero** surviving findings, file nothing — the pane's
   "No open bugs" state is the correct "nothing found" outcome.

## Phase 6: Clean up

After all tickets are filed, remove the sweep's intermediate files (this also
clears the hunt indicator). The timestamped report is kept.

    ```bash
    human pipeline cleanup bugs
    ```

## After completion

Tell the user:
- The scope: the whole codebase, or the changes since `<sha>` (how many files)
- How many iterations ran before convergence
- How many bugs were found (by severity)
- How many bug tickets were filed
- The path to the final report
- Any critical findings that need immediate attention
