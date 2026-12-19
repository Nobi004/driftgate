# Driftgate DG-03 Through DG-07 Implementation Plan

Date: 2026-09-13

This plan continues from DG-01 and DG-02. It keeps the product free and local, and it does not add hosted services, accounts, telemetry, billing, or public launch actions.

## Scope

Implement the core v0.2 release gate through baseline comparison:

1. DG-03: assertion engine
2. DG-04: provider request contract, compatible chat, and HTTP application target
3. DG-05: runner limits, retries, repeats, and cancellation
4. DG-06: JSON/JUnit/Markdown/terminal reports and output privacy
5. DG-07: baseline accept and compare

## Execution Order

### 1. DG-03 Assertions

Implement an assertion factory in `internal/assertion` and compile assertions during config validation before any network request.

Supported assertion types:

- `contains`
- `equals`
- `regex`
- `is_json`
- `json_schema`
- `one_of`

Acceptance:

- Unknown assertion types fail validation.
- Invalid regex and schema fail validation.
- JSON duplicate keys fail `is_json`.
- `json_schema` supports Draft 2020-12 with local refs only.
- Assertion failures never leak expected values in default artifacts.

### 2. DG-04 Providers

Move providers from `Generate(ctx, prompt string)` to `Generate(ctx, Request)` where request includes rendered prompt and generation options.

Add:

- `openai-compatible`
- `http`

Acceptance:

- Existing `anthropic`, `groq`, and `ollama` still work.
- Compatible chat normalizes `/chat/completions`.
- HTTP target sends structured JSON POST bodies and extracts a string with RFC 6901 JSON pointer.
- Redirects are disabled.
- HTTPS is required except loopback.
- Response bodies are capped.
- Provider errors are typed and sanitized.

### 3. DG-05 Runner Controls

Add fixed worker pool behavior, timeout, retry policy, repeats, request ceilings, and cancellation.

Acceptance:

- Planned request count includes retries.
- Concurrency never exceeds the configured cap.
- Canceled queued work is recorded as canceled.
- Provider retry does not retry assertion failures.
- Provider errors do not become assertion failures.

### 4. DG-06 Reports

Keep JSON as canonical. Add JUnit and Markdown from the same result artifact.

Acceptance:

- Terminal, JSON, JUnit, and Markdown agree on status counts.
- `--output -` is JSON-only stdout.
- JUnit uses failure for assertion/policy failures and error for execution errors.
- Markdown escapes table content.
- Default reports omit raw prompt/output/assertion values.

### 5. DG-07 Baselines

Add explicit commands:

- `driftgate baseline accept RESULT --path PATH [--force]`
- `driftgate compare BASE CANDIDATE`
- `driftgate run --compare PATH`

Acceptance:

- Baselines are accepted only from complete passing `execution_mode: live` run artifacts.
- Recorded demo artifacts are rejected.
- Baseline writes are no-replace by default and atomic.
- Compare matches by `(suite_id, case.id)`.
- Changed assertions/repeat/policy are incompatible.
- Target changes require `--allow-target-change`.
- Case additions/removals require `--allow-case-changes`.
- Lower pass rate on matched cases is a regression.
- Candidate provider errors exit 3.

## Definition of Done

- `go test ./...` passes.
- `go vet ./...` passes.
- Process smoke tests cover pass, assertion failure, provider error, and baseline regression.
- README reflects implemented features only.
- Planning docs remain honest about anything deferred.
