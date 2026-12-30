# Driftgate Release Checklist

Use this checklist before publishing a public release.

Follow the [release-ready improvement plan](RELEASE_READY_IMPROVEMENT_PLAN.md) for work order, owners, acceptance criteria, and candidate versus stable-launch gates. Record evidence against the exact candidate commit and distributed binaries; do not check items based only on a plan or a prior development run.

This is a template: the boxes stay empty here. For each version, tick a box only for the
exact tagged commit and record the proof in a new evidence file. A published version
cannot be changed, so its record is added to `main` after the release.
Earlier records: [v0.4.0](releases/v0.4.0-evidence.md), [v0.4.0-rc.1](releases/v0.4-evidence.md),
[v0.3.0](releases/v0.3-evidence.md), [v0.2.0](releases/v0.2-evidence.md).

To build a candidate, or to run one failed target again, see
[Releasing](RELEASING.md).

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
- [ ] macOS arm64 binary built and smoke-tested. A candidate only builds it and says so in its notes.
- [ ] Windows amd64 binary built and smoke-tested.
- [ ] SHA-256 checksums generated.
- [ ] Every archive has a build record that `action/verify.sh` accepts for the tag.
- [ ] The **Known vulnerabilities** CI job passes.
- [ ] `driftgate version` prints version, commit, and build date.
- [ ] README install instructions match the release artifacts.
- [ ] Every archive contains `LICENSE` and `THIRD_PARTY_NOTICES.txt`.
- [ ] `CHANGELOG.md` and the supported versions in `SECURITY.md` are up to date.
- [ ] The README Action example and the [CI quickstart](CI_QUICKSTART.md) run with the published version.

## Live Provider Verification

Record only provider/model combinations that were actually tested. Run them with the
[Live checks workflow](RELEASING.md#check-real-models).

| Provider | Model | Date | Command | Result | Notes |
| --- | --- | --- | --- | --- | --- |
| groq | `openai/gpt-oss-20b` | 2026-12-29 | [Live checks](https://github.com/Nobi004/driftgate/actions/runs/52496157677) | **Pass**, 2/2 | Plain and structured answers, commit `1f52c5d` |
| anthropic | | | | **Unverified** | No key available. v0.4.0 is released without this check, and its notes say so. |
| openai-compatible | `openai/gpt-oss-20b` at `api.groq.com/openai/v1` | 2026-12-29 | [Live checks](https://github.com/Nobi004/driftgate/actions/runs/52520648349) | **Pass**, 2/2 | Plain and structured answers, commit `f00b76f`. No other endpoint was checked. |
| ollama | `llama3.2` | 2026-12-29 | [Live checks](https://github.com/Nobi004/driftgate/actions/runs/52496162635) | **Pass**, 2/2 | Plain and structured answers, Ollama 0.40.26, commit `1f52c5d` |
| http | local application in front of `llama3.2` | 2026-12-29 | [Live checks](https://github.com/Nobi004/driftgate/actions/runs/52496162635) | **Pass**, 1/1 | Plain answer, commit `1f52c5d` |

Tests against local fixtures do not count as live checks. Results for v0.3.0 are in
[its evidence](releases/v0.3-evidence.md#live-provider-verification).

## Pilot Feedback Gate

Required for v1.0. Pilots use a published v0.x version, so the first three boxes do not
hold back v0.4.0. The last three apply to every release.

- [ ] Five testers run `driftgate demo`.
- [ ] At least four can explain the intentional regression within five minutes.
- [ ] Three testers connect a real local model, hosted provider, or HTTP endpoint.
- [ ] No known silent-pass defect remains.
- [ ] No baseline overwrite/loss defect remains.
- [ ] README, examples, and CLI help match observed behavior.

## Launch Decision

Launch only when the engineering and packaging gates pass, and live/pilot evidence supports the claims made in README and release notes.
