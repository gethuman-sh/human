---
name: human-gardening
description: Analyze codebase health and suggest refactorings using a multi-agent pipeline
---

# Codebase Health Gardening

Analyze this codebase's hygiene: its domain model, the coherence of its architecture, duplication, complexity, conventions, how costly it is to change, and performance debt. The pipeline has four phases: survey, deep analysis, triage, and optional fix.

## Modes

Read `$ARGUMENTS` first.

- **Scheduled run**: `--file-tickets`. The daemon starts this on the project's `scans:` schedule. Run Phases 1 to 3, then file one ticket per finding (see "Scheduled run: file one ticket per finding") and stop. Never ask the user anything: nobody is there. Each ticket's fix run is `/human-refactor`, which lands the refactoring only behind a behaviour-preservation proof.
- **Hand run**: anything else. Run every phase below.

## Phase 1: Survey

Initialize the pipeline, then run the survey agent:

```bash
human pipeline init gardening
```

This creates `.human/gardening/` and prints the pipeline paths (`root`, `candidates`, `state`). Note the `candidates` path — you pass it to the triage agent in Phase 3.

```
Task(subagent_type="gardening-survey", model="opus", prompt="Survey this codebase for health analysis. Write your survey report to .human/gardening/.gardening-survey.md")
```

Wait for the survey agent to finish before proceeding.

## Phase 2: Deep Analysis (parallel)

Launch all 7 analysis agents **in a single message** so they run in parallel:

```
Task(subagent_type="gardening-architecture", model="sonnet", prompt="Read the survey report at .human/gardening/.gardening-survey.md, then analyze the codebase's architecture: violations of its declared rules, recurring concerns solved in different styles in different areas, boundary violations, leaky abstractions, god packages and missing abstractions. Report each finding with `human pipeline append gardening`")

Task(subagent_type="gardening-domain", model="sonnet", prompt="Read the survey report at .human/gardening/.gardening-survey.md, then analyze the codebase's domain model for imbalanced domain types, duplicated domain concepts, missing domain concepts and ambiguous domain terms. Report each finding with `human pipeline append gardening`")

Task(subagent_type="gardening-duplication", model="sonnet", prompt="Read the survey report at .human/gardening/.gardening-survey.md, then analyze the codebase for structural clones, repeated patterns, and extractable utilities. Report each finding with `human pipeline append gardening`")

Task(subagent_type="gardening-complexity", model="sonnet", prompt="Read the survey report at .human/gardening/.gardening-survey.md, then analyze the codebase for long functions, deep nesting, cyclomatic complexity, and dead code. Report each finding with `human pipeline append gardening`")

Task(subagent_type="gardening-hygiene", model="sonnet", prompt="Read the survey report at .human/gardening/.gardening-survey.md, then analyze the codebase for naming inconsistencies, test health issues, dependency problems, and convention violations. Report each finding with `human pipeline append gardening`")

Task(subagent_type="gardening-maintainability", model="sonnet", prompt="Read the survey report at .human/gardening/.gardening-survey.md, then analyze how costly the codebase is to change: untested risky areas, fragile modules, and small changes of meaning that touch many places. Report each finding with `human pipeline append gardening`")

Task(subagent_type="gardening-performance", model="sonnet", prompt="Read the survey report at .human/gardening/.gardening-survey.md, then analyze the codebase for performance debt: N+1 calls, remote calls in loops, missing limits, unbounded growth, blocking on hot paths and over-eager polling. Report each finding with `human pipeline append gardening`")
```

The append command writes all findings into the shared candidates file race-free, so the agents can run in parallel without coordinating.

Wait for all 7 agents to finish before proceeding.

## Phase 3: Triage

Check how many candidates the analysis agents reported with `human pipeline count gardening`, then run the triage agent to validate, assess compound impact, and produce the final report with health scorecard:

```
Task(subagent_type="gardening-triage", model="opus", prompt="Read the survey report at .human/gardening/.gardening-survey.md and all candidate findings from the candidates file at <candidates path from `human pipeline init gardening`>. Validate every finding against actual code, assess compound impact, compute health scorecard grades, and write the final gardening report to the path from `human pipeline report gardening`")
```

