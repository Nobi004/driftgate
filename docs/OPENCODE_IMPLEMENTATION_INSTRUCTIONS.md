# Driftgate v0.2 Implementation Instructions for opencode

Date: 2026-09-13

You are implementing Driftgate v0.2 from the local repository at `D:\End to End projects\driftgate`.

Primary source documents:

- `docs/V0.2_IMPLEMENTATION_PLAN.md` is the technical contract.
- `docs/FREE_LAUNCH_PLAN.md` is the launch and product-scope contract.
- `docs/MARKET_RESEARCH.md` is background context only.

Treat these instructions as the execution brief. If anything here seems incomplete, prefer the detailed behavior in the two primary source documents rather than inventing a new product direction.

## Mission

Make Driftgate a launch-ready free CLI for AI regression checks.

A user must be able to install one executable, validate a versioned YAML suite, run checks against a supported model or application endpoint, approve a passing run as a baseline, and fail CI when a candidate regresses. All v0.2 functionality remains free under MIT. No accounts, billing, hosted service, telemetry, license server, or paid feature gates.

Do not implement a dashboard, web app, hosted scheduler, GitHub App, payment system, model judge, agent replay engine, arbitrary script runner, or cloud database for v0.2.

## Non-Negotiable Product Rules

1. A misspelled or unknown assertion must fail validation before any provider request.
2. Empty selections, all-skipped runs, typoed tags, and zero-case runs must exit nonzero; never show a green `0/0`.
3. `init` must not overwrite an existing suite unless `--force` is explicitly supplied.
4. Baselines must be explicitly accepted from a complete passing live run; never auto-update baselines after comparison.
5. Comparison must match cases by `(suite_id, test.id)`, not display order or prompt text.
6. Missing, removed, skipped, or incompatible baseline cases must never count as passes.
7. Provider errors, transport errors, assertion failures, skipped cases, cancellation, and config errors must have distinct statuses and exit behavior.
8. Reports must omit raw prompt/output/assertion content by default.
9. `driftgate demo` must be fully recorded/offline and must use the real assertion/comparison/report code.
10. Recorded demo artifacts must not be accepted as production baselines.
11. No feature claim in README, help text, examples, or release notes may describe unimplemented behavior.
12. Do not publish, tag, release, post announcements, send outreach, or buy/use external services unless the project owner separately asks for that.

## Current Known Problems to Fix

These are known from source review and should be treated as release blockers:

- Only `contains` currently executes; unknown assertion types can be ignored.
- Baseline files can be saved/loaded but comparison is not implemented.
- `cmd/run.go` hardcodes a 30s timeout, ignores suite concurrency, and does not forward `--base-url`.
- Suite parsing and provider validation happen in more than one place, causing wrong precedence and wrong target validation.
- Skipped/no-match tests can lead to a successful empty run.
- Saved test results discard useful response, usage, and per-assertion evidence.
- `init` overwrites `.driftgate/suite.yaml`.
- Ollama usage JSON tags should use `prompt_eval_count` and `eval_count`.
- Provider HTTP fixtures and process-level E2E coverage are missing.
- README/help text overclaims several unsupported features.

## Implementation Order

Work in the order below. Keep each phase pull-request-sized, tested, and shippable on its own when possible.

### DG-01: Config, Validation, and Safe Init

Implement first.

Required work:

- Add YAML v1 support with `version: 1`, `suite_id`, and stable per-test `id`.
- Add a legacy adapter for old suites without `version`.
- Parse suites once into raw config, adapt legacy syntax, resolve precedence, validate, compile prompts/assertions, then construct providers.
- Implement scalar precedence: explicit CLI flag > `DRIFTGATE_*` env > YAML > documented default.
- Apply environment overrides for provider, model, base URL, timeout, concurrency, repeat, and max requests.
- Ensure provider override discards inherited provider-specific `api_key_env`, model, and base URL unless explicitly overridden at the same or higher precedence.
- Add `validate [suite]`; it must not need credentials or network.
- Enforce strict YAML: known fields only, one document, no duplicate mapping keys, useful field paths and line/column where practical.
- Validate all tests, including skipped tests.
- Enforce at least one non-skipped selected test.
- Enforce prompt rendering with missing-key errors.
- Add `--force` to `init`; default behavior must refuse to overwrite.

Acceptance checks:

- Unknown assertion exits 2 before any provider request.
- Duplicate YAML keys and unknown fields exit 2.
- Missing template key exits 2.
- No matching tag, all skipped, and empty selected suite exit 2.
- Existing suite survives `driftgate init` without `--force`.
- CLI/env/YAML precedence table is covered by tests.

### DG-02: Result Schema, Statuses, and Exit Mapping

Required work:

- Create `internal/result`.
- Define versioned JSON artifacts with `schema_version: 1`.
- Represent `kind` as `run`, `baseline`, or `comparison`.
- Add explicit statuses: `pass`, `fail`, `error`, `skipped`, `canceled`.
- Add `execution_mode` as `live` or `recorded_demo`.
- Include `suite_id`, case IDs, selection metadata, resolved nonsecret config, hashes, timing, nullable usage, and per-assertion/sample outcomes.
- Add typed error codes for config, provider, transport, protocol, assertion, policy, filesystem, baseline, and cancellation.
- Centralize exit mapping:
  - `0` success
  - `1` assertion/policy/regression failure
  - `2` usage/config/artifact/baseline incompatibility/refused overwrite
  - `3` provider/transport/protocol/filesystem/internal execution error
  - `130` cancellation
- Avoid `os.Exit` in internal packages.
- Support JSON-only stdout when `--output -` is used; diagnostics go to stderr.

Acceptance checks:

- JSON artifacts parse and contain no raw secret values.
- Unknown usage values serialize as `null`, not `0`.
- Policy failure exits 1.
- Config/baseline compatibility failures exit 2 before live requests.
- Provider/protocol errors exit 3 and are not counted as quality regressions.

### DG-03: Assertion Engine

Required work:

- Implement assertion factory and compile assertions before network access.
- Support exactly these assertion types:
  - `contains`
  - `equals`
  - `regex`
  - `is_json`
  - `json_schema`
  - `one_of`
- Reject unknown types and meaningless type-specific fields.
- `contains`: nonempty `value`, case-insensitive by default, optional `case_sensitive`, optional `negate`.
- `equals`: exact string comparison, optional `negate`.
- `regex`: Go regexp, match anywhere unless anchored, optional `negate`, invalid pattern exits 2.
- `is_json`: exactly one complete JSON value; reject trailing text, duplicate object keys, and code fences.
- `json_schema`: Draft 2020-12, inline `schema` or `schema_file`, local internal refs only, no network/external file refs.
- `one_of`: nonempty distinct string values, exact match.
- Use `github.com/santhosh-tekuri/jsonschema/v6` for JSON Schema.
- Evaluate assertions against original output before redaction/truncation.

Acceptance checks:

- Tests cover positive, negative, malformed, duplicate-key JSON, Unicode, and invalid schema/regex cases.
- Malformed model JSON is an assertion failure, not a provider error.
- Malformed provider envelopes remain execution errors.
- Invalid assertions cause zero provider requests.

### DG-04: Providers and HTTP Application Target

Required work:

- Evolve provider API from `Generate(ctx, prompt)` to `Generate(ctx, Request)`.
- Request includes rendered prompt and typed generation options.
- Response includes text, nullable usage counts, requested model, actual model if available, finish reason, and elapsed time.
- Keep Anthropic, Groq, and Ollama.
- Fix Ollama usage fields to `prompt_eval_count` and `eval_count`.
- Add `openai-compatible` for non-streaming chat completions:
  - one user message
  - non-streaming
  - string content only
  - bearer auth or explicit keyless loopback mode
  - normalized `base_url` plus `/chat/completions`
- Add `http` provider for application endpoint tests:
  - POST JSON only
  - structured YAML body
  - recursively render string values only
  - headers must reference environment variables with optional literal prefix
  - response selected through RFC 6901 JSON pointer
  - selected value must be a string
  - redirects disabled
  - HTTPS required except loopback
  - response body limit 2 MiB
- Do not support raw shell execution, arbitrary expression evaluation, TLS bypass, URL credentials, or request-body dumps by default.

Acceptance checks:

- Fixture tests cover auth headers, URL normalization, JSON body escaping, response pointer escaping, missing/non-string pointer, oversized response, redirects, malformed JSON, 4xx no retry, and sanitized errors.
- `--base-url` works for model providers and is rejected for `http`.
- Validate does not require missing runtime header secrets; run does.

