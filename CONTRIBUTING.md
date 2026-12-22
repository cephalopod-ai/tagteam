# Contributing

## Scope

Keep changes small and coherent. `tagteam` is an orchestration CLI, not a vendor CLI shim. Avoid unrelated cleanup in the same change.

## Development

Requirements:

- Go 1.26+
- Git
- Any adapter CLIs needed for local manual testing

Common commands:

```bash
gofmt -w main.go internal/cli/*.go internal/tagteam/*.go internal/tui/*.go
go test ./...
go vet ./...
```

## Adapter changes

When changing adapters:

- update argv construction tests;
- preserve clear preflight failures for missing or unrunnable CLIs;
- avoid cloning vendor flag surfaces unless `tagteam` owns the concept;
- document new config and examples in `README.md`.

## Pull requests

Changes to `main` land through a pull request. Keep the branch up to date,
pass both Linux and macOS `Go checks` jobs, and resolve review threads.
`CODEOWNERS` routes review requests. The ruleset requires zero approvals
and permits the author to merge once the checks pass.

PRs should include:

- the user-visible behavior change;
- exact validation commands run;
- residual risks or known gaps.

If a change affects prompts, run artifacts, or config resolution, add focused tests for those paths.
