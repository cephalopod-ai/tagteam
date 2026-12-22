# tagteam

[![CI](https://github.com/cephalopod-ai/tagteam/actions/workflows/ci.yml/badge.svg)](https://github.com/cephalopod-ai/tagteam/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/cephalopod-ai/tagteam)](https://github.com/cephalopod-ai/tagteam/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.26%2B-00ADD8.svg)](go.mod)
[![Platforms](https://img.shields.io/badge/platforms-macOS%20%7C%20Linux-lightgrey.svg)](#install)

**A standalone Go CLI that runs one or more headless coding agents as one command.**

You already have coding agent CLIs installed — `claude`, `codex`, `agy`, whatever. Running two of them together, one writing code and one reviewing it, means babysitting a handoff: copy the diff, paste it into the other tool, feed the findings back, repeat. `tagteam` makes that combo a single command. You say what you want, it drives the whole back-and-forth, and it saves every brief, diff, review, and test result so you can see exactly what happened instead of trusting a vendor UI.

The multi-agent part is implicit. You don't wire up a pipeline; you pick a mode and go.

| | |
|---|---|
| **Default flow** | `supervisor` writes a brief + reviews → `worker` implements, loops until it passes |
| **Language / runtime** | Go 1.26+, single static binary |
| **Platforms** | macOS (`amd64`/`arm64`), Linux (`amd64`/`arm64`) |
| **Requires** | Git + at least one supported agent CLI already logged in |
| **License** | MIT |

## Contents

- [Highlights](#highlights)
- [What's New In v1.2.1](#whats-new-in-v121)
- [Modes](#modes)
- [Capability-aware job routing](#capability-aware-job-routing)
- [Architecture at a glance](#architecture-at-a-glance)
- [Status](#status)
- [Requirements](#requirements)
- [Observed model-role analysis](#observed-model-role-analysis)
- [Authentication](#authentication)
- [Compatibility issues & rough edges](#compatibility-issues--rough-edges)
- [Install](#install)
- [Quick start](#quick-start)
- [Configuration](#configuration)
- [Run artifacts](#run-artifacts)
- [Deterministic replay and recovery](#deterministic-replay-and-recovery)
- [TUI](#tui)
- [Development](#development)
- [Scope](#scope)
- [License](#license)

## Highlights

- **One command, not a config project.** Pick a mode and go — no pipeline to wire up.
- **Cost-shaped by design.** Put a cheap model on the grunt work and a stronger one on review, or point everything at frontier models and let them fight it out — the roles make the tradeoff explicit.
- **Transparent by default.** Roles are explicit and every brief, diff, review, and test result is written to the external state store under `~/.local/state/tagteam/<repo-id>/runs/<run-id>/` — nothing is hidden behind a vendor UI.
- **Findings loop back automatically.** Reviewed modes feed review findings back to the editor role until the change passes, tests fail, or the round limit is reached.

> [!NOTE]
> **Why it exists:** a quick way to combine agent CLIs without configuring each one from scratch, that still fits enough situations to be worth reaching for by default.
>
> **Why it's simple:** if you're a serious coder who wants fine-grained control over every agent, `tagteam` is probably too simple for you — and that's fine.

## What's New In v1.2.1

`v1.2.1` builds on the stable command, configuration, artifact-schema, and exit-code contracts introduced in `v1.0.0`. This release tightens Git safety and vendor-adapter behavior while preserving all four orchestration modes. Adapter-specific rough edges remain documented in [Compatibility issues & rough edges](#compatibility-issues--rough-edges).

Highlights in `v1.2.1`, as released (current `main` defaults have since moved; see [Quick start](#quick-start) and the model notes below):

- **New default team.** Supervisor and relay flows now default to Claude Opus 4.8 for read-only supervision, GPT-5.6 Terra for implementation, and local Ollama `gemma4:latest` for relay scouting. Codex Sol is the bounded implementation fallback; Agy/Gemini is restricted to scout work.
- **Evidence-based Claude roles.** Claude is supported as a read-only supervisor or adversary. Worker/coder assignments are rejected because substantive Sonnet and Opus implementation runs did not reliably complete Tagteam's edit/output lifecycle; Claude scout assignments remain disabled pending a dedicated trial.
- **Integrated, isolated runs by default.** Default `git_safety = "integrate"` turns dirty work in the selected worktree into a local commit, synchronizes only that checked-out branch with its tracked upstream, then starts from a fresh `tagteam/<run-id>` run branch. It never pushes, touches another worktree, merges unrelated local branches, or resolves conflicts automatically.
- **Clearer Claude failures.** Structured Claude error envelopes are preserved even when the Claude process exits nonzero, so errors such as `error_max_structured_output_retries` remain visible and configured fallback ladders can respond to the real cause.
- **Interactive TUI continuity.** Supervisor, relay, solo, and adversarial workflows remain available without leaving the TUI; solo supports focused implementation or planning, while adversarial mode supports independent audits.
- **Better live-state observability.** In-progress runs publish external `active.json`, richer phase/progress state, and a shared run snapshot surface that powers both the TUI and status-style views.
- **Opt-in JSON repair for malformed contract output.** `--repair-json-with-worker` and `json_repair = "worker"` explicitly allow the selected worker to act as a read-only parser workaround for invalid JSON artifacts; repaired runs are marked degraded with `json_repair_used`.
- **More resilient Claude-heavy setups.** Contract-aware embedded-JSON recovery absorbs fenced/prose Claude responses, self-reported Claude envelope errors enter the existing fallback ladder, cross-process Claude invocations are serialized by default with a fail-closed lock (queued invocations surface as `waiting` in `tagteam status` and the TUI), and the built-in `claude-failover` profile adds target-specific Codex replacements.
- **Persistent findings and safer continuation.** `tagteam findings` exposes unresolved findings across historical runs, while `resume` and `transfer` preserve integrity, baseline, and acceptance gates instead of silently treating the latest run as authoritative.

## Modes

| Mode | Flag | Roles | Best for |
|---|---|---|---|
| **Supervisor** *(default)* | *(none needed)* | `supervisor` writes a brief + reviews (read-only by default) → `worker` implements | Zero-config default with a strong review loop |
| **Relay** | `--relay` / `--mode relay` | cheap read-only `scout` recon → write-enabled `coder` → stronger read-only `supervisor` reviews/arbitrates | Cost-aware pipeline with reconnaissance before editing |
| **Solo** | `--solo <adapter[:model]>` / `--mode solo` | one implementation or planning agent, nothing else | Focused work without leaving Tagteam or the TUI; output explicitly reports `review=none` |
| **Adversarial** | `--mode adversarial` | `coder` implements → independent `adversary` reviews | Audits and intentionally independent review loops |

> [!TIP]
> In every reviewed mode (supervisor, relay, adversarial), findings loop back into the editor role until the change passes review, tests fail, or the round limit is reached. When the limit hits with unresolved blocker/major findings, `tagteam` stops asking for edits and instead asks both agents for final "what remains incomplete / what do you dispute" reports. Solo mode runs once and never pretends to be reviewed.

## Capability-aware job routing

Modes answer *how* a team works. A **job** answers *what kind of work this is*,
and lets Tagteam pick both the workflow and the agents:

```text
job  →  workflow (mode)  →  agent per slot
```

```bash
tagteam route --list                       # jobs and agent cards
tagteam route --job audit                  # explain a decision without running anything
tagteam run --job scoped_patch "fix the retry backoff"
tagteam run --job audit --explain-route "audit the billing refactor"
```

Routing is **advisory over the same role boundaries every other path enforces**:
a routed team is validated exactly like a hand-selected one, so Claude is still
review-only, `agy`/Gemini is still scout-only, and an operator flag always wins.

| Job | Workflow | Shape |
|---|---|---|
| `scoped_patch` | supervisor | high-coding editor, independent-family reviewer |
| `problem_solving` | supervisor | reasoning-first editor and reviewer, 3 rounds |
| `audit` | adversarial | any competent editor, high-audit reviewer from another family |
| `research` | relay | cheap scout, strong planner as supervisor |
| `deep_scan` | relay | large-context scout (>= 200k tokens), planning-heavy supervisor |

**Precedence.** `--job` fills only what you left open. An explicit `--mode`,
`--solo`, `--relay`, `--rounds`, `--worker`, `--supervisor`, `--reviewer`,
`-mc`, `-ma`, or `--scout` — or a profile that sets the same key — is recorded
as `source: "operator"` and never re-selected. Router-chosen alternates are
*appended* behind configured fallbacks; routing never removes a fallback you
configured.

**Availability.** Routing is deterministic and offline by default and records
`availability_mode: "assumed"`. Add `--route-probe` to detect installed and
runnable adapters first (the same detection `tagteam doctor` uses) and have
unavailable adapters rejected with a reason. Use `--route-exclude` to take an
agent key, an adapter id, or a full `adapter:model` target out of routing —
that is the honest way to express "this provider is out of quota right now",
since Tagteam does not guess quota state.

**Failure is loud.** If no candidate can staff a slot, the run stops with
exit code 4 and lists every rejection reason. Family diversity is a stated job
requirement, so an audit never quietly falls back to a same-family reviewer;
the error tells you to pin the slot, exclude fewer agents, or set
`diverse_reviewer = false`.

### Capability vocabulary

Agent cards rate targets on a closed vocabulary at levels
`none | low | medium | high | max` (equivalently `0`-`4`):

`coding`, `reasoning`, `research`, `planning`, `audit`, `context`, `tool_use`,
`autonomy`, `speed`, `reliability`, `cost` (cost rates *cost efficiency* —
higher means cheaper).

The built-in roster and job catalog are editorial priors for the maintained
operator roster, not measurements. Retune them, and add your own providers, in
user config; entries overlay the built-ins field by field:

```toml
# A Mistral endpoint behind the openai-compatible adapter, review-only.
[agents.mistral-audit]
target = "openai-compatible:mistral-large"
family = "mistral"
roles = ["reviewer"]
context_tokens = 128000
capabilities = { audit = "high", reasoning = "high", coding = "medium", cost = "high" }

# Retune one built-in level without restating the card.
[agents.grok]
capabilities = { audit = "high" }

# Take a card out of routing entirely.
[agents.gemma-local]
disabled = true

[jobs.vendor_audit]
description = "Audit with an independent vendor"
mode = "adversarial"
rounds = 1
diverse_reviewer = true

[jobs.vendor_audit.roles.editor]
require = { coding = "high" }
prefer = ["coding", "reliability"]

[jobs.vendor_audit.roles.reviewer]
require = { audit = "high", reasoning = "high" }
prefer = ["audit", "cost"]
min_context_tokens = 100000
candidates = ["mistral-audit"]           # optional allow-list of agent keys
```

`require` is a hard floor, `prefer` is an ordered weighting (first entry counts
most), `min_context_tokens` is a hard context floor, and `candidates` restricts
a slot to named cards. Unknown capability names, levels, slots, or modes fail
at config load rather than at selection time.

Repo-local `.tagteam.toml` may contribute `[agents]` and `[jobs]` without
`--trust-repo-config`, at the same authority level as repo-local profiles and
role defaults: these tables name models and requirements, never commands,
endpoints, or credentials.

### The decision is an artifact

A routed run writes `routing.json` before any agent starts and echoes the same
record in `final.json`, so a heterogeneous team's composition can be audited
independently of its outcome:

```json
{
  "schema_version": 1,
  "job": "scoped_patch",
  "workflow": "supervisor",
  "workflow_source": "job",
  "availability_mode": "assumed",
  "roles": [
    {
      "slot": "reviewer",
      "label": "supervisor",
      "role": "supervisor",
      "source": "router",
      "agent": "opus",
      "selected": "claude:claude-opus-5-5",
      "family": "anthropic",
      "reasons": [
        "audit=max meets required medium",
        "independent model family (anthropic, not openai)"
      ],
      "fallbacks": ["claude:claude-sonnet-5-5", "grok:grok-4.7"],
      "rejected": [
        {"agent": "gpt-sol-61", "reason": "job requires a reviewer outside the \"openai\" family"}
      ]
    }
  ]
}
```

## Architecture at a glance

Reviewed modes run an implement → diff → test → review loop, feeding findings back to the editor until the change passes, tests fail, or the round limit is reached:

```mermaid
flowchart TD
    start([tagteam run]) --> pre[Preflight: baseline, run dir, adapter checks]
    pre --> impl[Editor / coder implements]
    impl --> diff[Deterministic diff capture]
    diff --> tests[Run tests]
    tests --> review[Reviewer / supervisor review]
    review --> pass{Pass?}
    pass -- yes --> final[Finalize + write final.json/state.json]
    pass -- no --> limit{Round limit reached?}
    limit -- no --> impl
    limit -- yes --> reports[Collect final reports from both agents]
    reports --> final
    final --> done([exit code + reason])
```

Full documentation — architecture, more diagrams, and the test ledger — is indexed in [docs/INDEX.md](docs/INDEX.md).

## Status

This repository tracks the `v1.2.1` release surface plus post-release development on `main`: the core run loop, adapter abstraction, persisted run artifacts, live status plumbing, role policy, dirty-worktree checkpointing, the full command set, and capability-aware job routing are implemented and covered by the test ledger. The remaining rough edges are adapter-behavior issues and general ergonomics rather than missing core workflow support.

Included in the `v1.2.1` surface and the development tree that follows it:

- supervisor/worker mode is now the default flow
- relay scout/coder/supervisor mode is available with `--relay`
- solo mode keeps focused planning or implementation inside Tagteam and the TUI
- adversarial coder/adversary mode supports audits and independent review
- saved run artifacts include briefs, diffs, reviews, tests, and final summaries
- active runs publish external `active.json` so live views can discover in-flight work without exposing host state to workers
- command surface now includes `run`, `review`, `fix`, `resume`, `status`, `plan`, `transcript`, `findings`, `transfer`, `route`, `models`, `tui`, `mcp`, `doctor`, `init`, `version`, `verify-install`, `intel`, and `integrate`
- capability-aware job routing (`--job` / `tagteam route`) selects the workflow and staffs every slot the operator left open; see [Capability-aware job routing](#capability-aware-job-routing)
- config layering supports repo config, user config, env overrides, flags, and named profiles
- explicit JSON repair is available through `--repair-json-with-worker` / `json_repair = "worker"`
- explicit repo instruction files are loaded by default and appended to role prompts
- machine-readable output and dry-run support make the CLI easier to script and debug

Current commands:

```
tagteam "<prompt>"
tagteam run "<prompt>"
tagteam review
tagteam fix
tagteam resume [RUN_ID]
tagteam status
tagteam plan [RUN_ID]
tagteam transcript [RUN_ID]
tagteam findings [--all]
tagteam findings defer RUN_ID FINDING_ID --reason "..."
tagteam findings resolve RUN_ID FINDING_ID --evidence "commit and verification"
tagteam transfer RUN_ID --test "..." --lint "..."
tagteam route --list
tagteam route --job <name>
tagteam models [--json]
tagteam tui [RUN_ID]
tagteam mcp
tagteam doctor
tagteam init
tagteam version
tagteam verify-install
tagteam intel <op>
tagteam integrate
```

`tagteam run` is an explicit alias for the default positional run path. Like
other agent CLIs, Tagteam also accepts `-m` / `--model`; because Tagteam is
multi-agent, that flag selects only the active implementation role (worker,
coder, or solo model). Use `--supervisor`, `--reviewer`, or `--scout` for the
other roles.

`tagteam mcp` is a local stdio MCP server. It exposes bounded tools for
capabilities, launch validation, start preparation, resume assessment,
approved/idempotent starts, resumes, and cancels, status, plans, findings, and
diagnostics.
`prepare_start` returns the exact action digest that `start` requires after
user confirmation; `prepare_resume` reports whether an existing run meets
resume preconditions without changing it. `start` is marked destructive for
MCP clients and requires an expiring, single-use approval record. `cancel` is
also destructive and approval-bound; a live run can be cancelled only by the
MCP runtime that owns its cancellation context. A live run owned by another
runtime returns a typed `run_not_owned` error.

Released binaries can expose the lifecycle mutation tools normally.
Development or otherwise unverified builds keep MCP read-only unless the
operator starts the server with `tagteam mcp --allow-dev-build`; this matches
Tagteam's existing mutation gate.

## Requirements

- Go 1.26+
- Git
- At least one supported agent CLI on `PATH`

> [!IMPORTANT]
> The selected `--workdir` (the current directory, if unset) must itself be a Git repo with at least one commit — `tagteam` runs `git rev-parse --verify HEAD` there during preflight and uses that commit as the diff baseline for every round. A folder that only *contains* repos (e.g. a workspace directory with several projects as subfolders) does not qualify; point `--workdir` at the actual repo, not a parent above it. Failing this check exits with `workdir is not a git repo or has no HEAD`.

Configured baseline tests run before any model invocation. Tagteam passes a bounded, untrusted summary of that current-state evidence to scouts, supervisors, and workers; they must verify any proposed change that conflicts with it rather than treating a prior brief or metadata as authoritative. A shell exit status of `127` is treated as a deterministic preflight error because the configured test command could not start; correct the command or its environment before retrying.

Supported adapters in this repo today:

| Adapter | Role support |
|---|---|
| `codex` | full |
| `codex-oss` | full |
| `claude` / Claude Code | read-only supervisor or adversary; worker/coder and scout assignments are rejected |
| `agy` / Gemini | scout only; worker/coder, supervisor, and reviewer targets are rejected |
| `gosling` | coder-only |
| `grok` | all roles exposed; keep implementation and supervision monitored until the selected model is validated for that workflow |
| `openai-compatible` / `oai` | read-only reviewer/scout (first cut) |
| `mistral-acp` | read-only reviewer/scout; speaks the Agent Client Protocol to Mistral's `vibe-acp` binary |

`tagteam models` concurrently queries `agy models`, `grok models`, and Mistral's
ACP `session/new` model config. Codex, Claude, Agy, and Grok fall back to
`maintained`; other adapters fall back to `config`, and errors stay visible.

Live discovery takes precedence. Maintained choices do not establish account
access. See [Shared Go release](#shared-go-release) for update instructions.

The Grok CLI integration is verified against Grok CLI 1.0.13. It invokes
root-level headless `grok --prompt-file /dev/stdin --cwd <dir>` with optional `--model` and
`--reasoning-effort`, `--output-format json`, and explicit role permissions:
coders use `acceptEdits` with `read_file,list_dir,write_file,search_replace,run_terminal_cmd`;
all read-only roles use `dontAsk` with `read_file,list_dir`. System prompts use
the verified `--rules` flag. `--json-schema` is emitted only for coder,
adversary, and supervisor roles; Grok's JSON mode returns one JSON object at
the end of the headless run, and Tagteam parses the review/scout contracts
from that object. On macOS and Linux, the task prompt is streamed through
standard input so it is not exposed in the process argument list. Windows
retains the bounded positional compatibility path until Grok offers a portable
stdin sentinel there.

> [!WARNING]
> This verifies the CLI integration, not reliable end-to-end implementation.
> Grok worker/coder runs remain experimental. Historical `grok-4.5` runs at
> `medium` or `low` reasoning effort were not reliable, and no equivalent
> implementation-reliability claim has been established for the new
> `grok-4.7` default. A live 4.5 supervisor trial also selected a read-only
> triage package for an implementation request. Prefer Codex for routine
> implementation and unattended supervision.

### Maintained Operator Roster

This is an enforced role policy for Gemini and a maintained selection policy
for the other providers. Any Gemini-labeled target, including `agy`, is rejected
in every role except `--scout`; unattended runs and manually selected rotation
profiles must follow the remaining roster constraints.

| Model family | Allowed roles |
|---|---|
| GPT-6.1 Sol, GPT-6 Astra / Sol | supervisor, worker/coder, adversary, scout |
| Gemini (including `agy`) | scout only |
| Grok 4.7 / 4.6 / 4.5 | monitored worker/coder or scout; never unattended supervisor |
| Claude Fable 5.2, Opus 5.5, Sonnet 5.5, Haiku 5.5 | read-only supervisor/adversary only; never worker/coder or scout |

The September 2026 refresh adds `codex:gpt-6-sol`,
`claude:claude-opus-5-5`, `claude:claude-sonnet-5-5`, and `grok:grok-4.7`
to the maintained picker and model catalog. The Codex adapter and built-in
Sol fallbacks now select GPT-6 Sol; the Claude adapter selects Sonnet 5.5,
the default supervisor selects Opus 5.5, and the Grok adapter selects 4.7.
[GPT-6.1 Sol](https://developers.openai.com/api/docs/models/gpt-6.1-sol)
(`codex:gpt-6.1-sol`) is now the implementation default. On 2026-12-22 the
roster dropped GPT before 6, Claude before 5.2 and Gemini outside the Gemini 4
family. Explicit selections of removed models are still passed through, and
configured overrides, role restrictions, and routing context budgets are
preserved. The maintained IDs follow the official
[GPT-6 Sol](https://developers.openai.com/api/docs/models/gpt-6-sol),
[Claude Code](https://code.claude.com/docs/en/model-config), and
[Grok 4.7](https://docs.x.ai/developers/grok-4-7) documentation.

Probe the selected provider CLI before a live run. A parsed model name is not
proof that the logged-in account has access to it. Rotate eligible roles across
runs to exercise the deterministic pipeline, but keep Gemini out of worker and
supervisor slots and Grok out of unattended supervisor slots.

Existing configurations that list `agy` under `defaults.fallbacks.worker` (or
an equivalent worker/coder/supervisor fallback) must replace it with an
eligible target such as `codex:gpt-6-sol`. Tagteam rejects that configuration
at option resolution with an exit-code-4 error instead of waiting for fallback.

## Observed Model-Role Analysis

This is an operational reading of parseable persisted `final.json` records from
local trials through 2026-07-25, not an intelligence benchmark. The trials used
different repositories, prompts, baseline states, test commands, and operator
interventions. A `degraded` terminal result is accepted output with a recorded
recovery or quality caveat; it is not equivalent to `passed`. `blocked` and
`failed` can originate in review findings, test failures, or host preflight
rather than the selected model. Operator-cancelled runs are shown separately
and are not attributed to a provider. Non-terminal/legacy states are counted
as `other` rather than silently discarded.

The configured default remains a policy-derived safe starting point. This
small, heterogeneous sample does not justify replacing it with a simple
leaderboard. Use the role policy above as a hard constraint and treat the
following ordering as operational guidance for a monitored run.

### Top Five Cross-Provider Pairings

The requested top-10 list stops at five: all five entries cross provider
boundaries, and extending it would promote either policy-ineligible role
assignments (Claude as a coder/scout or Gemini outside scout) or configurations
with too little useful evidence to guide an operator.

| Rank | Mode and roles | Observed terminal results | Recommendation and issue |
|---|---|---|---|
| 1 | **Relay:** GPT-5.6 Sol (OpenAI) supervisor, Grok 4.5 (xAI) worker, Gemini 3.6 Flash medium (Google) scout | 8 total: 4 passed, 4 degraded, 0 blocked/failed, 0 cancelled | The strongest observed terminal-outcome record. Use only with a human monitoring Grok's plan, diff, and tests; its historical low/medium worker behavior is still not reliable enough for unattended use. |
| 2 | **Adversarial:** Claude Opus 4.8 (Anthropic) adversary/reviewer, GPT-5.6 Terra (OpenAI) coder | 3 total: 2 passed, 0 degraded, 0 blocked/failed, 0 cancelled, 1 other | The best observed independent-review pair, but the sample is small. Keep Opus read-only and use this for a bounded audit/review loop rather than evidence that Claude is a viable implementation agent. |
| 3 | **Relay:** Claude Sonnet 5 (Anthropic) supervisor, Grok 4.5 (xAI) worker, Gemini 3.6 Flash medium (Google) scout | 41 total: 11 passed, 7 degraded, 10 blocked/failed, 8 cancelled, 5 other | The largest trial set, but too variable for an operational default. It is useful for stress-testing the pipeline; it needs retries/fallbacks for Claude structured-output failures and close supervision of Grok. |
| 4 | **Supervisor:** Claude Opus 4.8 (Anthropic) supervisor, GPT-5.6 Terra (OpenAI) worker, no scout | 8 total: 2 passed, 1 degraded, 0 blocked/failed, 3 cancelled, 2 other | A reasonable supervised implementation candidate with no hard terminal result in this sample, but too many incomplete/cancelled trials to rank it as proven. Run it with normal artifact review. |
| 5 | **Relay:** Claude Fable 5 (Anthropic) supervisor, GPT-5.6 Terra (OpenAI) worker, Gemini 3.5 Flash low (Google) scout | 9 total: 1 passed, 2 degraded, 1 blocked/failed, 2 cancelled, 3 other | A pilot configuration only. It is cross-provider and role-compliant, but the evidence is sparse and incomplete; do not make it a default without fresh, targeted trials. |

No pairing above is an unattended recommendation. The first row is the most
successful observed relay outcome, while rows 2--5 are useful role-specific
candidates with stated evidence limits. The current default should be tested in
the target repository with a small scoped prompt before broad work, as should
any new model name or reasoning tier.

### What Failed, And Why It Matters

| Model/role pattern | Observed limitation | Operational response |
|---|---|---|
| Claude as a read-only supervisor/reviewer | Claude can ignore a JSON schema, return prose/fenced JSON, or report `error_max_structured_output_retries` without a usable contract result. | Keep Claude read-only, preserve the invalid artifact, use the configured fallback ladder or resume path, and do not mislabel an absent structured result as a worker defect. |
| Claude as worker/coder or scout | Repeated substantive implementation trials did not reliably complete the edit/output-contract lifecycle. | Tagteam rejects these role assignments. Do not override the restriction with a profile or fallback. |
| Grok 4.5 at low/medium reasoning as worker/coder | Some runs produced weak implementation behavior, including selecting a read-only triage package instead of making the requested source change. | Grok remains a monitored worker/coder or scout. Require a visible diff and targeted test result; never use it as an unattended supervisor. |
| Gemini outside scout | This is an enforced role-policy boundary, not a measured claim that Gemini cannot write code. Existing trials only establish its scout use in this system. | Keep Gemini/`agy` in scout-only slots until a separately designed, policy-reviewed trial justifies a change. |
| Host/test failures | A declared `uv run` command failed because the environment lacked an unrelated `control-hooks` dependency even though direct project tests passed. Tagteam correctly reported the declared test failure. | Repair the test environment or command before rerunning. Do not spend model retries on a deterministic host failure. |
| Cancelled or incomplete runs | Operator cancellations and interrupted/legacy records do not identify a provider fault. | Inspect `tagteam status`, `tagteam transcript`, and saved artifacts before retrying; resume only after the baseline and required artifacts are valid. |

The practical selection rule is therefore role-first, not vendor-first: use a
read-only reviewer/supervisor with an implementation-capable coder, restrict
Gemini to bounded reconnaissance, and make Grok prove progress through its
diff and tests. Treat acceptance state, test evidence, and review artifacts as
the source of truth rather than a model's self-report.

## Authentication

Each vendor CLI adapter (`codex`, `claude`, `agy`, `gosling`, `grok`, etc.) must already be logged in on your machine before you run `tagteam`. `tagteam` does not run vendor login flows, store credentials, or proxy/inject API keys for those CLIs. If an adapter is not authenticated, the run will fail with that CLI's own auth error.

This note applies to the vendor CLI adapters; the separate `openai-compatible` adapter uses its documented `api_key_env` setting.

> [!NOTE]
> `tagteam` also reads a repo-local `.env` file from the selected workdir as a scoped overlay. It does not mutate the global process environment; exported shell variables still take precedence, and `.env` values are passed only to tagteam's config resolver and invoked adapters/tests. A starter template is included as [`.env_template`](.env_template).

## Compatibility issues & rough edges

> [!WARNING]
> `tagteam` depends on third-party agent CLIs and compatible HTTP backends whose behavior can change without warning. Expect some adapter-specific rough edges, especially as upstream tools evolve.

<details>
<summary><strong>Current caveats</strong></summary>

- Vendor CLI flag drift can break adapters. `codex`, `codex-oss`, `claude`, `agy`, `gosling`, and similar tools may rename flags, change output formats, or alter auth behavior between releases.
- Authentication is adapter-specific. CLI-backed adapters usually rely on the vendor's own login/session flow; `openai-compatible` / `oai` relies on explicit environment/config values.
- Supervisor slicing is more format-sensitive than the final review pass. The final review path is schema-validated, but some supervisor planning/instruction steps still depend on adapter output being reasonably well-formed.
- Claude Code can occasionally ignore `--output-format json` / `--json-schema` during supervisor review and return prose such as `Review...` instead of the expected JSON envelope. `tagteam` retries once and searches a bounded set of contract candidates embedded in the prose: fenced ```json blocks are tried first, followed by balanced JSON objects, so an unrelated or unmatched brace snippet earlier in the prose no longer masks the real payload. Claude envelopes that self-report failure (`is_error` / `error_*` subtypes such as `error_max_turns`) are surfaced as clear adapter errors (`claude reported error_max_turns: ...`) instead of misleading `decode ... JSON` contract failures, which lets the fallback ladder engage. If no valid JSON is present, the run exits as an adapter/output-contract failure and preserves the invalid output artifacts for inspection. If you intentionally want the already-selected worker to act as a read-only parser workaround, pass `--repair-json-with-worker` or set `json_repair = "worker"`; repaired runs are marked degraded with `json_repair_used`.
- Claude is supported as a read-only `supervisor` or `adversary`. Those roles use noninteractive `dontAsk` mode with the explicit `Read,Glob,Grep` tool set; they do not receive a shell or Claude Code's native `plan` mode, because that mode persists plans under `~/.claude/plans` outside Tagteam's run scope. Read-only Claude roles also reject `adapters.claude.extra_args` and `--claude-args`, preventing a later passthrough flag from widening that tool boundary. Tagteam rejects Claude targets selected as worker/coder because repeated substantive Sonnet and Opus implementation runs did not complete the editing/output-contract lifecycle reliably; Claude scout assignments remain unsupported pending a dedicated trial. The maintained operator roster excludes Claude from automatic rotation; use Codex for implementation roles.
- Concurrent Claude Code processes can stall or remain pending, especially in relay/multi-role configurations. `tagteam` now serializes Claude invocations across its own processes by default with an OS-specific cross-process lock under the resolved state root (`adapters.claude.serialize`, `TAGTEAM_CLAUDE_SERIALIZE`); Unix/macOS use `flock`, while Windows uses a PID-file fallback. Waiting runs log `waiting for concurrent claude invocation`, and a crashed Unix/macOS holder releases the lock automatically. Serialization is fail-closed: a run that cannot acquire the lock within its invocation timeout fails that invocation with a classified adapter error (so configured fallbacks such as `claude-failover` can engage) instead of running unlocked.
- Claude serialization is scoped to a state root, not the whole machine. Tagteam processes configured with different `--state-root` values use different locks and can still overlap; use one shared state root for concurrent Claude-backed runs. The lock also cannot see Claude processes started outside Tagteam. `tagteam doctor` confirms binary availability but cannot detect either form of contention.
- Unix/macOS Claude locking is runtime-tested with real multi-process contention. The Windows PID-file fallback is compile-checked but not runtime-tested in CI; ownership-record write failures and same-process concurrent invocations remain residual risks there. Prefer one Claude-backed Tagteam run at a time on Windows until that path has equivalent runtime coverage.
- Do not launch two Tagteam runs against the same worktree. Run-state locking and integrity checks assume one active writer per worktree; use separate Git worktrees when runs need to proceed concurrently, even when their Claude invocations would otherwise serialize.
- `git_safety = "integrate"` is the default preflight policy. It applies only to the selected worktree's attached branch. Tagteam creates a temporary checkpoint branch, commits any dirty tracked and untracked files there, fetches that branch's configured upstream, and prepares the current branch plus checkpoint for integration. A clean behind-only branch fast-forwards; a checkpoint or a divergent current branch uses a local merge commit. Tagteam creates the isolated `tagteam/<run-id>` run branch from that validated candidate before it fast-forwards the selected source branch, then drops the temporary checkpoint pointer. It never pushes, touches another worktree, merges unrelated local branches, or resolves a conflict. Before the source branch moves, a fetch, merge, or branch-creation failure leaves its ref unchanged; a failed merge also aborts and preserves `tagteam/preflight/<run-id>` for recovery. If checkpoint creation itself fails, Tagteam leaves the original uncommitted content intact rather than discarding it. Repositories without an upstream still receive the local commit and isolated run branch. Set `git_safety = "sync"` for the prior checkpoint-only behavior that refuses divergence, `branch` for a new branch without synchronization, `allow-dirty` for legacy checkpointing without upstream synchronization, `autostash` to restore a stash after the run, or `clean` to reject a dirty worktree. `TAGTEAM_GIT_SAFETY` overrides trusted config.
- `--allow-dirty` is isolation, not an integrity bypass: it selects the legacy `allow-dirty` policy, creating a `tagteam/<run-id>` branch, committing the pre-existing tracked and untracked changes as a local checkpoint, validating that checkpoint with `git diff --check`, and using that clean commit as the run baseline. The source branch remains unchanged. Invalid whitespace fails preflight with a checkpoint-validation error; fix it before rerunning. The checkpoint requires a usable local Git author configuration and is intentionally preserved for recovery and review.
- `--autostash` records the created stash by immutable Git object ID and restores
  that exact object even if another process pushes a newer stash. A successful
  apply retains the stash as a recovery point because Git only drops entries by
  movable reflog position. A conflict fails the run and writes
  `autostash-recovery.json` with the untouched object ID and safe recovery
  commands.
- A stalled or externally interrupted adapter process may leave `state.json` at `status=running` / an early phase without writing `final.json`. Treat that run as interrupted and use `tagteam resume [RUN_ID]`; resume verifies the baseline, diff hash, and required artifacts, then continues the first incomplete phase or quarantines unsafe partial work. Do not treat `active.json` or the TUI alone as evidence of success.
- Different adapters do not expose identical capabilities. Some support schema-constrained output, stdin, or session resume; others do not. `tagteam` degrades where possible, but behavior is not perfectly uniform.
- Grok remains unsuitable for unattended control roles. In addition to unreliable worker/coder runs at `medium` or `low` reasoning effort, a live `grok-4.5` supervisor trial selected a read-only triage package for an implementation request and ended without source changes. Do not use Grok as an unattended supervisor; if used as a worker/coder or scout, monitor it closely and validate the diff.
- Local `.env` loading is a convenience feature, not a secret-management system. It helps with local runs, but shell-exported environment variables still take precedence.
- Repo-local `.tagteam.toml` is partially trusted by default: low-authority defaults such as roles/models can be read, but shell tests, adapter passthrough args, Claude permission/tool widening, and `openai-compatible` endpoints/headers are ignored unless you pass `--trust-repo-config`.
- Published binaries are broader than real-world manual validation. Releases may include targets that pass Go-level CI but have not been exercised end-to-end with every supported vendor CLI.

</details>

Practical guidance:

- Prefer `tagteam doctor` before blaming orchestration logic.
- Use `--dry-run` to inspect resolved invocations when an adapter behaves unexpectedly.
- Start with small prompts and targeted tests when trying a new adapter/model pairing.
- Do not use Grok as an unattended supervisor, worker, or coder. Use it only for monitored trials, and inspect its plan, diff, and final review artifacts.
- Treat new modes, new adapters, and unusual cross-vendor combinations as experimental until you have run them in your own environment.

### Error behavior

Tagteam validates host-controlled requirements before launching an agent and
returns the first invalid input in deterministic argument order. These errors
name the rejected value, the violated rule, and a valid correction when one is
available. For example:

```text
invalid --allow-path "/internal": path must be repo-relative, not absolute; use "internal" for an exact path or "internal/" for a directory
```

Write scopes accept exact repo-relative files (`README.md`), directory prefixes
ending in `/` (`docs/` or `./docs/`), and `.` for the whole repository. Absolute
paths, parent traversal, globs, blanks, backslashes, and normalized duplicates
are rejected before an adapter starts.

An operator-provided `--allow-path` is a hard ceiling: a supervisor work package
may narrow it but cannot broaden it. While an editor runs, Tagteam polls the
invocation-local Git delta; its first out-of-scope write cancels that editor,
preserves the partial diff, and quarantines the run for operator review rather
than handing the unsafe diff to a fallback agent.

CLI exit codes and persisted `reason_code` / `blocking_reason` values are the
stable machine-readable contract. OS, Git, network, and vendor CLI details may
vary and are preserved as diagnostic context rather than normalized into
misleading text. Semantic objections from agents must be represented in their
structured surface: reviewer findings, work-plan deferrals, worker
`remaining_risks`, or round-exhaustion reports. A model's unstructured objection
does not override host validation or count as a successful run.

## Install

With a Go toolchain (1.26+):

```bash
go install github.com/cephalopod-ai/tagteam@latest
```

Or download a prebuilt archive for your platform from GitHub Releases, then put the `tagteam` binary on your `PATH`.

Release archives include `tagteam.sha256` beside the binary. Verify embedded version, full commit SHA, UTC build time, dirty-tree status, and the installed checksum with:

```bash
tagteam version --json
tagteam verify-install
```

Commands that can edit a checkout reject missing/tampered manifests, dirty release metadata, and ambiguous `dev` builds. `--allow-dev-build` is an explicit escape hatch for local development; read-only status, plan, transcript, doctor, version, verification, and TUI inspection remain available for diagnosis.

Binary releases are published for:

- macOS (`darwin/amd64`, `darwin/arm64`)
- Linux (`linux/amd64`, `linux/arm64`)

> [!NOTE]
> Windows is not validated. The test suite relies on POSIX shell adapters, so `tagteam` is only exercised and released on macOS and Linux. It may well build and run on Windows — if you get it working and verify it, open an issue or PR and I'm more than happy to add Windows back to CI and releases.

Create the release by pushing the `v1.2.1` tag; GitHub Actions runs Go checks on macOS and Linux, then GoReleaser attaches archives plus `checksums.txt` to the release.

Build from source (development builds must be explicitly allowed for commands that edit a worktree):

```bash
go build -o tagteam .
```

Run locally:

```bash
go run . --allow-dev-build "add OAuth login"
```

## Quick start

Default run (supervisor mode, `codex:gpt-6.1-sol` worker and `claude:claude-opus-5-5` supervisor):

```bash
tagteam "add OAuth login"
# Equivalent explicit role spelling:
tagteam run --worker codex:gpt-6.1-sol --supervisor claude:claude-opus-5-5 "add OAuth login"
```

> **Claude Code v2.1.280+ is required for Opus 5.5; v2.1.284+ for Sonnet 5.5.**
> Tagteam passes the exact IDs `claude-opus-5-5` and `claude-sonnet-5-5` to
> `claude --model`. Run `claude update` before using these models. Older builds
> fail at the first Claude turn because `tagteam doctor` checks whether the
> CLI is runnable, not whether it supports a particular model. Claude models before 5.2 were removed from the shared
> roster and from the failover profile; an explicit older target such as
> `--supervisor claude:claude-opus-5` is still passed through to your CLI, but
> Tagteam no longer lists or maps it. See the official
> [Claude Code model configuration](https://code.claude.com/docs/en/model-config).

That's the whole thing — no flags, no config. From your repo root you just describe the change:

```bash
cd my-project
tagteam "add a --json flag to the export command and cover it with a test"
```

With no other options, `tagteam` uses the default supervisor mode: Claude Opus 5.5 writes a brief and reviews, while `codex:gpt-6.1-sol` implements. Findings loop back until the change passes review, tests fail, or the round limit is hit. If the Sol worker fails before changing the worktree, Tagteam retries with `codex:gpt-6-sol`; the `claude-failover` profile maps Opus review failures to `codex:gpt-6-sol`. Partial edits still require recovery arbitration or quarantine. Every brief, diff, review, and test run is written to the external state store, and the final verdict prints to the terminal. Run `tagteam status` during a run to see its phase, role, elapsed/idle time, diff summary, provider-lock queue context, and host-owned baseline-test activity. If a baseline command mutates the worktree, status attributes the failure to `tagteam-host` and lists the exact changed paths. Use `tagteam doctor` first if you're not sure your agent CLIs are set up.

Supervisor mode slices work by default before the worker edits. The supervisor writes a bounded work plan, selects one package, and the worker implements only that package. Package estimates are capped at 80% of the per-invocation timeout; deferred packages do not block a normal one-package run, while `--auto-next-package` requires every planned package to fit that cap. If packages remain, `tagteam` stops after the selected package passes and reports the next packages unless `--auto-next-package` is set.

```bash
tagteam --slice --max-packages 5 --package P1 "add OAuth login"
```

For a Claude-free supervisor run, choose explicit worker/supervisor adapters, rounds, and a test command:

```bash
tagteam \
  --worker codex:gpt-6.1-sol \
  --supervisor codex:gpt-6-sol \
  -r 3 \
  -t "go test ./..." \
  "refactor billing flow"
```

> [!TIP]
> The supervisor is read-only by default (it writes the brief and review findings but does not edit files). Allow it to make small exploratory edits with `--supervisor-can-edit`.

Supervisor slicing also creates a run checklist. `plan.json` records package status, and `plan-events.jsonl` records status transitions and review-added items. `tagteam status` shows the latest checklist when present; use `tagteam plan [RUN_ID]` to print a run's checklist directly.

Supervisor and relay runs may perform one bounded orchestration adjustment before implementation starts. Agents can emit compact advisory signals, but `tagteam` owns the decision: an unconstrained relay run may simplify to supervisor mode for small tasks, and supervisor mode may escalate to relay only when the worker reports insufficient context and the supervisor agrees. An explicit `--scout` target (including one supplied by a selected profile), `--strict-scout`, or a blocking scout loss policy preserves relay topology. There is no back-and-forth replanning loop.

### Solo mode

Solo mode runs exactly one implementation agent and no reviewer. It is useful as a quick baseline for comparing cost, speed, and quality against supervisor, relay, or adversarial runs.

```bash
tagteam --solo codex:gpt-6.1-sol "rename UserSvc to UserService"
tagteam --mode solo --worker codex:gpt-6.1-sol -t "go test ./..." "make a small README edit"
```

> [!IMPORTANT]
> In solo mode, legacy `-mc` and preferred `--worker` both select the implementation agent. Reviewer flags such as `-ma`, `--reviewer`, and `--supervisor` are invalid.

### Relay mode

Relay mode runs a cost-aware three-agent pipeline: read-only scout reconnaissance, supervisor brief, supervisor-condensed worker instructions, coder implementation, deterministic diff capture, tests, post-implementation scout advisory pass, and strict supervisor review.

```bash
tagteam --relay "add OAuth login"
```

For small tasks, an unconstrained relay run can simplify to supervisor mode before scout runs when the supervisor advises that the direct worker/review path is enough. The host records the decision and skips scout-heavy relay setup; the supervisor review remains the authoritative gate. When a caller selects `--scout`, enables `--strict-scout`, or sets a blocking scout loss policy, Tagteam keeps the relay topology and runs that scout before implementation.

Relay mode is a full-run workflow. It does not currently have a review-only variant: `tagteam review` remains adversary-only and does not run scout or supervisor relay steps.

The built-in relay profile uses a local Ollama Gemma scout through its OpenAI-compatible `/v1` endpoint. Ensure Ollama is running on `127.0.0.1:11434`; otherwise the default non-strict scout policy records the failure and continues without scout context.

```toml
[profiles.relay]
mode = "relay"
scout = "openai-compatible:gemma4:latest"
coder = "codex:gpt-6.1-sol"
supervisor = "codex:gpt-6-sol"
scout_mode = "recon"
scout_retrieval = false
scout_failure_policy = "continue"
post_scout_mode = "polish"
rounds = 2
```

Override relay roles explicitly:

```bash
tagteam \
  --mode relay \
  --scout openai-compatible:gemma4:latest \
  --scout-mode recon \
  --post-scout-mode polish \
  --coder codex:gpt-6.1-sol \
  --supervisor codex:gpt-6-sol \
  "refactor billing flow"
```

In relay mode, legacy `-mc` selects the coder and `-ma` selects the supervisor. Scout modes are task-typed: `recon`, `lint`, `polish`, `tests`, or `risk`. Scout findings are advisory context only; only the supervisor review can fail a run with blocker/major findings.

If Claude Code is already busy, use a non-Claude relay assignment rather than waiting on a contested role. With Ollama serving its OpenAI-compatible endpoint locally, use Gemma as the read-only scout, GPT-6.1 Sol as the coder, and GPT-6 Sol as the supervisor:

```bash
TAGTEAM_OPENAI_COMPATIBLE_BASE_URL=http://127.0.0.1:11434/v1 \
tagteam --relay --no-scout-retrieval \
  --scout openai-compatible:gemma4:latest \
  --coder codex:gpt-6.1-sol \
  --supervisor codex:gpt-6-sol \
  -t 'git diff --check' \
  "make a scoped documentation change"
```

`openai-compatible` is read-only in this release, so Gemma is valid as a scout but not as a coder. This is an operational workaround, not a runtime-verified guarantee for those exact models. Keep role failures visible in the saved run artifacts and configure fallbacks for any unattended workflow.

> [!TIP]
> The built-in local Gemma scout runs without retrieval. If you enable retrieval or replace it for a large repository, use a scout with a strong context window — a practical recommendation is `256k` or more, and ideally at least as much context as the relay coder and supervisor. Small-context scouts tend to lose most of the benefit of relay reconnaissance once repo instructions, retrieval evidence, and task context are included.

<details>
<summary><strong>Advanced relay configuration: retrieval, context budgets, failure policy, fallbacks</strong></summary>

Relay pre-scout `recon` has bounded local retrieval disabled by default because the built-in Gemma scout is local and typically has a smaller context window. Retrieval is host-owned, local-only, advisory, and does not use embeddings, network search, persistent indexes, daemons, or background caches. Enable it only in a profile/configuration with a sufficiently large scout context; disable it explicitly with `--no-scout-retrieval`:

```bash
tagteam --relay --no-scout-retrieval "add OAuth login"
```

Retrieval runs only for relay pre-scout `scout_mode = "recon"` and never for post-scout, supervisor mode, adversarial mode, or solo mode. If `rg` is missing, retrieval times out, or no useful matches are found, tagteam records that status and continues with normal scout reconnaissance. Configure it with `scout_retrieval = true|false` or `TAGTEAM_SCOUT_RETRIEVAL=false`; flags still have highest precedence.

If an adapter has explicit context limits configured, relay pre-scout `recon` also writes `scout-context-round-1.json` before calling the scout. The check is deterministic and conservative (`ceil(prompt_bytes/3)`), not provider metadata. Statuses are `unknown`, `ok`, `near_limit`, or `exceeds_limit`. Near-limit runs compact retrieval more aggressively; retrieval is disabled if it alone would push the scout prompt over the configured usable context. Use `scout_context_policy = "warn" | "skip" | "block"` or `--scout-context-policy` to decide whether a too-small configured scout context only warns, skips/degrades the scout pass, or blocks before scout invocation.

### Code-intelligence sensor

Relay pre-scout can run configured, read-only `command`, `codebase-memory`, and `gitnexus` subprocess providers before scout invocation. Each receives bounded JSON stdin and must return a bounded `CodeIntelArtifact`; failures are retained as partial diagnostics. Provider observations are revision-bound to a snapshot identity that includes a dirty-worktree digest. Only fresh observations are compacted into scout context. Missing commands, malformed output, timeouts, stale indexes, and allowlist denials remain visible in the artifact or gateway JSON.

`tagteam intel orient|find|trace|impact|resume|recall|evidence` is the stable JSON/MCP-wrapper command contract. `evidence` writes then validates a Muninn candidate-evidence envelope; `recall` validates a configured Muninn envelope; `resume` validates a configured Dory envelope. `tagteam intel bench` writes deterministic `intel-bench.json` under Tagteam's external runs root by default (use `--run-dir` to override); it intentionally contains no generated timestamp or latency fields. `tagteam intel status` reads sensor artifacts without parsing `final.json`. File contracts for Dory checkpoints, Alexandria observations, and Muninn candidate evidence are versioned and require `enabled = true`; they are not network clients, graph dumps, or memory promotion. Dory, Alexandria, and Muninn are not included in this checkout: their operators must consume these versioned JSON file envelopes and own any transport or promotion.

Use `tagteam integrate plan|install|doctor|uninstall --target <codex|claude|cursor|vscode|mcp-json> --path <file>` to manage only Tagteam-owned configuration. `codex` manages a versioned `#` block in the explicit `config.toml` path and `claude` a versioned `#` block in its explicit text/Markdown path. `cursor` (`.cursor/mcp.json`), `vscode` (`.vscode/mcp.json`), and `mcp-json` manage only the versioned `mcpServers.tagteam` entry, invoking `tagteam mcp`. `plan` never writes; invalid marker/JSON input is refused; JSON preserves unknown keys but install/uninstall may reformat it.

Scout model failures are explicit and configurable. By default, `scout_failure_policy = "continue"` warns, writes `scout-execution-round-1.json`, and continues without scout context so the coder and supervisor can still run. Use `--strict-scout` or `scout_failure_policy = "fail"` when evaluation or reproducibility should abort before coder edits if the scout invocation, scout JSON contract, or scout context-budget check fails. Retrieval unavailable/timeout/empty/degraded states are separate from scout model failure and continue into the scout pass where possible.

For finer control, `loss_policy` can be configured per non-primary role: `block`, `degrade`, `replace_then_block`, or `replace_then_degrade`. Replacement is bounded: tagteam may replace an unavailable target during preflight, and supervisor planning/brief/instruction calls plus reviewer calls may try the configured fallback chain once after an invocation or output-contract failure. Fallback chains are ordered, deduped, capped at five targets, and recorded in `final.json`.

The built-in `claude-failover` profile enables a small Claude-to-Codex fallback ladder for review/supervision failures:

```bash
tagteam -P claude-failover --mode supervisor --worker codex:gpt-6.1-sol --supervisor claude:claude-opus-5-5 "fix the bug"
```

It maps the current Opus target to `codex:gpt-6-sol` and the current Sonnet target to `codex:gpt-6.1-sol`; the bare `fable`, `opus`, `sonnet` and `haiku` aliases are mapped too. Target-specific fallbacks run before role-level fallback lists.

</details>

### Adversarial mode

Adversarial mode keeps implementation and independent audit/review explicitly separated. It is useful when the reviewer should challenge the coder without also owning the plan. The `-mc`/`-ma` slot flags map onto the active mode's roles: `-mc` selects the worker in supervisor mode and the coder in adversarial mode; `-ma` selects the supervisor in supervisor mode and the adversary in adversarial mode.

```bash
tagteam --mode adversarial \
  -mc codex:gpt-6.1-sol \
  -ma claude:claude-opus-5-5 \
  -r 3 \
  -t "go test ./..." \
  "refactor billing flow"
```

`--reviewer` is an adversarial-mode-flavored alias for `-ma`/`--supervisor`:

```bash
tagteam --mode adversarial -mc codex:gpt-6.1-sol --reviewer claude:claude-opus-5-5 "audit the CLI cleanup"
```

Use Agy as a scout under the maintained operator roster:

```bash
tagteam --relay --scout agy:gemini-4-carbon-low --coder codex:gpt-6.1-sol --supervisor codex:gpt-6-sol "clean up the CLI help"
```

The built-in `agy` default model is `gemini-4-carbon-medium`. The Team builder and `/model` picker include the shared roster's Agy entries — the `gemini-4-neon-*`, `gemini-helium-*`, `gemini-4-hydrogen-*` and `gemini-4-carbon-*` tiers — and the maintained operator roster confines every Agy target to the scout slot.

Set the default Agy tier for bare `agy` targets in configuration:

```toml
[adapters.agy]
default_model = "gemini-4-carbon-medium"
```

### OpenAI-compatible reviewers

<details>
<summary><strong>Featherless.ai, OpenRouter, and other <code>/chat/completions</code> gateways</strong></summary>

`openai-compatible` adds a small HTTP adapter for OpenAI-compatible `/chat/completions` APIs such as Featherless.ai, OpenRouter, and local gateways. This first cut is read-only: use it as the adversary/reviewer or relay scout, not as the coder/worker.

Featherless.ai:

```toml
[adapters.openai_compatible]
base_url = "https://api.featherless.ai/v1"
api_key_env = "FEATHERLESS_API_KEY"
default_model = "openai/gpt-oss-120b"
```

Create a local `.env` first:

```bash
cp .env_template .env
```

Then set:

```bash
FEATHERLESS_API_KEY=your-key-here
```

```bash
tagteam \
  --mode adversarial \
  -mc codex:gpt-6.1-sol \
  -ma openai-compatible:openai/gpt-oss-120b \
  --show-review \
  "make a tiny README wording cleanup"
```

OpenRouter:

```toml
[adapters.openai_compatible]
base_url = "https://openrouter.ai/api/v1"
api_key_env = "OPENROUTER_API_KEY"
default_model = "openai/gpt-oss-120b"
extra_headers = { "HTTP-Referer" = "https://github.com/your/repo", "X-Title" = "tagteam" }
```

Equivalent environment overrides are available for `base_url`, `api_key_env`, model, and simple comma-separated headers via `TAGTEAM_OPENAI_COMPATIBLE_BASE_URL`, `TAGTEAM_OPENAI_COMPATIBLE_API_KEY_ENV`, `TAGTEAM_OPENAI_COMPATIBLE_MODEL`, and `TAGTEAM_OPENAI_COMPATIBLE_HEADERS`.

</details>

### Mistral (Agent Client Protocol)

<details>
<summary><strong>Mistral's <code>vibe-acp</code> binary via the Agent Client Protocol</strong></summary>

`mistral-acp` drives Mistral's `vibe-acp` binary — the ACP-over-stdio entrypoint shipped by the `mistral-vibe` package — as a review-only [Agent Client Protocol](https://agentclientprotocol.com) client. Like `openai-compatible`, this is read-only in this release: use it as the adversary/reviewer or relay scout, not as the coder/worker. Unlike `openai-compatible`, authentication is the CLI's own session (`vibe --setup`), not an API key passed by tagteam.

Install and authenticate once:

```bash
uv tool install mistral-vibe
vibe --setup
vibe-acp --version   # confirm the ACP adapter is on PATH
```

```toml
[adapters.mistral_acp]
# binary = "vibe-acp"   # default; override to pin an absolute path
# session_mode = "plan" # default; Vibe's most restrictive, read-only-exploration mode
```

```bash
tagteam \
  --mode adversarial \
  -mc codex:gpt-6.1-sol \
  -ma mistral-acp \
  --show-review \
  "make a tiny README wording cleanup"
```

This adapter deliberately mirrors the fleet's other two working ACP integrations — gosling's Rust `vibe_acp` provider (`crates/gosling/src/providers/vibe_acp.rs`) and cuttlefish's TypeScript `VibeAcpEngine` (`packages/cuttlefish/src/engines/vibe-acp.ts`) — rather than inventing new wire behavior, so a `vibe-acp` compatibility fix made in one repo is easy to carry over to the others. See `docs/ARCHITECTURE.md` for the transport details.

Equivalent environment overrides: `TAGTEAM_MISTRAL_ACP_BINARY`, `TAGTEAM_MISTRAL_ACP_SESSION_MODE`, `TAGTEAM_MISTRAL_ACP_MODEL`, `TAGTEAM_MISTRAL_ACP_MAX_CONTEXT_TOKENS`, `TAGTEAM_MISTRAL_ACP_RESERVED_OUTPUT_TOKENS`, and `TAGTEAM_MISTRAL_ACP_ARGS` (also settable per run via `--mistral-acp-args`). Failing to enter the configured `session_mode` (e.g. an older `vibe-acp` that rejects `session/set_mode`) is a fatal preflight error rather than a silent fallback into an unrecognized, possibly mutation-capable mode.

</details>

Review the current diff only:

```bash
tagteam review --fail-on-review
```

Apply fixes from the latest saved review:

```bash
tagteam fix
```

## Configuration

> [!NOTE]
> **Precedence:** `flags > shell TAGTEAM_* env > workdir .env TAGTEAM_* overlay > repo .tagteam.toml > user config > built-in defaults`

If a `.env` file exists in the selected workdir, `tagteam` parses it as a small, line-oriented dotenv subset: `KEY=VALUE`, optional `export`, inline comments outside quotes, single-quoted raw values, and double-quoted escape sequences such as `\n`. `.env` is a convenience source for local development; it is not a full shell parser, and explicit shell exports still win.

Repo-local `.tagteam.toml` is loaded in untrusted mode by default. It can set ordinary role/model defaults, but high-authority settings such as `defaults.test`, `git_safety`, `code_intel_command`, `[test_presets]`, adapter `extra_args`, Claude `coder_allowed_tools` / `bare` / `serialize`, `openai-compatible` `base_url`, `api_key_env`, `extra_headers`, or `extra_args`, and `mistral-acp` `binary`, require `--trust-repo-config`. Untrusted repo config never contributes `[test_presets]` entries (they are stripped entirely).

### Trusted test presets (MCP / control plane)

MCP starts may select a test command only by **name** via `test_preset`. Named presets resolve from host-trusted configuration — primarily user config under `[test_presets.<name>]` — never from raw model/MCP command strings. Untrusted repo `.tagteam.toml` cannot inject presets; with `--trust-repo-config`, a trusted repo file may define them the same way as other high-authority keys. Names are exact-match identifiers (no case folding). Empty `test_preset` keeps Tagteam's normal trusted `defaults.test` / profile defaults. Unknown names fail closed with a stable error.

```toml
[test_presets.go-test]
command = "go test ./..."
identity_regex = "FAIL:\\s+(\\S+)"   # optional; must compile with a capture group

[test_presets.unit]
command = "make unit"
```

### Advisory Run Steward (MCP / control plane)

An optional, local-first **Run Steward** can summarize a run's progress and recommend a next action for the operator. It is **strictly advisory**: it reads only a bounded, sanitized `RunObservation` (status, phase, reason codes, and counts — never prompts, diffs, file paths, or model reasoning) and returns a schema-validated advisory whose `action` is one of `wait`, `inspect`, `notify`, `prepare_resume`, `ask_user`, or `report_issue`. It cannot edit the repository, change scope or roles, dismiss findings, run commands, or approve recovery, and the controller never gates execution on it.

Hosts read it through the read-only `tagteam_advise` MCP tool. The steward is **disabled by default**; when disabled, missing, slow, invalid, or over budget, a deterministic template steward is the guaranteed fallback, so a run never depends on a model. The intended model tier points at a local OpenAI-compatible endpoint (e.g. Ollama), uses conservative call, timeout, and deduplication budgets, and keeps a single-observer lease. The model request is text-only with no tool/function surface, so the steward cannot invoke Tagteam or inherit MCP/repository-write tools.

Trusted user configuration and explicitly trusted repository configuration can
enable the model tier. Untrusted repository configuration cannot supply its
endpoint or API-key selector. The control runtime retains one bounded budget
state per run; after 1,024 cached runs, new runs safely use the deterministic
fallback instead of growing daemon memory without limit.

```toml
[steward]
enabled = true
base_url = "http://127.0.0.1:11434/v1"   # local OpenAI-compatible (Ollama)
api_key_env = ""                          # optional; env var name holding the key
model = "gemma4:latest"                   # required to enable the model tier
timeout_seconds = 10                      # per-advisory cap; run never blocks past it
max_calls_per_run = 20                    # per-run call budget
min_interval_seconds = 5                  # dedup identical observations within this window
```

User config path:

- macOS/Linux: `~/.config/tagteam/config.toml`

Starter config:

```bash
tagteam init
```

<details>
<summary><strong>All <code>defaults</code> keys</strong></summary>

| Key | Meaning |
|---|---|
| `mode` | `supervisor` (default), `solo`, `adversarial`, or `relay` |
| `worker` | `adapter[:model]` target used in solo mode, and in supervisor mode alongside `supervisor` |
| `supervisor` | `adapter[:model]` target used in supervisor mode, and in relay mode alongside `scout`/`coder` |
| `coder` / `adversary` | `adapter[:model]` targets used in adversarial mode |
| `relay_coder` | relay-specific implementation target; falls back to `coder` for older configurations |
| `scout` | `adapter[:model]` target used in relay mode |
| `scout_mode` / `post_scout_mode` | relay scout task modes: `recon`, `lint`, `polish`, `tests`, or `risk` |
| `scout_retrieval` | enable bounded local retrieval for relay pre-scout `recon` (default `true`; disable with `--no-scout-retrieval` or `TAGTEAM_SCOUT_RETRIEVAL=false`). Relay scouts work best with `256k+` context and ideally at least as much context as the relay coder/supervisor |
| `code_intel_command` | optional read-only command provider for relay pre-scout code intelligence; it receives JSON on stdin and must emit a bounded `CodeIntelArtifact` JSON document on stdout. Empty (default) disables the sensor; `TAGTEAM_CODE_INTEL_COMMAND` is the environment equivalent. |
| `[code_intel]` | optional `allowed_repos`, `exclude_paths`, and `timeout`; `[code_intel.providers.codebase-memory]` / `gitnexus` accept a `command`. `TAGTEAM_CODE_INTEL_COMMAND_CODEBASE_MEMORY`, `TAGTEAM_CODE_INTEL_COMMAND_GITNEXUS`, and `TAGTEAM_CODE_INTEL_TIMEOUT` are environment equivalents. |
| `[code_intel.dory|alexandria|muninn]` | explicit file-contract bridge settings: `enabled`, `path`, and optional `api_key_env` name. Tagteam never reads that secret or opens an endpoint. |
| `scout_failure_policy` | relay scout model failure handling: `continue` (default) or `fail`; `--strict-scout` maps to `fail`, and `TAGTEAM_SCOUT_FAILURE_POLICY` can override config |
| `scout_context_policy` | relay scout configured-context behavior: `warn` (default), `skip`, or `block`; `--scout-context-policy` overrides it |
| `supervisor_slicing` | split supervisor-mode work into bounded packages before implementation |
| `max_packages` | maximum package count for supervisor slicing |
| `package` | selected package ID to execute from the work plan |
| `auto_next_package` | continue into additional packages while the normal round cap allows it |
| `respect_repo_instructions` | load explicit repo instruction files and append them to role prompts |
| `rounds` | hard cap on implementation/review cycles; exhausted runs stop and collect final reports from both agents |
| `max_role_invocations` | optional hard cap on adapter calls in one run; `--max-role-invocations` overrides it |
| `json_repair` | explicit JSON contract repair mode: `off` (default) or `worker`; `--repair-json-with-worker` enables the selected worker as a read-only parser for invalid JSON artifacts |
| `state_root`, `watchdog_timeout` | authoritative external artifact root and no-progress timeout |
| `lint`, `test`, `test_identity_regex` | transfer lint, focused tests, and optional failure-identity regex |
| `git_safety` | Git preflight policy: `integrate` (default: commit the selected worktree, merge only its tracked upstream when needed, then create an isolated run branch), `sync` (prior checkpoint-only policy), `branch`, `allow-dirty`, `autostash`, or `clean`. Integrate never pushes, touches another worktree, merges arbitrary local branches, or resolves conflicts. `TAGTEAM_GIT_SAFETY` overrides trusted config. |
| `churn` | configurable `max_files`, `max_changed_lines`, `max_fixture_files`, `whitespace_ratio`, and `minimum_semantic_ratio` gates |

</details>

Profiles may override `mode`, `state_root`, `watchdog_timeout`, `scout`, `scout_mode`, `scout_retrieval`, `code_intel_command`, `scout_failure_policy`, `scout_context_policy`, `loss_policy`, `fallbacks`, `fallbacks_by_target`, `json_repair`, `post_scout_mode`, `worker`, `supervisor`, `coder`, `adversary`, `rounds`, `test`, `lint`, `test_identity_regex`, `git_safety`, and `churn`. A profile that sets `coder`/`adversary` but omits `mode` resolves as an adversarial-mode profile, so profiles written before `mode` existed keep working unchanged:

```toml
[defaults]
mode = "supervisor"
worker = "codex:gpt-6.1-sol"
supervisor = "claude:claude-opus-5-5"
coder = "codex:gpt-6.1-sol"
relay_coder = "codex:gpt-6.1-sol"
adversary = "claude:claude-opus-5-5"
scout = "openai-compatible:gemma4:latest"
scout_retrieval = false
supervisor_slicing = true
max_packages = 5
rounds = 2
json_repair = "off"
git_safety = "integrate"

[profiles.relay.loss_policy]
scout = "replace_then_degrade"
supervisor = "block"

[profiles.relay.fallbacks]
scout = ["openai-compatible:gpt-oss-120b"]
supervisor = ["claude:claude-opus-5-5"]

[profiles.claude-failover.loss_policy]
reviewer = "replace_then_block"
supervisor = "replace_then_block"

[profiles.claude-failover.fallbacks_by_target]
"claude:claude-opus-5-5" = ["codex:gpt-6-sol"]
"claude:claude-sonnet-5-5" = ["codex:gpt-6.1-sol"]
"claude:haiku" = ["codex:gpt-6.1-sol"]

[profiles.fast]
coder = "codex:gpt-6.1-sol"
adversary = "codex:gpt-6-sol"
rounds = 1
```

Adapter configs may optionally declare deterministic context budgets used by relay pre-scout `recon`:

```toml
[adapters.openai_compatible]
base_url = "https://api.example.test/v1"
api_key_env = "EXAMPLE_API_KEY"
max_context_tokens = 32768
reserved_output_tokens = 2048
```

Codex, Claude, and Grok inference effort is configured separately from model identity, following the same provider/model/settings separation used by mature agent CLIs:

```toml
[adapters.codex]
reasoning_effort = "high"

[adapters.claude]
effort = "high"

[adapters.grok]
default_model = "grok-4.7"
reasoning_effort = "high"
```

The equivalent environment variables are `TAGTEAM_CODEX_REASONING_EFFORT`, `TAGTEAM_CLAUDE_EFFORT`, `TAGTEAM_GROK_MODEL`, and `TAGTEAM_GROK_REASONING_EFFORT`. Grok passthrough arguments can be supplied with `adapters.grok.extra_args`, `TAGTEAM_GROK_ARGS`, or `--grok-args`.

Grok reasoning effort accepts `low`, `medium`, `high`, or `xhigh`.
[Grok 4.7](https://docs.x.ai/developers/grok-4-7) supports all four levels;
Tagteam keeps `high` as its default. Explicit older models must support the
selected level through the installed CLI.
Historical `grok-4.5` worker/coder runs at `low` and `medium` were unreliable;
`grok-4.7` has not yet established a comparable implementation-reliability
record, so Grok implementation in general remains experimental. Grok targets
can be set as `grok:<model>` through `--worker`,
`--coder`, `--supervisor`, `--reviewer`, or `--scout`; the same targets are
available in the TUI `/model` picker and named profiles.

Claude invocations are serialized across tagteam processes by default because concurrent Claude Code processes can stall or remain pending. Disable this (for example when every run uses isolated Claude configuration) with:

```toml
[adapters.claude]
serialize = false
```

or `TAGTEAM_CLAUDE_SERIALIZE=false`. The lock lives at `<state-root>/locks/claude-invocation.lock` (following `--state-root` / profile overrides) and persists between runs; on Unix the kernel flock is the lock, so it cannot go stale. While an invocation is queued behind the lock, `live-progress.json` reports `status=waiting`, so `tagteam status` and the TUI show the run as queued rather than hung. A run that waits longer than its invocation timeout fails that invocation with a classified adapter error — role fallback policies apply — rather than running unlocked.

For `openai-compatible`, environment overrides are `TAGTEAM_OPENAI_COMPATIBLE_MAX_CONTEXT_TOKENS` and `TAGTEAM_OPENAI_COMPATIBLE_RESERVED_OUTPUT_TOKENS`. Omitted limits mean `unknown` and preserve existing relay behavior.

Repo instructions are loaded from the selected workdir, then from the Git root when different, in this exact file order: `AGENTS.md`, `agent.md`, `.tagteam/AGENTS.md`, `.codex/AGENTS.md`, `.claude/AGENTS.md`, `.agy/AGENTS.md`. Only those exact files are read; vendor skill/plugin directories are not recursively ingested. Disable this layer with `--no-repo-instructions`.

## Run artifacts

Each run writes artifacts under:

```text
~/.local/state/tagteam/<repo-id>/runs/<run-id>/
```

Override the root with `--state-root`, `TAGTEAM_STATE_ROOT`, or `state_root` in user config. The repository ID is the first 24 hexadecimal characters of SHA-256 over the canonical Git common-directory path, so linked worktrees share state. `.tagteam/repo.json` is the only runtime pointer retained in a worktree:

```json
{
  "schema_version": 1,
  "repo_id": "0123456789abcdef01234567",
  "state_root": "/home/user/.local/state/tagteam",
  "updated_at": "..."
}
```

`active.json`, `latest.json`, locks, and all run artifacts are authoritative only in the external repository state directory. On first use, legacy `.tagteam/runs`, `.tagteam/active.json`, and `.tagteam/latest.json` are checksum-copied, verified, and only then removed. Unmigrated legacy artifacts remain readable but are not resumable.

`state.json` is the canonical, atomically replaced run snapshot. Before each
snapshot transition, Tagteam durably appends its diagnostic event to
`events.jsonl`; an event failure prevents the canonical snapshot from advancing.
The journal is rebuildable and may contain an uncommitted final entry if the
subsequent snapshot replacement fails. `tagteam resume [RUN_ID]` verifies
repository identity, baseline, artifact hashes, the final journal transition,
current diff, and lock ownership before continuing the first incomplete phase.
Completed implementation and test phases are not repeated. Timeouts, stalls,
cancellation, and invalid worker output preserve streams and partial diffs;
changed work enters a supervisor recovery decision (`repair`,
`continue_with_fallback`, or `quarantine`) instead of being discarded.
A resumed round replaces that round's quality-gate snapshot and reconciles
superseded open quality-gate findings against the fresh complete evaluation.
Review findings remain open until the reviewer explicitly disposes of them.
Resume retains the saved mode, but an explicit compatible role flag such as
`--supervisor`, `--reviewer`, `--worker`, `--coder`, or `--scout` replaces that
role for the recovery attempt.

### Deterministic replay and recovery

New runs persist an immutable `execution-snapshot.json`, sequenced
`operations/*.json`, and a `panel-budget.json` ledger. These are authority
artifacts, not diagnostic telemetry:

| Artifact | Purpose | Safe operator response |
|---|---|---|
| `execution-snapshot.json` | Freezes normalized workflow, arguments, policies, and digests of configured secret values. | Start a new run when intended inputs change; do not edit the snapshot. |
| `operations/<sequence>.json` | Journals each adapter request before dispatch and stores an integrity-checked committed result for exact replay. | Preserve the contiguous sequence; never delete a record to unblock resume. |
| `panel-budget.json` | Accounts separately for cumulative work and renewable live concurrency. | Treat admission failures as budget decisions, not corrupt state. |
| `divergence.json` | Records sanitized expected/actual hashes when frozen history and current input differ. | Compare the hashes and start a new run for an intentional change. |

`tagteam status --json` reports `replay_status`, `replay_guarantee`, and
`uncertain_effects`. The important states are:

- `replayable`: the version 2 snapshot and operation stream passed integrity
  checks;
- `legacy_non_replayable`: the run predates the current contract and is never
  silently upgraded;
- `diverged_blocked`: current input does not match frozen history, so execution
  stops rather than making a fresh call; and
- `in_doubt`: an external call may have happened without a durable committed
  result. Reconcile its idempotency key before retrying and assess duplicate
  effect risk.

Tagteam deterministically replays durable control history, but resume is
at-least-once at uncertain external-effect boundaries—not exactly-once. The
contract currently covers adapter calls; host Git/filesystem mutation, tests,
and control callbacks remain outside deterministic result replay. See the
[deterministic replay contract and operator guide](docs/DETERMINISTIC_REPLAY.md)
for the lifecycle, migration policy, limitations, and implementation-to-test
traceability.

<details>
<summary><strong>Typical contents</strong></summary>

- `meta.json`
- `routing.json` (only when the run was composed with `--job`)
- `input.md`
- `repo-instructions.md`
- `repo-instructions.json`
- `orchestration-decision.json` (supervisor/relay host-owned advisory decision)
- `plan.json` / `plan-events.jsonl` (supervisor mode with slicing)
- `solo-round-1.md` (solo mode)
- `supervisor-work-plan.json` (supervisor mode with slicing)
- `supervisor-brief.md` (supervisor or relay mode, round 1)
- `retrieval-round-1.json` (relay pre-scout `recon` when retrieval is enabled)
- `code-intel-round-1.json` (relay pre-scout when `code_intel_command` is configured; derived evidence only)
- `scout-context-round-1.json` (relay pre-scout `recon` context-budget check)
- `scout-execution-round-1.json` (relay scout host-owned success/failure/degraded status)
- `scout-round-1.json` (relay mode)
- `supervisor-instructions.md` (relay mode)
- `worker-round-N.md` (supervisor mode) / `coder-round-N.md` (adversarial or relay mode)
- `diff-round-N.patch`
- `diff-round-N.numstat`
- `diff-round-N.files.json`
- `diff-round-N.sha256`
- `bundle-<role>-round-N/` (host-owned review/supervisor input bundle)
- `test-round-N.txt`
- `deliveries/<invocation-id>.stdout.txt` / `.stderr.txt` / `.json`
- `timeout-calibration.json`, `live-progress.json`, `host-activity.json`
- `recovery-round-N.json` and the preserved partial patch when recovery is required
- `quality-gates-round-N.json`, `findings.json`
- `post-scout-execution-round-N.json` (relay post-scout host-owned success/failure status)
- `post-scout-round-N.json` (relay mode)
- `supervisor-round-N.json` (supervisor mode) / `adversary-round-N.json` (adversarial mode) / `supervisor-review-round-N.json` (relay mode)
- `worker-final-report.md` / `coder-final-report.md` and `supervisor-final-report.md` / `adversary-final-report.md` when the round limit is exhausted
- `final.json`
- `state.json`
- `events.jsonl`
- `autostash-recovery.json` (only when restoring pre-existing changes fails)

</details>

Diff artifacts are captured through a temporary Git index, not the real staging area. The canonical patch includes tracked changes, deletions, renames, binary patches, and untracked files, while always excluding `.tagteam/`.

`final.json` and `state.json` include machine-readable status fields such as `status`, `degraded`, `degraded_reason`, `blocking_reason`, `role_statuses`, `role_losses`, `budgets`, and `exit_code`. Text output prints degraded/blocking state when present so summaries do not silently disagree with artifacts.

Every live implementation response must match the worker-result JSON contract and name exactly the files changed during that invocation. Reviewer schema v2 requires evidence for malformed-input preservation, annotation/history retention, ambiguous identity handling, and read-only non-mutation. Scope, churn, regression, and unresolved independent-review findings remain blocking even when tests are green.

Transfer is never automatic. Use `tagteam transfer RUN_ID --test '...' --lint '...' [--to PATH]`; Tagteam rechecks the patch hash, repository identity, target baseline/cleanliness, bounded scope, lint, focused tests, regression identities, findings ledger, and final review before applying the patch without staging or committing. Run `tagteam findings` to list unresolved findings across all persisted runs (`--all` includes disposition history). Approve an explicit risk deferral with `tagteam findings defer RUN_ID FINDING_ID --reason '...'`. Close a fixed nonblocking review note only with durable evidence, for example `tagteam findings resolve RUN_ID FINDING_ID --evidence 'commit abc123; pytest tests/ passed'`; it cannot clear a quality gate, blocker, or major finding.

<details>
<summary><strong><code>blocking_reason</code> vocabulary</strong></summary>

`blocking_reason` (and the per-role `reason_code` in `role_statuses` / `role_losses`) draws from a fixed vocabulary:

| Reason code | Meaning |
|---|---|
| `blocking_findings` | reviewer found blocker/major findings |
| `rounds_exhausted` | round limit reached with unresolved findings |
| `test_failed` | tests failed |
| `worker_timeout` | worker/coder adapter timed out |
| `worker_unavailable` | coder/worker adapter unavailable or failed for a non-timeout reason |
| `reviewer_unavailable` | reviewer adapter unavailable |
| `supervisor_unavailable` | supervisor adapter unavailable |
| `reviewer_json_invalid` | reviewer output failed schema validation |
| `scout_unavailable` | relay scout adapter unavailable |
| `scout_context_too_small` | relay scout's configured context can't fit the prompt |
| `budget_exceeded` | invocation budget exhausted (`budgets.exhausted` is `true`) |
| `artifact_missing` | an expected run artifact was not produced |
| `fallback_used` | a configured fallback target was used in place of the primary |

</details>

> [!CAUTION]
> Diagnostic output, delivery records, copied prompts, and raw/validation-error artifacts redact values from sensitive shell environment keys and the scoped `.env` overlay. Prompts, diffs, and model outputs are still persisted for inspectability, so do not paste secrets into task prompts or source files.

## TUI

```bash
tagteam tui [RUN_ID]
```

`tagteam tui` is an interactive dashboard. It opens in a sparse compose-first state by default, surfaces the latest known run as context, and lets you explicitly open saved run details when you want them.

![Tagteam TUI compose screen](docs/images/tui-compose.png)

Enter the task directly from the compose screen. Press `m` when you need to assign models by role, or `/` when you need a command; configuration stays out of the way otherwise.

<details>
<summary><strong>Team selection and slash-command examples</strong></summary>

![Tagteam TUI role-aware team selection](docs/images/tui-team.png)

The Team panel describes what each role does and whether it writes code or remains read-only. Model selection is role-first so a multi-agent run does not hide which model is responsible for implementation, supervision, review, or scouting.

![Tagteam TUI contextual slash commands](docs/images/tui-commands.png)

Slash commands provide the same model, profile, mode, effort, scope, timeout, test, and lint controls as the interactive panels. The palette opens only on demand and supports keyboard selection and completion.

</details>

![Tagteam TUI queued Claude invocation](docs/images/tui-queued-run.png)

Active runs open directly in the detail view. A Claude invocation waiting on Tagteam's cross-process lock is shown as queued, including queue elapsed time and the diagnostic holder PID, rather than appearing hung.

The dashboard has four main surfaces:

- a compose surface for prompt entry and run launch
- an on-demand Team builder for orchestration mode, profiles, provider effort, and role-aware model assignments
- an execution Settings panel for write scope, lint/tests, invocation and no-progress timeouts, rounds, scout policy, slicing, worktree safety, and JSON repair
- a scrollable run-detail view showing status, roles, plan items, findings, changed files, and artifact paths

It polls the run directory once a second while a run is active and can also launch a new run directly through the same config/runner path as the normal CLI.

With no `RUN_ID`, it discovers the external active/latest pointers so the dashboard can show context and open saved runs on demand. Passing `RUN_ID` opens that run immediately.

Core keyboard affordances:

- `j` / `k` or arrows move selection and scroll
- `g` launches the composed run
- `m` opens the Team builder, where each role states whether it writes code or acts read-only
- `/` opens a mode-aware command palette; `/model ` first selects a role and then its model, while `/profile `, `/mode `, `/codex-effort `, and `/claude-effort ` show valid values
- `/team` opens the same Team builder; direct role-first commands such as `/model supervisor codex:gpt-6-sol` are also accepted
- direct commands remain available, including `/supervisor codex:gpt-6-sol`, `/scout agy:gemini-4-carbon-low`, `/allow-path internal/,README.md`, `/timeout 15m`, `/watchdog-timeout 5m`, `/lint go vet ./...`, `/watch latest`, and `/scout-retrieval off`. The watchdog is a soft telemetry threshold: it marks a still-running invocation as awaiting telemetry rather than cancelling it. `--timeout` remains the per-invocation limit and runs have a 60-minute total wall-time cap by default.
- `s` opens execution Settings
- `u` opens recent runs
- `r` refreshes
- `p`, `f`, `a`, and `t` toggle detail sections
- `q`, `/exit`, and `/quit` leave the TUI; `Esc` closes the active palette or panel without exiting

The run-detail surface reads `active.json`, `state.json`, `live-progress.json`, `final.json`, and `plan.json` through the same `RunSnapshot` assembly used by status views. While an adapter is active it shows the logical team role, elapsed/idle time, and a tracked-plus-untracked working-diff summary; an invocation queued behind the cross-process Claude lock shows as `waiting` with its queue time. The compose surface remains primary and invokes adapters through the normal runner path.

## Development

Format and test:

```bash
gofmt -w main.go internal/cli/*.go internal/tagteam/*.go internal/tui/*.go
go test ./...
go vet ./...
```

## Scope

This is not intended to be:

- a vendor CLI shim
- a general multi-agent framework
- a credential manager
- a raw model runner

## License

MIT

## Shared Go release

This repository vendors `internal/sharedcatalog` and `internal/acpwire` from
`e3742526/control-hooks`. Edit the canonical sources there. Local
`go test ./internal/sharedcatalog ./internal/acpwire` checks the pinned
files offline. Compare against a trusted control-hooks checkout to find
missed updates. Run these commands from that checkout.

```sh
python3 -m tools.sync_shared_catalog --check-consumer ../tagteam
# After reviewing the change and checking for local edits
python3 -m tools.sync_shared_catalog --vendor ../tagteam
```

The optional weekly workflow uses a trusted `CONTROL_HOOKS_REF`. The
producer's `shared/README.md` describes access, check-only mode and optional
update PRs. Each application still controls its own processes and permissions.