## Phase 4: Create Ticket

**Hand run only.**

After the triage report is complete:

1. Read the final gardening report from `.human/gardening/gardening-*.md` (the one just written by triage).
2. Resolve the destination with `human tracker topology`: in split topology the gardening ticket belongs on the `engineering` tracker; in single mode (no `engineering` entry in the output) it goes on the `pm` tracker, which carries the whole ticket lifecycle. If the project is ambiguous, ask the user via `AskUserQuestion`: "Which tracker and project should the gardening ticket be created on? (e.g., 'linear --project=HUM' or 'github --project=myorg/myrepo')"
3. Create the ticket with:
   - **Title**: "Codebase gardening: <N> findings (<health summary>)" — e.g., "Codebase gardening: 12 findings (3 high, 5 medium, 4 low)"
   - **Description**: The full gardening report content (health scorecard, findings, fix plans, recommended order)

```bash
human <tracker> issue create --project=<PROJECT> "<title>" --description "$(cat .human/gardening/<report-file>.md)"
```

The ticket key is returned by the command. This ticket can then be executed with `/human-execute <KEY>`.

## Phase 5: Fix (optional)

After the ticket is created, present the user with three choices:

- **(A) Apply all high-impact fixes**: For each high-impact finding, in the order recommended by the triage report: run the project's tests before, apply the refactoring, run its tests after, then its lean lint, and create an atomic commit referencing the finding. Detect what the project provides the way `human-done` does — a `Makefile` `test`/`lint` target, else per-ecosystem tools (`npm test` + `npm run lint`, `go test ./...` + `go vet ./...`/`golangci-lint run`, `pytest` + `ruff`, `cargo test` + `cargo clippy`); run only what exists, and if the project offers no test runner, say so plainly. Revert the change if tests fail.
- **(B) Choose individual fixes**: Present the numbered list of findings. The user picks which ones to fix. Apply each chosen fix using the same test-before/refactor/test-after/lint/commit cycle.
- **(C) Skip fixes**: No fixes applied now. The user can run `/human-execute <KEY>` later to execute the fix plan from the ticket.

## Scheduled run: file one ticket per finding

Read the final gardening report. File a ticket for each finding that is:

- **Confidence** `certain` or `likely`. A `possible` finding is a guess, and a refactoring nobody is sure is needed is churn.
- **Independent** `yes`. A finding that depends on another waits: once the one it depends on has shipped, a later run reports it as independent.

Take them in report order, which puts the highest impact first, and file **at most 10 new tickets per run**. A skipped filing (see below) does not count toward the ten. Every ticket becomes a fix run, a review and a pull request, so a run that files forty tickets buys a backlog nobody can absorb; the findings left over this time come back next time, and the ledger keeps them from being filed twice.

```bash
human bug create "<finding title>" \
  --scan gardening --finding "<the finding's Identity line from the report>" \
  --area "<the finding's Area line from the report>" \
  --description "<the finding's entry from the report: file, symbol, category, impact, evidence, why it matters, fix plan, effort, fix kind>"
```

Use the **Identity** line verbatim: the triage chose it so it names the problem, never a line number, which moves with every edit above it and would file the same finding again. While a finding's ticket is open, or after it was closed without a shipped fix, the command prints `skipped: open` or `skipped: declined` with the earlier ticket's key and files nothing. That is the expected outcome on a repeat run, not an error. If the fix shipped and the finding is back, it is filed as a regression of the earlier ticket.

Report how many tickets were filed and how many skipped, with their keys, and how many qualifying findings were left for the next run by the cap.

## After completion

In a scheduled run, the report from "Scheduled run: file one ticket per finding" is the whole summary. In a hand run, tell the user:
- The overall health scorecard grades (A-F per dimension)
- How many findings were identified (by impact level)
- The path to the final report
- The ticket key (for `/human-execute`)
- Any critical structural issues that need immediate attention
- If fixes were applied, how many succeeded and how many were reverted
