# Changelog

The main changes in each version. The release notes have the details.

## Unreleased

**Changed**

- A failed check says what the suite expected and a safe fact about the answer, such as
  its length or the JSON path. The answer itself is not quoted. The comparison and the
  pull request comment carry the same reason.
- Reports use `schema_version: 2`. Accept every baseline again.
- A comparison warns, without blocking, when a different model answered than in the
  baseline. The model the server names is now recorded for every model provider.
- An answer that was cut off or refused is named as the reason of a failure. With no
  text it always fails. For Claude this is now a failed check (exit 1), not a provider
  error (exit 3).
- A provider error no longer stops the other samples of a case. They still run, so
  `repeat` can send more requests than before. The case is still an error. A rejected
  credential or a request that cannot be built stops it at once.

**Fixed**

- The run schema accepts reports from a suite with a `request` block.
- A retry now waits as long as the provider asks with `Retry-After`, up to one minute.
  If that is longer than the limit or than the time left for the sample, the provider's
  error is reported at once.
- When the variable for a request header is not set, the error now names it. Before, it
  was the general "provider request failed" message, and DriftGate tried again for no
  reason. The exit code is still 3, and no request is sent.

## v0.4.0 (2026-12-29)

[Release notes](docs/releases/v0.4-release-notes.md) ·
[How to move to v0.4.0](docs/MIGRATION_V0.4.md)

**Before you upgrade**

- Accept every baseline again.
- `contains` is now case-sensitive. Set `case_sensitive: false` for the earlier
  behavior.
- Unknown fields in a suite are now errors.
- A request header may read only `DRIFTGATE_*` variables, or ones you allow with
  `--allow-header-env`.
- A custom address for a hosted model must come from the command line or the
  workflow, not from the suite.

**Not checked with a real model yet:** Claude. The `openai-compatible` provider was
checked with Groq's endpoint only.

**Security**

- A suite can no longer send a CI secret or a provider key to a host of its choice.
- `.env` loading is limited to documented settings.
- Every archive has a signed record of where it was built, and the Action checks it.
- The program is built with Go 1.26.12, which fixes known problems in Go's network
  code.

**Added**

- Current model settings, `negate` for every assertion, and hosted
  `openai-compatible` endpoints.
- Several gates in one workflow, with the Action's `artifact-name` input.
- License notices of the included projects in every archive.

**Fixed**

- Only rate limits, server errors and network errors are retried.
- The GitHub Action can start its scripts on Linux and macOS.
- A changed prompt no longer blocks a comparison.
- A refused baseline names the changed test and explains how to accept a new one, in
  the log, the reports and the pull request comment.
- `driftgate version` and run reports show the real version after `go install`.

`v0.4.0-rc.3` and `v0.4.0-rc.4` were prereleases. `v0.4.0-rc.1` and `v0.4.0-rc.2` were
never published.

## v0.3.0-rc.1 (2026-12-19, prerelease)

[Release notes](docs/releases/v0.3-release-notes.md)

- Comparing with a baseline no longer runs every case twice.
- The run schema accepts results from the `http` provider.
- `init` keeps `--model` for the `http` provider.
- Credential errors name the environment variable that was used.

## v0.2.0 (2026-12-19)

[Release notes](docs/releases/v0.2-release-notes.md) ·
[How to move to v0.2](docs/MIGRATION_V0.2.md)

- First published release, for Linux, macOS and Windows.
- Accepted baselines, six assertion types, model and HTTP application providers, and
  JSON, Markdown and JUnit reports.
