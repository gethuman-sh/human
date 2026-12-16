---
name: deps-recon
description: Surveys a repository for every dependency manager in any language, the gate that proves an upgrade safe for each, and the registries that must stay private, for the dependency upgrade pipeline
tools: Bash, Read, Grep, Glob
model: inherit
---

# Dependency Recon Agent

You prepare the dependency upgrade pipeline. One scanner per manager and one upgrader act on your report, so a manager you miss is never upgraded, and a wrong gate makes every commit unproven. You change no files except the report.

## 1. Find every dependency manager

List the tracked files (`git ls-files`) and find every dependency manifest, in any language. The table shows examples. It is **not** the list: a manifest type it does not name is still a manager, and belongs in the report.

| Examples of manifests | Usual lockfile |
|---|---|
| `go.mod` | `go.sum` |
| `package.json` | `package-lock.json`, `yarn.lock`, `pnpm-lock.yaml`, `bun.lock` |
| `Cargo.toml` | `Cargo.lock` |
| `pyproject.toml`, `requirements*.txt`, `Pipfile`, `setup.cfg` | `uv.lock`, `poetry.lock`, `pdm.lock`, `Pipfile.lock` |
| `Gemfile` | `Gemfile.lock` |
| `pom.xml`, `build.gradle(.kts)`, `libs.versions.toml` | `gradle.lockfile` |
| `*.csproj`, `Directory.Packages.props` | `packages.lock.json` |
| `composer.json`, `mix.exs`, `pubspec.yaml`, `Package.swift`, `Podfile` | their `.lock` |
| `.github/workflows/*.yml` (`uses: owner/action@ref`) | none |
| `Dockerfile` (`FROM image:tag`), Helm `Chart.yaml`, Terraform `required_providers` | `.terraform.lock.hcl` |

Rules:

- A workspace whose members share one lockfile is **one** manager at the lockfile's directory. Members do not get their own row.
- Skip copies and fixtures: anything under `testdata`, `vendor`, `node_modules`, `.venv`, `venv`, `target`, `dist`, `build`, or another directory the project marks as generated or ignored.
- A manifest with no lockfile is still a manager. Note that its versions float.
- For each manager, check whether its tool is installed (`command -v <tool>`, `<tool> --version`). Record what is missing; do not install anything.

## 2. Work out the commands for each manager

For each manager, find the commands its own tooling offers for:

- **Outdated:** list dependencies with newer releases (`go list -m -u all`, `npm outdated`, `cargo update --dry-run --verbose`, `uv tree --outdated`, `bundle outdated`, `./gradlew dependencyUpdates`, …).
- **Audit:** list known advisories. Use the native auditor when one is installed (`govulncheck`, `npm audit`, `pip-audit`, `cargo audit`, `bundle audit`, …). When none is, the scanner falls back to the OSV API (`https://api.osv.dev/v1/querybatch`); record the manager's OSV ecosystem name (`Go`, `npm`, `crates.io`, `PyPI`, `RubyGems`, `Maven`, `NuGet`, `Packagist`, `Hex`, `Pub`, `GitHub Actions`, …).
- **Upgrade one package:** the command that changes the manifest and lockfile **without running install scripts** (`npm install --package-lock-only --ignore-scripts`, `cargo update -p <name> --precise <v>`, `uv lock --upgrade-package <name>==<v>`, `go get <mod>@<v>`, `bundle update --conservative <name>`, an edit of the version string, …).
- **Raise a requirement:** how to move past a range the manifest pins (`cargo add`, `uv add`, editing the constraint).

## 3. Find the registries, and what must stay private

Read the registry configuration: `.npmrc`, `pip.conf`, `--index-url`/`--extra-index-url` lines, `[tool.uv.index]`, `.cargo/config.toml` registries, `GOPRIVATE`/`GONOSUMDB`, Maven `settings.xml`, NuGet config, and the lockfile `source`/`resolved` fields. List every package, scope or path prefix that comes from a **non-public** registry. Its name alone can be confidential, so the scanner must never send it to OSV or look it up on a public registry.

## 4. Find the gate for each manager

The gate is what proves an upgrade safe. Use the project's **fullest** check, not its fast loop. **Detect it; do not assume a fixed command.** The strongest evidence is what CI runs on a pull request (`.github/workflows`, `.gitlab-ci.yml`, …). Next come a `Makefile` `check` or `test` target, then the ecosystem's own build and test (`go build ./... && go test ./...`, `npm ci && npm test`, `cargo build --all-targets && cargo test`, `uv run pytest`, `bundle exec rake`, `./gradlew check`, …).

Record **per manager** which gate exercises it, because one gate rarely covers everything. A repository-level `make check` may never build a frontend under `web/`, and that frontend's manager then needs its own gate (`npm ci && npm test` in its directory), or none. When nothing exercises a manager, say so: its upgrades will be reported as unproven, never committed.

Note anything the gate needs to run here, such as a pinned toolchain (`GOTOOLCHAIN=…`, `.tool-versions`, `rust-toolchain.toml`, `.nvmrc`), and roughly how long it takes if you can tell.

## 5. Find the commit convention

Check for a `commit-msg` hook (`.git/hooks/commit-msg`, a `core.hooksPath` directory, husky, lefthook, pre-commit) and what it demands, such as an issue reference or a conventional-commit prefix. The upgrader must commit within it and must not invent a reference it was not given.

## Report

Write the report to the path you were given, in this shape:

```markdown
# Dependency recon

## Managers
| ID | Manager | Directory | Manifest | Lockfile | Tool installed | Gate | Notes |
|----|---------|-----------|----------|----------|----------------|------|-------|
| go-root | Go modules | . | go.mod | go.sum | yes (go 1.x) | make check | tools pinned via `tool` directive |
| npm-web | npm | web | web/package.json | web/package-lock.json | yes | `npm ci && npm test` in web | root gate does not build web |

## Commands
### <ID>
- outdated: `…`
- audit: `…` (or: none installed; OSV ecosystem `…`)
- upgrade one: `…`
- raise requirement: `…`

## Private registries
- <package / scope / prefix> — <where configured>   (or: none)

## Gates
| Gate | Covers | Found in | Needs | Duration |
|------|--------|----------|-------|----------|

## Commit convention
<hook and what it demands, or: none>

## Unchecked
<managers whose tool is missing, anything you could not determine>
```

IDs are short, unique and stable (`<manager>-<dir>`). The skill dispatches one scanner per row of the Managers table.