### DG-05: Runner, Repeats, Retries, Limits, and Cancellation

Required work:

- Runner accepts a compiled plan, not a filename.
- Implement fixed worker pool; do not create one goroutine per case.
- Respect concurrency 1-64.
- Implement repeat 1-20.
- Implement sample timeout up to 10 minutes.
- Implement request ceiling preflight:
  `selected_non_skipped_cases * repeat * (1 + max_retries) <= max_requests`
- Implement bounded retries:
  - retry only 429/502/503/504 for inference adapters
  - HTTP retries only when explicitly configured
  - never retry assertions, 400/401/403/404, malformed envelopes, or uncertain timed-out requests
  - respect bounded `Retry-After`
- Make queue acquisition and in-flight requests cancellation-aware.
- Preserve completed and canceled states in artifacts when possible.

Acceptance checks:

- Peak in-flight requests never exceeds configured concurrency.
- Request ceiling refuses oversized plans before requests.
- Timeout budget includes attempts and backoff.
- Assertion failures do not trigger retries.
- Cancellation stops dispatch and returns 130.

### DG-06: Reports and Output Privacy

Required work:

- Terminal, JSON, JUnit, and Markdown reports must render from the same result object.
- Verdicts/counts must agree across formats.
- Default reports omit raw prompts, outputs, request bodies, headers, assertion values, and schemas.
- `--include-output` opt-in redacts known secrets and truncates content fields to 8 KiB after assertions evaluate original data.
- `--output`, `--junit`, and `--markdown` create parent directories.
- Report files must not alias the suite, baseline, schema/prompt file, or each other.
- Use atomic report writes where appropriate.
- Terminal disables ANSI styling when redirected or `NO_COLOR` is set.
- JUnit maps assertion/policy failure to `<failure>`, execution/cancellation to `<error>`, skipped to `<skipped>`.
- Markdown escapes table delimiters and HTML.

Acceptance checks:

- Golden fixture verdicts agree across all report formats.
- JSON-only stdout is parseable.
- XML is valid.
- Long/multiline/backtick/HTML content cannot break Markdown.
- Secret values do not appear in default reports.

### DG-07: Baseline Accept and Compare

Required work:

- Add `baseline accept RESULT --path PATH [--force]`.
- Add `compare BASE CANDIDATE`.
- Add `run --compare PATH`.
- Accept baselines only from complete passing `execution_mode: live` run artifacts.
- Reject `recorded_demo` artifacts for public baseline accept/compare with exit 2.
- Use no-replace baseline writes unless `--force`.
- Use atomic write and lock behavior that preserves old baselines on failure.
- Match on `(suite_id, test.id)`.
- Fingerprint rendered prompt, assertion contract, and target/generation config with versioned canonical SHA-256 hashes.
- Prompt changes are allowed and labeled.
- Assertion, repeat, and policy changes are incompatible.
- Provider/model/endpoint/generation/timeout/retry changes require `--allow-target-change`.
- Added/removed selected IDs require `--allow-case-changes`.
- Zero common cases still exits 2.
- Candidate below absolute threshold exits 1.
- Candidate execution error exits 3.
- Lower candidate pass rate is a regression.
- Never automatically approve a new baseline after comparison.

Acceptance checks:

- Reordered IDs compare correctly.
- Removed, added, skipped, duplicate, corrupt, legacy, and new-schema artifacts are handled exactly as specified.
- Lower pass rate fails according to policy.
- Baseline overwrite refusal preserves existing file.
- Simultaneous accepts cannot corrupt the baseline.

### DG-08: Migration, Examples, and Documentation

Required work:

- Keep legacy contains suites working through documented migration rules.
- Add docs/examples for:
  - ticket classification/routing
  - structured extraction
  - HTTP application endpoint
- Include green and deliberate-failure examples separately.
- Update `.gitignore` guidance so committed suites and approved metadata baselines are possible, while generated/private artifacts stay ignored.
- Correct README, ABOUT, help text, and examples to match the implemented binary.
- Remove unsupported claims:
  - fixed provider free-tier guarantees
  - baseline comparison claims before implementation
  - infrastructure-drift wording
  - loop-detection promises
  - broad safety/legal/compliance/translation/code-validity claims
- Use the actual Go version from `go.mod`.

Acceptance checks:

