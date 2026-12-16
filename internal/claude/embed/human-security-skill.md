---
name: human-security
description: Scan the codebase for security vulnerabilities using an iterative multi-agent pipeline
---

# AI-Powered Security Scanner

Scan this codebase for security vulnerabilities using an iterative agent pipeline: attack surface mapping once, then repeated specialized scanning passes that accumulate candidate findings, followed by exploitation analysis and triage when no new findings emerge.

## Scope

A scheduled run may be scoped: its arguments carry `--since <sha>`, the commit the previous run started on. Without `--since`, the run sweeps the whole codebase, as does every run started by hand.

For a scoped run, list what changed:

```bash
git merge-base --is-ancestor <sha> HEAD && git diff --name-only <sha> HEAD
```

- If the command fails, the commit is unknown here or not in this branch's history: sweep the whole codebase, and say in the report that the scope could not be computed. A scope you cannot compute is not an empty scope.
- If it lists no source file (only docs, or nothing), there is nothing new to look at. Do not initialise the pipeline; report that nothing changed since `<sha>` and stop.
- Otherwise the changed source files are this run's **scope**. A vulnerability enters with a changed line, or with a changed path that now reaches old code, so the run reads the changed files and what calls them or is called from them. A run that misses code nobody changed loses nothing: the periodic full sweep reads it.

## Phase 1: Attack Surface Mapping

Initialize the pipeline (creates `.human/security/` and prints the candidates/state paths), then run the surface mapper:

```bash
human pipeline init security
```

```
Task(subagent_type="security-surface", model="opus", prompt="Map the attack surface of this codebase. Write your report to .human/security/.security-surface.md")
```

For a scoped run, append to that prompt: `This run is scoped to the changes since <sha>. Changed files: <the scope>. Map the whole surface as usual, but assign to the scanning agents only the changed files, the files that call into them directly, and the files they call (find them with human codenav callers and callees, or Grep for the changed exported names). Assign security-deps a manifest only if it changed. Say in the report that the run is scoped.`

Wait for the surface mapper to finish before proceeding.

## Phase 2: Initialize pipeline state

The candidates file is managed by `human pipeline append` — do not create it by hand. Just seed the shared state:

```bash
human pipeline state set security iterations 0
human pipeline state set security status running
```

## Phase 3: Iterative Specialized Scanning

Repeat the following iteration block. Stop when an iteration finds zero new candidates.

### Iteration step

Determine the iteration number and snapshot the candidate count before the round:

```bash
ITER_NUM=$(human pipeline state get security iterations)
ITER_NUM=$((ITER_NUM + 1))
BEFORE=$(human pipeline count security)
echo "Starting iteration $ITER_NUM with $BEFORE existing candidates"
```

Launch all 10 scanning agents **in a single message** so they run in parallel:

```
Task(subagent_type="security-injection", model="sonnet", prompt="Read the attack surface report at .human/security/.security-surface.md and existing candidates at .human/security/.security-candidates.md. This is iteration ITER_NUM. Analyze the codebase for injection and input validation vulnerabilities. Report each new finding via `human pipeline append security` as described in your output format.")

Task(subagent_type="security-auth", model="sonnet", prompt="Read the attack surface report at .human/security/.security-surface.md and existing candidates at .human/security/.security-candidates.md. This is iteration ITER_NUM. Analyze the codebase for authentication, authorization, and session management vulnerabilities. Report each new finding via `human pipeline append security` as described in your output format.")

Task(subagent_type="security-secrets", model="sonnet", prompt="Read the attack surface report at .human/security/.security-surface.md and existing candidates at .human/security/.security-candidates.md. This is iteration ITER_NUM. Scan the codebase and git history for leaked secrets, hardcoded credentials, and weak cryptography. Report each new finding via `human pipeline append security` as described in your output format.")

Task(subagent_type="security-deps", model="sonnet", prompt="Read the attack surface report at .human/security/.security-surface.md and existing candidates at .human/security/.security-candidates.md. This is iteration ITER_NUM. Audit dependencies for known vulnerabilities and supply chain risks. Report each new finding via `human pipeline append security` as described in your output format.")

Task(subagent_type="security-infra", model="sonnet", prompt="Read the attack surface report at .human/security/.security-surface.md and existing candidates at .human/security/.security-candidates.md. This is iteration ITER_NUM. Analyze configuration files, Dockerfiles, CI pipelines, and infrastructure settings for security misconfigurations. Report each new finding via `human pipeline append security` as described in your output format.")

Task(subagent_type="security-ssrf", model="sonnet", prompt="Read the attack surface report at .human/security/.security-surface.md and existing candidates at .human/security/.security-candidates.md. This is iteration ITER_NUM. Analyze the codebase for server-side request forgery (SSRF) — user-controlled input reaching outbound request sinks, missing egress restrictions, and cloud metadata endpoint exposure. Report each new finding via `human pipeline append security` as described in your output format.")

Task(subagent_type="security-deserialization", model="sonnet", prompt="Read the attack surface report at .human/security/.security-surface.md and existing candidates at .human/security/.security-candidates.md. This is iteration ITER_NUM. Analyze the codebase for insecure deserialization and software/data-integrity failures — untrusted bytes into decoders, prototype pollution, unsigned artifacts, and dependency confusion. Report each new finding via `human pipeline append security` as described in your output format.")

Task(subagent_type="security-promptinjection", model="sonnet", prompt="Read the attack surface report at .human/security/.security-surface.md and existing candidates at .human/security/.security-candidates.md. This is iteration ITER_NUM. Analyze the codebase for prompt injection and unsafe agent design — untrusted text reaching a model's instructions, model output used without checks, and agents with more authority than their task needs. Report each new finding via `human pipeline append security` as described in your output format.")

Task(subagent_type="security-abuse", model="sonnet", prompt="Read the attack surface report at .human/security/.security-surface.md and existing candidates at .human/security/.security-candidates.md. This is iteration ITER_NUM. Analyze the codebase for abuse and resource exhaustion — missing rate limits, unbounded input and output, expensive work on demand, and business flows that can be replayed or raced. Report each new finding via `human pipeline append security` as described in your output format.")

Task(subagent_type="security-privacy", model="sonnet", prompt="Read the attack surface report at .human/security/.security-surface.md and existing candidates at .human/security/.security-candidates.md. This is iteration ITER_NUM. Analyze the codebase for personal data exposure — personal data in logs, errors and telemetry, sent to third parties, kept without a retention limit, or returned to callers who do not need it. Report each new finding via `human pipeline append security` as described in your output format.")
```

For a scoped run, append to every scanning agent's prompt: `This run is scoped to the changes since <sha>: analyze only the files assigned to you, and read other files only to follow a data flow into or out of them. In later iterations, vary your approach within those files rather than widening to the rest of the codebase.`

Wait for all 10 agents to finish.

### Check convergence

Compare the candidate count against the pre-round snapshot (`human pipeline append` deduplicates, so the count only grows for genuinely new findings):

```bash
AFTER=$(human pipeline count security)
NEW_TOTAL=$((AFTER - BEFORE))
echo "Iteration $ITER_NUM: $NEW_TOTAL new candidates. Total: $AFTER"
```

Update the shared state:

```bash
human pipeline state set security iterations $ITER_NUM
human pipeline state set security last_new_candidates $NEW_TOTAL
human pipeline state set security total_candidates $AFTER
```

**Decision point:**
- If `NEW_TOTAL` is **0** → proceed to Phase 4 (Exploitation Analysis)
- If `NEW_TOTAL` is **> 0** → go back to "Iteration step" and repeat

## Phase 4: Exploitation Analysis

Update state:

```bash
human pipeline state set security status chains
```

Run the attack chain agent to connect individual findings into exploitable paths:

