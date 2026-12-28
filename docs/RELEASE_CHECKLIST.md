# Driftgate Release Checklist

Use this checklist before publishing a public release.

Follow the [release-ready improvement plan](RELEASE_READY_IMPROVEMENT_PLAN.md) for work order, owners, acceptance criteria, and candidate versus stable-launch gates. Record evidence against the exact candidate commit and distributed binaries; do not check items based only on a plan or a prior development run.

The next release is **v0.4.0**. Its candidate does not exist yet, so every box is
open. Tick a box only for the exact candidate commit, and record the proof in a
new evidence file. Earlier records: [v0.4.0-rc.1](releases/v0.4-evidence.md),
[v0.3.0](releases/v0.3-evidence.md), [v0.2.0](releases/v0.2-evidence.md).

Name the tag `vX.Y.Z` or `vX.Y.Z-rc.N`, for example `v0.4.0-rc.2`. The release
build refuses any other form.

## Local Engineering Gate

- [ ] `go test ./...` passes.
- [ ] `go vet ./...` passes.
- [ ] Linux CI `go test -race ./...` passes.
- [ ] `driftgate demo` exits 0 with no API keys and no default file writes.
- [ ] `driftgate demo --output-dir PATH` exports exactly three files and refuses overwrite.
- [ ] Public `baseline accept` rejects recorded-demo artifacts.
- [ ] Public `compare` rejects recorded-demo artifacts.
- [ ] HTTP demo suite validates locally.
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
- [ ] The README Action example and the [CI quickstart](CI_QUICKSTART.md) run with the published version.

## Live Provider Verification

Record only provider/model combinations that were actually tested.

| Provider | Model | Date | Command | Result | Notes |
| --- | --- | --- | --- | --- | --- |
| groq | | | | Not run | |
| anthropic | | | | Not run | |
| openai-compatible | | | | Not run | |
| ollama | | | | Not run | |
| http | | | | Not run | |

Tests against local fixtures do not count as live checks. Results for v0.3.0 are in
[its evidence](releases/v0.3-evidence.md#live-provider-verification).

## Pilot Feedback Gate

- [ ] Five testers run `driftgate demo`.
- [ ] At least four can explain the intentional regression within five minutes.
- [ ] Three testers connect a real local model, hosted provider, or HTTP endpoint.
- [ ] No known silent-pass defect remains.
- [ ] No baseline overwrite/loss defect remains.
- [ ] README, examples, and CLI help match observed behavior.

## Launch Decision

Launch only when the engineering and packaging gates pass, and live/pilot evidence supports the claims made in README and release notes.