- Existing simple contains suites still run or produce actionable migration errors.
- New examples validate.
- Docs do not require users to read all planning documents for first use.
- Claims match the shipped CLI exactly.

### DG-11: Recorded Demo

Implement before release packaging, even though it is listed after DG-10 in numbering.

Required work:

- Add `driftgate demo [--output-dir PATH]`.
- Reject unrelated provider/model/key/compare flags.
- Do not load `.env`, credentials, network, subprocesses, or live providers.
- Embed three synthetic ticket-routing cases and two recorded response sets.
- Baseline must pass 3/3.
- Candidate must pass 2/3 with exactly one valid-but-wrong routing label regression.
- Use production assertion, result, comparison, and report code.
- Clearly label every screen/artifact: `Recorded demo - no live model calls`.
- Default behavior writes no files.
- Optional export writes exactly:
  - `demo-baseline.json`
  - `demo-candidate.json`
  - `demo-summary.md`
- Export must refuse if any target file already exists.
- Exported artifacts use `execution_mode: recorded_demo`.
- Demo exits 0 only when its expected self-check outcomes are observed.

Acceptance checks:

- Empty environment and unavailable network still pass.
- Default demo leaves workspace unchanged.
- Altered recorded output changes assertion outcomes.
- Wrong self-check exits nonzero.
- Export refusal leaves existing files unchanged.
- Public baseline/compare commands reject demo artifacts.
- Process-level E2E passes on supported OSes.

### DG-09: CI, Packaging, and Process E2E

Required work:

- Add offline process-level E2E tests:
  - init twice
  - validate without keys
  - run/accept/compare good fixture
  - run/compare bad fixture
  - provider error
  - every exit code
  - legacy suite behavior
  - arbitrary working directory
- Add native OS test matrix for Linux, Windows, and macOS.
- Run `go test ./...`, `go vet ./...`, and `go test -race ./...` on Linux CI with required compiler.
- Build versioned binaries for:
  - Linux amd64/arm64
  - macOS amd64/arm64
  - Windows amd64
- Embed version, commit, and build date.
- Generate SHA-256 checksums.
- Provide a complete GitHub Actions consumer workflow that:
  - installs pinned/checksum-verified binary
  - validates suite
  - runs candidate
  - compares against trusted baseline
  - uploads reports with `always()`
  - preserves original nonzero test exit
  - avoids secrets on untrusted forks

Acceptance checks:

- Cross-compilation is not treated as OS support until native runtime smoke tests pass.
- Downloaded candidate binary runs known pass/fail/error scenarios.
- CI examples preserve failures and protect secrets.

### DG-10: Pilot Fixes and Release Candidate Acceptance

Required work:

- Resolve all known false-pass defects.
- Verify advertised providers live and record exact endpoint/model combinations.
- Observe real onboarding with free users as described in `docs/FREE_LAUNCH_PLAN.md`.
- Patch release blockers discovered by pilots.
- Keep unsupported or unverified provider/model combinations out of docs.

Acceptance checks:

- No known silent-pass or baseline-loss defect remains.
- Five clean-user onboarding observations completed; at least four meet demo and diagnosis targets.
- Three external free pilot repositories run real checks.
- Two pilot repositories repeat a meaningful run at least seven days later.
- README, CLI help, examples, release notes, and video script match actual binary behavior.

## CLI Contract to Deliver

Implement these commands and semantics:

```sh
driftgate init --provider PROVIDER --model MODEL
driftgate validate .driftgate/suite.yaml
driftgate run .driftgate/suite.yaml --output artifacts/run.json
driftgate baseline accept artifacts/run.json --path .driftgate/baselines/main.json
driftgate run .driftgate/suite.yaml --compare .driftgate/baselines/main.json --output artifacts/next.json
driftgate compare .driftgate/baselines/main.json artifacts/next.json --output artifacts/comparison.json
driftgate demo
driftgate version
```

Preserve existing flags where possible:

- `--provider`
- `--model`
- `--base-url`
- `-c` / `--concurrency`
- `--tag`

Add:

- `--timeout`
- `--repeat`
- `--max-requests`
- `--output`
- `--junit`
- `--markdown`
- `--include-output`
- `--compare`
- `--allow-target-change`
- `--allow-case-changes`
- `--force` where specified

## Exit Codes

Use these consistently:

