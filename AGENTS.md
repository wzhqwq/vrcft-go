# Repository Working Guide

## Start Here

- Read `README.md` for the repository entry points and common commands.
- Read `docs/project/README.md` for the authoritative package and subsystem map.
- Read `docs/project/archive/2026-12-09-project-completion/` only when historical milestone and status evidence is relevant. There is no active milestone or generated project status report.
- Package ownership, responsibilities, dependencies, and executable checks live in `docs/project/packages/`.
- Cross-package subsystem contracts live in `docs/project/subsystems/`.
- Approved designs live in `docs/superpowers/specs/`; implementation plans live in `docs/superpowers/plans/`.

Use `rg --files` to locate files and `rg '<symbol-or-term>'` to trace code or requirements. Before editing, inspect `git status --short` and preserve unrelated user changes.

## Fixed Go Build Cache

All Go build, test, vet, generate, and run commands must reuse the repository-local cache at `.go-gocache/`. `GOCACHE` must be an absolute path.

Initialize it once in each PowerShell session from the repository root:

```powershell
$repoRoot = (git rev-parse --show-toplevel).Trim()
$env:GOCACHE = Join-Path $repoRoot '.go-gocache'
New-Item -ItemType Directory -Force -Path $env:GOCACHE | Out-Null
```

For a POSIX shell:

```sh
repo_root=$(git rev-parse --show-toplevel)
export GOCACHE="$repo_root/.go-gocache"
mkdir -p "$GOCACHE"
```

Keep this cache between commands, tasks, and sessions. Do not run `go clean -cache` and do not delete `.go-gocache/` during ordinary builds, test failures, branch changes, or task cleanup.

Clear only `.go-gocache/` when a reproducible Go command reports cache corruption or the same cache-related compilation error persists after one retry. Record the triggering error before clearing it. Never clear the global Go module cache as a substitute; `GOMODCACHE` is outside this project cache policy.

## Working With Project Evidence

- Run the narrowest relevant package checks while developing, then the plan- or package-spec-required checks before completion.
- Set the fixed `GOCACHE` above before every `go test`, `go vet`, `go generate`, `go run`, or build command.
- Keep `projectstatus` available for a future major development cycle. Do not run status generation or freshness checks during routine development; resume them only when a new milestone cycle is defined.
- Generated Go files must be changed through their repository generator; inspect the resulting diff for unrelated changes.

When requirements disagree, direct user instructions govern, followed by the approved design, implementation plan, and package/subsystem specifications in that order. Archived milestone and status files are historical evidence.
