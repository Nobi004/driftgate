# Driftgate Completion Plan: DG-08 Through DG-11

Date: 2026-09-13

This plan finishes the local/free v0.2 launch surface after DG-01 through DG-07. It avoids hosted services, telemetry, billing, public announcements, and claims that require live provider credentials or pilot users.

## Scope

1. DG-08: examples, migration notes, and documentation cleanup
2. DG-11: recorded offline demo
3. DG-09: CI, release packaging scaffolding, and process-level smoke checks
4. DG-10: launch verification checklist and live-provider evidence template

## DG-08 Implementation

Add realistic examples under `docs/examples/`:

- classification suite using `one_of`
- extraction suite using `is_json` and `json_schema`
- HTTP application endpoint suite using `provider: http`

Add a migration guide that explains legacy suites, required v1 fields, test IDs, provider/model changes, baseline replacement, and exit-code changes.

Acceptance:

- README links to examples and migration docs.
- Example suites validate without credentials when possible.
- Docs no longer describe implemented features as planned.

## DG-11 Implementation

Add `driftgate demo [--output-dir PATH]`.

Behavior:

- No `.env` loading.
- No provider construction.
- No network requests.
- No file writes unless `--output-dir` is supplied.
- Uses the real result, assertion, report, and comparison code.
- Prints clear terminal output labeled `Recorded demo - no live model calls`.
- Demonstrates a passing baseline and a candidate with one intentional regression.
- Optional export writes exactly `demo-baseline.json`, `demo-candidate.json`, and `demo-summary.md`; refuses if any exists.
- Exported artifacts use `execution_mode: recorded_demo`.
- Public `baseline accept` and `compare` reject recorded-demo artifacts.

Acceptance:

- Default demo exits `0` when the expected self-check outcome is observed.
- Public baseline/compare commands reject demo artifacts with exit `2`.
- Export refusal leaves existing files unchanged.

## DG-09 Implementation

Add repository automation assets:

- GitHub Actions workflow for test/vet/build smoke.
- Release workflow/scaffold for multi-OS archives and checksums.
- A local release-check script that builds the CLI and runs offline smoke commands.

Acceptance:

- `go test ./...` and `go vet ./...` pass.
- Local release check runs without API keys.
- Packaging scripts do not publish anything by themselves.

## DG-10 Preparation

DG-10 cannot be fully completed inside this local implementation pass because it requires:

- live provider credentials
- provider-specific model choices available to the user
- pilot user feedback
- OS runner execution on Windows, Linux, and macOS

Prepare:

- live verification checklist
- pilot feedback template
- release gate checklist

Acceptance:

- Project has a clear checklist for external sign-off before public launch.
- README says live verification is required before advertising a provider/model combination.
