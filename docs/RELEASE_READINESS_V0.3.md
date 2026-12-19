# Release Readiness Plan — v0.3.0

Prepared after the senior QA review of v0.2.0. This plan takes the repository from
"green test suite, three unverified gaps" to "release ready", with every claim tied to
recorded evidence.

## Status: implemented — candidate ready

All five gaps (RR-A through RR-E) are closed on branch `release/v0.3.0`. The recorded
evidence is in [v0.3 evidence](releases/v0.3-evidence.md). The local gates pass; the
native-target matrix, the Linux race job, and the action shell-script harness are
pending CI and are recorded as such rather than as passed.

## Starting state

A QA pass on commit `5500ad2` found and fixed three defects:

| ID | Severity | Summary |
| --- | --- | --- |
| QA-01 | High | Baseline pre-flight comparison reported 10 spurious execution errors |
| QA-02 | High | Published `run.schema.json` rejected every `http`-provider artifact |
| QA-03 | Medium | `init` silently discarded `--model` for the `http` provider |

All three are fixed with regression tests. The test suite, `go vet`, and
`scripts/release-check.ps1` pass locally.

## Why this is not release ready yet

The green suite does not cover the release surface. Four gaps remain, ordered by risk to
a user of the published release.

### RR-A — The GitHub Action's shell scripts have never been executed

`action/install.sh` and `action/run.sh` are the entry point for every CI consumer. They
were reviewed statically but not run: this host has no WSL distribution, so bash is
unavailable. `run.sh` carries the gate's exit code, the verdict mapping, and secret
handling — the exact logic that decides whether a pull request is blocked. A single
typo there is invisible to `go test`.

**Work:** add a CI-executable harness for both scripts that runs on `ubuntu-latest`,
covering version pinning, checksum-mismatch refusal, exit-code propagation, verdict
mapping, and secret handling. Make it part of the `CI` workflow so the scripts cannot
regress silently.

**Acceptance:** the harness runs in CI on every push and fails on any behaviour change
away from the documented contract.

### RR-B — Schemas are never validated against real artifacts

`internal/result/schema_test.go` asserts only that the three schema files parse as JSON.
It never validates a generated artifact against them. This is precisely why QA-02 passed
CI: the repository's own published schema contradicted its own output for an entire
provider, and nothing checked.

**Work:** add a Go test that generates a run, baseline, and comparison artifact and
validates each against the shipped schema in `docs/schemas/`. Cover both the `http`
provider (empty `requested_model`) and a model provider (populated `requested_model`), so
the conditional constraint added for QA-02 is locked in.

**Acceptance:** the test fails against the pre-QA-02 schema and passes against the
current one. A future schema/output drift fails CI.

### RR-C — Credential resolution is opaque when it fails

`godotenv.Load()` does not override an already-exported variable. A stale
`GROQ_API_KEY` in the shell therefore silently shadows the value in `.env`, and the run
fails with the generic `provider request failed` and exit 3. The behaviour is correct,
but the diagnostic does not name the variable that was actually read.

**Work:** make the provider credential error name the environment variable that was
resolved, without ever printing the value.

**Acceptance:** a run with an unset provider key names the missing variable. The
variable *name* appears; the *value* never does.

### RR-D — Line-ending handling makes formatting checks meaningless on Windows

`core.autocrlf=true` checks out LF-stored sources as CRLF. `gofmt -l` therefore flags
every Go file in the repository, so the check carries no signal and a maintainer cannot
tell a real formatting defect from the environment. `git ls-files --eol` confirms the
index itself stores LF (`i/lf`), so no source is actually misformatted.

**Work:** add a `.gitattributes` rule normalising Go, YAML, JSON, and Markdown files to
LF in the working tree, and verify `gofmt -l` reports only genuinely unformatted files.

**Acceptance:** `gofmt -l .` reports no files on a clean checkout.

### RR-E — Live provider verification covers one of five providers

Only Groq has been exercised against a live API. Anthropic, Ollama, and
openai-compatible have credentials available in this environment but have not been
verified; the `http` provider has only been exercised against a local fixture.

**Work:** run the provider matrix against live endpoints where credentials exist, and
record the results in `docs/releases/v0.2-evidence.md` and the checklist table. Record
nothing that was not actually executed.

**Acceptance:** the evidence file lists only provider/model combinations actually
tested, each with date, command, and result. Where a provider could not be verified,
it is stated as unverified rather than assumed.

**Outcome.** The matrix was executed on 2026-12-20. Groq passed against a live hosted
call (2/2 cases, exit 0). The `http` provider passed a real HTTP round trip against a
local application (2/2 cases, exit 0). Anthropic was attempted live and rejected with
HTTP 401 by the configured credential, so it is recorded as a negative result, not a
pass. Ollama and OpenAI-compatible had no reachable server and are recorded as
unverified. No combination was recorded that was not executed.

## Explicitly out of scope

- **Five-user external pilot.** Requires people outside this repository. The protocol in
  `docs/PILOT_PROTOCOL.md` stands; no observations will be fabricated.
- **Public release publication.** Creating a tag and a published GitHub release is an
  owner decision. This plan produces the verified candidate and the evidence to justify
  it; it does not publish.
- **Native archives for four of five targets.** The release workflow builds and verifies
  these on real runners. This host can produce and verify the Windows amd64 archive only.

## Branching strategy

The repository has `main` tracking `origin/main` and a `develop` branch that is behind.
Releases are cut from `main`, and `main` is the branch CI runs on.

For this work:

1. Branch `release/v0.3.0` from `main` at `5500ad2`.
2. Commit the plan, then the implementation in logical commits.
3. Fast-forward `main` to the branch once CI is green.
4. Tag `v0.3.0` **only** if the release assessment below passes; otherwise leave `main`
   advanced but untagged and report what is still open.

This keeps `main` always releasable, gives the reviewer one branch to inspect, and
avoids mixing the release work into an already-diverged `develop`.

## Commit plan

| # | Commit | Contents |
| --- | --- | --- |
| 1 | `docs: add the v0.3.0 release readiness plan` | This plan |
| 2 | `test: validate generated artifacts against the published schemas` | RR-B |
| 3 | `fix: name the provider credential variable in credential errors` | RR-C |
| 4 | `test: cover the release action shell scripts in CI` | RR-A |
| 5 | `chore: normalise source line endings for Windows checkouts` | RR-D |
| 6 | `docs: record live provider verification and release status` | RR-E + status accuracy |

## Final release assessment

After implementation, the release is ready only if **all** of the following hold:

- `go test -count=1 ./...` passes.
- `go vet ./...` passes.
- `gofmt -l .` reports no files.
- `scripts/release-check.ps1` passes and is repeatable.
- `scripts/package-release.ps1` produces a verified native archive whose extracted
  binary passes the e2e suite.
- The artifact-against-schema test passes for both provider shapes.
- The action harness passes in CI.
- The provider evidence table lists only actually-tested combinations.

**Decision rule.** If the local gates pass but CI has not yet confirmed the race detector
or the action harness, the release is *candidate-ready*: `main` is merged and tagged
`v0.3.0-rc.1`, and publication waits for CI. If every gate passes, the release is
*ready* and the tag is `v0.3.0`.

Any gate that cannot be executed on this host is reported as pending CI rather than
claimed as passing.