| Code | Meaning |
| --- | --- |
| 0 | Completed and all applicable gates passed |
| 1 | Assertion, policy, or regression gate failed |
| 2 | Usage/configuration error, empty selection, invalid artifact, baseline incompatibility, or refused overwrite |
| 3 | Provider, transport, protocol, filesystem, or unexpected internal execution error |
| 130 | User cancellation |

Precedence after execution:

1. cancellation
2. execution/output-write error
3. policy failure
4. success

## Data and Security Rules

- Never serialize API keys or resolved secrets.
- Reject inline `api_key` in v1 suites.
- Legacy inline keys are deprecated fallback only and must never be serialized.
- Redact known secret values when `--include-output` is used.
- Do not add hidden telemetry or automatic uploads.
- Do not ask users to paste `.env` contents in docs or issue templates.
- HTTP header values must come from environment references, not literal secrets.
- Do not allow URL userinfo credentials.
- Do not allow TLS verification bypass.
- Do not dump raw response bodies by default.

## Testing Requirements

At minimum, add tests for:

- Config precedence and validation.
- Legacy suite adapter.
- Assertion factory and all six assertions.
- JSON duplicate-key detection.
- JSON Schema local refs and blocked external refs.
- Native provider fixtures.
- Compatible chat fixture.
- HTTP provider fixture.
- Retry and cancellation behavior.
- Fixed worker pool concurrency cap.
- Request ceiling preflight.
- Result schema validation.
- JSON/JUnit/Markdown/terminal report agreement.
- Baseline acceptance and comparison.
- Atomic/no-replace baseline persistence.
- Demo isolation and export behavior.
- Process-level CLI E2E.

Required commands before considering a phase complete:

```sh
go test ./...
go vet ./...
```

Before release candidate:

```sh
go test -race ./...
```

Run the race test on Linux CI if local Windows lacks the required C compiler.

## Implementation Style

- Keep the existing Go CLI architecture unless a small refactor is needed to meet the contract.
- Prefer standard library packages.
- Add only justified dependencies; JSON Schema dependency is expected.
- Keep command packages thin; put business logic in internal packages.
- Make provider calls mockable.
- Make file writes testable with temp directories.
- Use stable ordering in artifacts and reports.
- Avoid broad rewrites unrelated to the v0.2 contract.
- Do not silently change user-authored files.

## Suggested Branch and Commit Flow

Use small branches or commits by phase:

1. `codex/dg-01-config-validation`
2. `codex/dg-02-result-schema`
3. `codex/dg-03-assertions`
4. `codex/dg-04-providers-http`
5. `codex/dg-05-runner-limits`
6. `codex/dg-06-reports`
7. `codex/dg-07-baselines`
8. `codex/dg-08-docs-examples`
9. `codex/dg-11-recorded-demo`
10. `codex/dg-09-ci-packaging`
11. `codex/dg-10-pilot-fixes`

DG-11 must land before DG-09 release packaging sign-off.

## Definition of Launch Ready

The project is not launch ready until all of these are true:

- DG-01 through DG-11 acceptance checks pass.
- No known silent-pass defect remains.
- No known baseline-loss defect remains.
- Unknown assertions and empty selections fail before requests.
- Recorded demo works without keys, network, or default file writes.
- Demo artifacts cannot become production baselines.
- JSON, terminal, JUnit, and Markdown reports agree.
- Native binaries have passed runtime smoke tests on every advertised OS/architecture.
- Linux race test has passed.
- README, CLI help, examples, release notes, and launch copy match the built binary.
- Provider/model combinations in docs have been live verified.
- CI examples protect secrets and preserve failed exit codes.
- Free-cost wording is accurate: Driftgate is free; user-selected external APIs/CI/local hardware may cost money.

If any item is missing, label the artifact as an alpha or release candidate, not v0.2 launch-ready.

## First Task for opencode

Start with DG-01 only.

Deliver a focused change that:

- Introduces the new config resolver and validation path.
- Adds `validate`.
- Makes `init` safe by default.
- Rejects unknown assertions and empty selections before network access.
- Fixes flag/env/YAML precedence for provider, model, base URL, timeout, concurrency, repeat, and max requests.
- Adds regression tests proving the behavior.

After DG-01 passes tests, proceed to DG-02. Do not skip ahead to launch assets, packaging, or public announcements.
