# Driftgate v0.2 Release Checklist

Use this checklist before publishing a public release.

Follow the [release-ready improvement plan](RELEASE_READY_IMPROVEMENT_PLAN.md) for work order, owners, acceptance criteria, and candidate versus stable-launch gates. Record evidence against the exact candidate commit and distributed binaries; do not check items based only on a plan or a prior development run.

## Local Engineering Gate

Current local results are in [v0.2 evidence](releases/v0.2-evidence.md). Checkboxes below deliberately remain final-publication gates: the verified Windows development archive comes from an uncommitted worktree, not yet a frozen public release commit.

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

## Live Provider Verification

Record only provider/model combinations that were actually tested.

| Provider | Model | Date | Command | Result | Notes |
| --- | --- | --- | --- | --- | --- |
| groq |  |  |  |  |  |
| anthropic |  |  |  |  |  |
| ollama |  |  |  |  |  |
| openai-compatible |  |  |  |  |  |

## Pilot Feedback Gate

- [ ] Five testers run `driftgate demo`.
- [ ] At least four can explain the intentional regression within five minutes.
- [ ] Three testers connect a real local model, hosted provider, or HTTP endpoint.
- [ ] No known silent-pass defect remains.
- [ ] No baseline overwrite/loss defect remains.
- [ ] README, examples, and CLI help match observed behavior.

## Launch Decision

Launch only when the engineering and packaging gates pass, and live/pilot evidence supports the claims made in README and release notes.
