# Documentation Index

Canonical entry point for `tagteam` documentation.

## Finding and updating records

- Track unresolved work in [TODO](TODO.md) and check coverage in the [test ledger](TEST_LEDGER.md). Distinguish a scenario from a passing run.
- For historical evidence, look up the [archive ledger](archive/LEDGER.md) by original path. Open only the matching record and preserve its digest.
- Before archiving a report, link unresolved items to their evidence and acceptance criteria. Report changed paths, checks run or skipped, and remaining risks.

## Start here

- [README](../README.md) — install, quick start, all run modes, configuration,
  run artifacts, TUI usage, troubleshooting, and `v1.2.1` release highlights.
  Serves as the user manual.
- [AGENTS.md](../AGENTS.md) — repo-wide contract for coding agents (authoritative
  on conflict).
- [CONTRIBUTING](../CONTRIBUTING.md) — development workflow and PR expectations.

## Reference docs

- [Architecture](ARCHITECTURE.md) — components, run flow, data model, extension
  points, live status/TUI datapath, known risks.
- [Deterministic replay contract and operator guide](DETERMINISTIC_REPLAY.md) —
  immutable execution authority, sequenced adapter operations, uncertain-effect
  recovery, panel budgets, migration, and current limitations.
- [Control Plane Contract](CONTROL_PLANE_CONTRACT.md) — draft versioned producer
  contract, bounded read operations, authority boundary, and MCP lifecycle
  gates.
- [Implementation Diagrams](IMPLEMENTATION_DIAGRAMS.md) — Mermaid diagrams of the
  component map, live status/TUI flow, run loop, and failure classification.
- [Test Ledger](TEST_LEDGER.md) — test areas, evidence, latest results, and
  known gaps.
- [Release Security](RELEASE_SECURITY.md) — published checksums, SBOMs,
  keyless signatures, provenance attestations, and consumer verification.
- [TODO](TODO.md) — active engineering follow-ups, including quarantined relay
  recovery work.
- Error logs — record new run failures and their repair status under
  `docs/logs/errors/`.

## Historical records

- [Archive ledger](archive/LEDGER.md) — completed audits, repair campaigns,
  release comparisons and incident records. Not current guidance; open an entry
  only for provenance.

## Policies

- [Security Policy](../SECURITY.md)
- [Code of Conduct](../CODE_OF_CONDUCT.md)
- [License](../LICENSE)
