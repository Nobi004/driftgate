# Driftgate Release Checklist

Use this checklist before publishing a public release.

Follow the [release-ready improvement plan](RELEASE_READY_IMPROVEMENT_PLAN.md) for work order, owners, acceptance criteria, and candidate versus stable-launch gates. Record evidence against the exact candidate commit and distributed binaries; do not check items based only on a plan or a prior development run.

The current candidate is **v0.3.0**. Its recorded evidence is in
[v0.3 evidence](releases/v0.3-evidence.md); the published **v0.2.0** record is in
[v0.2 evidence](releases/v0.2-evidence.md).

## Local Engineering Gate

Current local results are in [v0.3 evidence](releases/v0.3-evidence.md). Checkboxes below deliberately remain final-publication gates: a verified archive must come from a frozen, reviewed release commit, and the Linux CI and native-target rows can only be closed by a hosted runner.

- [x] `go test ./...` passes. *(v0.3 candidate: all 11 packages ok)*
- [x] `go vet ./...` passes. *(v0.3 candidate: no diagnostics)*
- [ ] Linux CI `go test -race ./...` passes.
- [x] `driftgate demo` exits 0 with no API keys and no default file writes. *(v0.3 candidate)*
- [x] `driftgate demo --output-dir PATH` exports exactly three files and refuses overwrite. *(v0.3 candidate)*
- [ ] Public `baseline accept` rejects recorded-demo artifacts.
- [ ] Public `compare` rejects recorded-demo artifacts.
- [x] HTTP demo suite validates locally. *(v0.3 candidate: `OK: 2 selected test(s), 0 skipped`)*
- [ ] Known-good HTTP fixture run can be accepted as a baseline.
- [ ] Known-bad HTTP fixture candidate exits 1 through comparison.
- [ ] Provider/runtime fixture errors exit 3.
- [ ] Validation/configuration failures exit 2.

## Packaging Gate

- [ ] Linux amd64 binary built and smoke-tested.
- [ ] Linux arm64 binary built and smoke-tested.
- [ ] macOS amd64 binary built and smoke-tested.
- [ ] macOS arm64 binary built and smoke-tested.
- [ ] Windows amd64 binary built and smoke-tested.
- [ ] SHA-256 checksums generated.
- [ ] `driftgate version` prints version, commit, and build date.
- [ ] README install instructions match the release artifacts.

## Live Provider Verification

Record only provider/model combinations that were actually tested.

| Provider | Model | Date | Command | Result | Notes |
| --- | --- | --- | --- | --- | --- |
| groq | `openai/gpt-oss-20b` | 2026-12-20 | `go run . run groq-suite.yaml --output groq-run.json` | Pass — 2/2, exit 0 | Live hosted API call; artifact records `execution_mode: live` |
| http | local fixture application | 2026-12-20 | `go run . run http-suite.yaml --output http-run.json` | Pass — 2/2, exit 0 | Real HTTP round trip against a local app; not a hosted model |
| anthropic | `claude-sonnet-4-5` | 2026-12-20 | `go run . run anthropic-suite.yaml --output anthropic-run.json` | Fail — 0/1, exit 3 | Live call attempted, API returned HTTP 401; credential is not a working Anthropic key |
| ollama | — | — | — | Unverified | No server on `127.0.0.1:11434`; `ollama` binary not installed |
| openai-compatible | — | — | — | Unverified | No local server on ports 8000/1234/8080 |

Fixture-based Go tests do not count as live verification. The `anthropic` row is a
negative result: it proves the request path and the credential diagnostic work, not
that the provider succeeds with a valid key.

## Pilot Feedback Gate

- [ ] Five testers run `driftgate demo`.
- [ ] At least four can explain the intentional regression within five minutes.
- [ ] Three testers connect a real local model, hosted provider, or HTTP endpoint.
- [ ] No known silent-pass defect remains.
- [ ] No baseline overwrite/loss defect remains.
- [ ] README, examples, and CLI help match observed behavior.

## Launch Decision

Launch only when the engineering and packaging gates pass, and live/pilot evidence supports the claims made in README and release notes.

For the current candidate the launch decision is **candidate-ready, not ready**: the
local gates and the Windows native archive pass, while the native-target matrix, the
Linux race job, and the action shell-script harness are pending CI. Tag `v0.3.0-rc.1`
and wait for those to be observed green before publishing `v0.3.0`.