```
Task(subagent_type="security-chains", model="opus", prompt="Read all candidate findings from .human/security/.security-candidates.md and the attack surface map from .human/security/.security-surface.md. Trace data flows to build attack chains that connect individual candidate findings into exploitable paths. Reference candidates by their C-NNN IDs. Write your analysis to .human/security/.security-chains.md")
```

Wait for the chain analysis to finish before proceeding.

## Phase 5: Triage

Update state:

```bash
human pipeline state set security status triaging
```

Take the report path once. `human pipeline report security` names a new
timestamped file on every call, so the triage agent and the filing phase must
share this one:

```bash
REPORT=$(human pipeline report security)
```

Run the triage agent to validate, deduplicate, and produce the final report:

```
Task(subagent_type="security-triage", model="opus", prompt="Read all candidate findings from .human/security/.security-candidates.md, the attack chain analysis from .human/security/.security-chains.md, and the surface map from .human/security/.security-surface.md. Validate every finding against actual code, assign severity, and write the final security report to <$REPORT>. Clean up intermediate files when done.")
```

## Phase 6: File confirmed vulnerabilities as tickets

Every vulnerability that survived triage becomes a security ticket, so it appears
in the Security pane and the security fix pipeline can take it on. File only what
the report kept, never the excluded false positives. An attack chain is not a
ticket of its own: fixing the vulnerabilities it links breaks it.

This scan may run every day. The daemon remembers which ticket carries each
finding, keyed by the finding's **identity**: while its ticket is open, or after
it was closed without a shipped fix, nothing new is filed; if its fix shipped and
the finding is back, it is filed again as a regression. The identity must
therefore be the same on every run:

    <file path>::<symbol>::<OWASP code>

- **file path**: repository-relative, as in the report.
- **symbol**: the report's Symbol line: the enclosing function, method or type;
  for a vulnerable dependency, the package name (with the manifest as the file);
  `-` for file-level configuration.
- **OWASP code**: `A01` … `A10`, from the report's category.

Never put a line number or the title's wording into the identity.

**Write for a tracker that may be public.** The ticket is how the fix pipeline
learns of the weakness, and that pipeline confirms and threat-models it itself.
So name the weakness, where it is and what it exposes, and leave out everything
that would help someone attack an unpatched install: no exploitation steps, no
payloads, no proof-of-concept code, no request that triggers it. For a vulnerable
dependency, name the package and the version to move to, never the advisory.

For EACH vulnerability in the report, in report order (Critical → High → Medium → Low):

```bash
human security create "<title naming the weakness, not the attack>" \
  --scan security \
  --finding "<file path>::<symbol>::<OWASP code>" \
  --description "$(cat <<'SEC_EOF'
**Severity**: <severity> · **Confidence**: <confidence> · **Category**: <OWASP code and name>
**Observed at** (as of the scan; may have moved — a pointer, not a spec): <file>:<line> in <symbol>

<the weakness: what the code fails to check, encode, restrict or protect>

**Impact**: <what is exposed if it is exploited, in one or two sentences>

**Expected behaviour** (what must become true, however achieved): <outcome>

_Filed automatically by the security scan._
SEC_EOF
)"
```

`human security create` prints one tab-separated line: `<key>  <url>` when filed,
`... regression of <old key>` when an earlier fix did not hold, and
`... skipped: open` or `skipped: declined` when nothing was filed because the
earlier ticket `<key>` already covers the finding. Skipped is the expected outcome
on a repeat run, not an error.

If the command fails, for example because no daemon is reachable, file nothing
more and report the findings that were not filed. Do not create tickets another
way: without the daemon's record of what was filed, every repeat run would file
the same findings again.

If the report holds no vulnerabilities, file nothing.

## After completion

Tell the user:
- The scope: the whole codebase, or the changes since `<sha>` (how many files)
- How many iterations ran before convergence
- How many vulnerabilities were found (by severity)
- Any critical findings that need immediate attention
- How many security tickets were filed, how many were skipped as already covered, and any regressions
- The path to the final report
- If attack chains were found, highlight the most dangerous one
