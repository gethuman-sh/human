---
name: human-refactor
description: Apply the fix a gardening ticket describes behind a proof — behaviour preserved for a refactoring, production code untouched for added tests, a measured gain for a performance fix — and hand the branch to review only when the proof holds
---

# Refactor Behind a Proof

Apply one refactoring from a ticket a scheduled gardening run filed. Tests and the gate are enough proof for a bug fix, but not for a refactoring: one that breaks an untested path passes every check. So this run pins today's behaviour in tests first, refactors, and hands the branch on only when the pinned tests, the gate and the coverage of the touched lines all say nothing changed.

`$ARGUMENTS` is `<KEY> --board`. The daemon starts this as the fix run of the ticket, in board context: the container cannot push, and after a passing review the daemon's deploy stage opens the pull request and merges it.

## Step 1: Read the ticket

```bash
human assign <KEY>
human get <KEY>
human feedback <KEY> implementation
```

The ticket carries the finding, its evidence, a fix plan and a **Fix kind**: `refactor`, `tests-only` or `performance`. A ticket without the line is a `refactor`. The feedback prints what earlier reviews of this ticket found; take it into the dispatch below.

## Step 2: Baseline

Put the work on the ticket's branch, named after the key in lower case. A retry finds the branch an earlier attempt left and continues on it:

```bash
git switch refactor/<key> 2>/dev/null || git switch -c refactor/<key>
```

Run the project's gate once on the branch before anything changes (its `Makefile` `test` and `lint` targets, else the ecosystem's own). If it fails, the project is broken, not the refactoring, and nothing can be proven against it: end as in case 3 below.

## Step 3: Pin, refactor, prove

```
Task(subagent_type="human-refactorer", model="sonnet", prompt="Apply the fix plan of ticket <KEY> on branch refactor/<key>, which is checked out. Fix kind: <refactor | tests-only | performance>. Commit prefix: <output of `human commits prefix <KEY>`>. Pin today's behaviour of the touched code in tests and commit them first, then make the change the fix kind calls for, then prove the result under the rules in your instructions, and report in your report format. <the feedback from Step 1, if any>")
```

## Step 4: Check the proof yourself

The agent's report is a claim. Before handing anything on, check the two parts of it a wrong report would hide:

```bash
git diff <pin commit> HEAD -- <pinning test files>   # must print nothing
git log --oneline <pin commit>..HEAD                 # the refactoring commit, and nothing else
```

For a **tests-only** fix, check instead that the branch changed no production file:

```bash
git diff --name-only <pin commit>^ HEAD              # test files and test data only
```

For a **performance** fix, measure the gain yourself rather than trusting the reported numbers: run the benchmark 5 times on the pin commit (`git switch --detach <pin commit>`), then 5 times on the branch (`git switch refactor/<key>`), and compare the medians. Less than 10% better is **unproven**.

Run the gate once more on the branch. If any of this disagrees with the report, treat the outcome as **unproven**, with what you found as the reason.

## Step 5: End the run

End in exactly one of these ways:

1. **Proven.** Hand the branch to review. The daemon starts the reviewer, and after a passing review it opens the pull request and merges it:

   ```bash
   human handoff post <KEY> --branch refactor/<key>
   ```

   Do not pass `--review inline`: this run does not review its own work. Record `"exit":"done"`.

2. **Gone.** The code the finding describes is no longer there. Post the clean terminal first, then close the ticket:

   ```bash
   human marker post <KEY> no-fix-needed --field verdict=finding-gone
   human close <KEY>
   ```

   Record `"exit":"done"`. If `human close` fails after the marker is posted, say so in your report and stop: the record stands. Never fall back to a raw provider status command.

3. **Unproven, or the gate fails before any change.** The refactoring does not land. Stop for a person:

   ```bash
   human marker post <KEY> implementation-failed \
     --field reason="<one line: the proof condition that failed, or: the gate fails before any change>" \
     --field kind=exhausted-fix-rounds \
     --field evidence="<the failing condition and the last 40 lines of its output>" \
     --field attempted="<what the two attempts changed>" \
     --field release="<what a person must decide: a behaviour change the plan needs, a test the code lacks, or a broken default branch>"
   ```

   Use `kind=other` when the gate failed before any change. Record `"exit":"needs-human-work"` with the matching `blocker` object.

Then post the run's account on the ticket, in the summary marker and never in a plain comment:

```bash
human marker post <KEY> fix-summary --body-file - <<'SUMMARY'
<the agent's report, and what you checked in Step 4>
SUMMARY
```

Last, record the stage outcome:

```bash
human state set <KEY> stage.implementation --json --body-file - <<'JSON'
{"exit":"done","summary":"<one line: proven, gone, or which condition failed>","evidence":"<the marker just posted, the pin and refactor commits>","unchecked":"<coverage, if the project has no coverage tool; else empty>","next":"<what happens next>"}
JSON
```

<!-- human:include exit-contract -->

<!-- human:include run-end -->

<!-- human:include model-tiers -->

The refactorer runs at `sonnet`: its failure is visible, as a red pinned test, a red gate, lower coverage or a benchmark that did not improve, and this run checks the proof itself before the `opus` reviewer the daemon chains reads the branch.
