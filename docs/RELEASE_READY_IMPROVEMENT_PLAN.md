# DriftGate Release-Ready Improvement Plan

Date: 2026-09-27
Target: v0.2 release candidate, then public stable release
Status: Release-hardening implementation completed locally where feasible; external release gates remain open. See [execution evidence and per-package progress](releases/v0.2-evidence.md). Acceptance checks below define completion, not automatic sign-off.

## 1. Release Goal

A developer can download DriftGate without installing Go, understand the offline demo, connect a supported endpoint, accept a baseline, and use CI to block a known regression. Failures must be understandable, and release claims must match evidence from the exact candidate commit and distributed binaries.

Keep the launch fully free: no account, paid CLI features, required artifact upload, or hosted inference supplied by DriftGate. Live provider, hardware, and CI costs remain the user's responsibility.

This plan follows the [competitive audit](COMPETITIVE_AUDIT_2026-09.md) and operationalizes the [release checklist](RELEASE_CHECKLIST.md). Earlier DG plans describe implementation history; this is the execution order for remaining release work. It does not claim that prior local tests establish current release readiness.

## 2. Scope and Release Stages

Launch scope: existing assertions, providers, runtime controls, baseline workflow, terminal/JSON/Markdown/JUnit reports, offline demo, and documented examples. Preserve existing suite/artifact compatibility unless a documented defect requires a migration.

| Stage | Required evidence | Allowed claims |
| --- | --- | --- |
| Internal candidate | RR-01 through RR-04 checks pass on the chosen commit; RR-05 documentation is reviewable | Ready for platform/provider verification, not public launch-ready |
| Public release candidate | RR-05 and RR-06 complete for advertised support; known limitations listed | Available for evaluation, with explicit candidate status |
| Stable free launch | RR-07 pilot thresholds and RR-08 sign-off complete; no unresolved blocking defect | Ready for the specific documented workflows and verified platforms |

Cross-compiling is not evidence that a binary runs on its target. A recorded demo is not a live model test. Unchecked evidence means unverified, not necessarily broken.

## 3. Ordered Work Packages

Estimates are preliminary focused engineering days for one maintainer, excluding external feedback, CI access, provider credentials, and significant defects found during verification. Re-estimate after RR-01. Founder and maintainer may be the same person, but their responsibilities remain explicit.

### RR-01: Freeze Scope and Establish Evidence

Priority: P0. Owner: maintainer. Estimate: 0.5-1 day. Dependencies: none.

- Inventory implemented commands, schemas, supported targets, tests, and public claims against the selected working tree.
- Establish a candidate commit and record local test/vet/build results; preserve unrelated work.
- Create a release evidence record containing candidate SHA, version, date, commands, runner OS/architecture, results, artifact checksums, and links to CI runs.
- Classify findings as blocking correctness, blocking installation, documentation, or deferred improvement.

Acceptance: every advertised capability has either evidence or an explicit pending check. No private keys, prompts, or customer responses enter the evidence record. Existing unverified checklist entries stay unchecked.

Primary files: README.md, docs/RELEASE_CHECKLIST.md, new docs/releases/v0.2-evidence.md.

### RR-02: Prove the Release Gate End to End

Priority: P0. Owner: maintainer. Estimate: 2-3 days. Dependencies: RR-01.

Add portable process-level tests using a local HTTP fixture and the compiled CLI. Use Go's standard test/HTTP facilities and existing helpers where possible. Each test must run in an isolated temporary directory and assert the process exit code and relevant artifact contents.

| Scenario | Required behavior |
| --- | --- |
| Valid suite and known-good endpoint | Exit 0; valid run JSON, Markdown, and JUnit; consistent case counts |
| Accept a passing live fixture run | Baseline created; subsequent identical candidate comparison passes |
| Deliberate assertion regression | Exit 1; failed case identified in comparison/report |
| Invalid YAML, unknown assertion, or empty selection | Exit 2; fixture receives zero requests |
| Incompatible baseline | Exit 2; no misleading pass; verify documented request timing for run --compare |
| Endpoint outage, timeout, or malformed response | Exit 3; classified as execution error rather than assertion failure |
| Recorded artifact used as production baseline | Rejected with the documented usage/artifact exit code |
| Existing baseline without force | Refused; original bytes unchanged |
| Changed prompt with unchanged contract | Change reported; outcome determined by actual checks |
| Repeat/pass-rate/regression policy | Boundary values tested; reports and exit codes agree |
| Cancellation | Work stops, no new requests scheduled; exit 130 where interrupt delivery is supported |

Review artifact loading and validation for malformed/trailing JSON, inconsistent counts, invalid policy values, and missing identities. Add regression tests for confirmed defects and fix those defects within the existing ownership boundaries. Do not label speculative concerns as reproduced bugs.

Keep baseline acceptance an explicit trusted action. A candidate PR must not silently replace the accepted baseline or weaken the comparison policy used by CI.

Acceptance: focused process tests plus go test ./..., go vet ./..., and Linux go test -race ./... pass on the candidate commit. Reports contain no default raw-response disclosure in synthetic secret-marker checks. No known silent-pass or baseline-loss defect remains.

Primary areas: cmd/, internal/baseline/, internal/result/, internal/report/, internal/provider/, process test harness.

### RR-03: Make Release Checks Repeatable

Priority: P0. Owner: maintainer. Estimate: 1 day. Dependencies: RR-02 harness.

- Extend CI to run the portable process tests on Linux, Windows, and macOS.
- Make scripts/release-check.ps1 use a fresh run directory or a clearly specified reuse policy. Today a second invocation can encounter the prior demo export before reaching the intended overwrite test.
- Verify exact expected exit codes rather than accepting any nonzero result as success for a negative test.
- Run the built binary for version/demo/validate checks; separate recorded demos from live fixture cases in logs.
- Preserve compact failure diagnostics and relevant synthetic test artifacts when CI fails.

Acceptance: two consecutive release-check invocations succeed without manual deletion. An intentionally broken assertion or incorrect exit code makes the check fail. CI does not suppress failing steps.

Primary files: scripts/release-check.ps1, .github/workflows/ci.yml.

### RR-04: Deliver Verified Release Archives

Priority: P0. Owner: maintainer. Estimate: 2-3 days. Dependencies: RR-02 and RR-03.

- Build the chosen tag/commit with version, commit, and build date embedded.
- Package Linux amd64/arm64, macOS amd64/arm64, and Windows amd64 only if execution evidence can be obtained for each advertised target. Explicitly defer unsupported/unverified targets instead of claiming full support.
- Smoke-test the exact packaged executable after extraction on its corresponding OS/architecture; use native or explicitly identified emulated execution and record which was used.
- Verify version, demo, offline validation, and the local HTTP fixture workflow without relying on a Go installation at runtime.
- Aggregate archives and SHA-256 checksums, verifying every archive has exactly one matching entry and no duplicate filenames.
- Extend release-build.yml beyond workflow-artifact upload to prepare a draft release with matching version, assets, release notes, and verification evidence. Grant write permissions only to the job that needs publication access.
- Prevent partial or failed verification from producing a published stable release. Do not overwrite published assets; fixes get a new version.

Acceptance: a clean-user installation from each advertised archive works, checksums match, embedded metadata matches the candidate, and all assets belong to the same commit. A draft is reviewable before public publication.

Primary files: .github/workflows/release-build.yml, cmd/version.go, README.md, docs/releases/.

### RR-05: Make Onboarding and CI Copyable

Priority: P0. Owner: maintainer. Estimate: 1-2 days. Dependencies: draft in parallel with RR-02; finalize after RR-04.

- Lead installation docs with versioned archive downloads and checksum verification, followed by the source-build option.
- Present one path: download, version, demo, validate, real run, baseline accept, candidate compare, CI.
- Provide a pinned-release CI recipe that preserves failure exit codes, uploads reports even when tests fail, and uses a reviewed baseline.
- Explain trusted versus untrusted PR execution. Do not expose provider secrets to untrusted fork code or automatically accept baselines from PR jobs.
- Reconcile README's opening status with its roadmap and mark older market/implementation findings as historical.
- State HTTP limitations, live API costs, report output policy, and the distinction between a recorded demo and live testing.
- Describe the earlier browser report as a test artifact, not a native product dashboard.
- Add a troubleshooting table for exit codes 1, 2, 3, and 130, with one actionable example each.

Acceptance: commands and configuration examples work using the release candidate; a reviewer can identify installation, first real run, and first CI gate without referring to historical plans. CI jobs do not compile from a moving latest branch as the recommended stable installation.

Primary files: README.md, docs/MIGRATION_V0.2.md, docs/examples/, new docs/CI_QUICKSTART.md.

### RR-06: Verify Advertised Providers and Platforms

Priority: P0. Owner: maintainer; founder supplies authorized accounts/testers where necessary. Estimate: 1-2 days plus access/wait time. Dependencies: RR-04 and RR-05.

- Record provider, model, endpoint category, candidate version/SHA, OS/architecture, date, sanitized command, expected result, and observed result.
- Test each advertised provider route with a passing case and a deliberate assertion failure. Keep the request count bounded and use synthetic inputs.
- Check fixture coverage for authentication failure, rate limiting, timeout, malformed payload, and missing usage; live fault injection is unnecessary where a fixture proves transport handling.
- Test the generic HTTP adapter against at least one real application endpoint. Label a local fixture as a fixture.
- If a provider or architecture cannot be tested, label it unverified/experimental or remove the stable-support claim before sign-off.

Acceptance: release notes and support matrix contain no unsupported verification claims. Credentials are supplied securely and never committed. No access, purchase, or inference spending is assumed by this planning document.

Primary file: docs/releases/v0.2-evidence.md, linked from docs/RELEASE_CHECKLIST.md.

### RR-07: Run Free Pilot Onboarding

Priority: P0 for stable launch. Owner: founder, with maintainer observing blockers. Estimate: 1-2 engineering days spread across at least 7 elapsed days. Dependencies: RR-05 and RR-06.

- Observe five new testers installing and running the recorded demo; at least four must explain the intentional regression within five minutes after installation.
- Have at least three external repositories run meaningful cases against their own endpoint/model. Include a deliberate failure and preserve a sanitized result with consent.
- Seek two of those repositories repeating a meaningful run at least seven days later, consistent with the existing free-launch plan.
- Measure endpoint-to-first-failure time; the improvement target is four of five observed testers within fifteen minutes after installation. Record failure reasons instead of hiding unsuccessful attempts.
- Fix recurring installation, configuration, and diagnosis blockers. Retest affected workflows against a new candidate when behavior changes.

Acceptance: observed counts and dates are recorded; demo runs do not count as real activation. Serious usability blockers are fixed or the launch remains a release candidate. Do not collect or commit private user rosters or confidential artifacts.

### RR-08: Final Review, Publication, and Recovery

Priority: P0. Owner: founder signs off; maintainer assembles evidence. Estimate: 0.5-1 day. Dependencies: RR-01 through RR-07.

- Freeze the final candidate SHA and rerun checks invalidated by subsequent changes. Keep unchanged evidence only when its applicability to the final candidate is explicit.
- Finish release notes covering supported targets/providers, installation, compatibility, known limitations, and verification status.
- Review draft release assets against the manifest and complete the linked release checklist with evidence, not memory.
- Publish only after the owner explicitly approves the concrete release. This plan does not authorize publication or announcements.
- For a post-release blocker, document affected versions and recommend a verified earlier version, or explicitly disable the affected workflow if none exists. Publish a new patch version instead of replacing assets.
- Reserve maintainer time for the first 48 hours of reports; establish an issue-triage routine without promising an unsupported SLA.

Acceptance: no unresolved release blocker, final checklist links resolve, release assets match the signed-off commit, and the recovery instructions are actionable.

## 4. Improvements After the Release Boundary

These are useful next-version candidates. Promote one into the launch scope only when a documented pilot blocker justifies the delay and its new acceptance checks are complete.

| Improvement | Trigger | Implementation boundary and acceptance |
| --- | --- | --- |
| HTTP object/array response support | Target users cannot test their real extraction endpoints without custom wrappers | Add an explicit response mode; preserve default string behavior; deterministic JSON serialization; tests for strings, objects, arrays, null, invalid pointers, malformed JSON, and schema assertions |
| Native offline HTML report | Reviewers cannot diagnose failures from Markdown/JUnit, or agencies need portable handover | Generate from actual artifacts, escape all untrusted content, no external scripts or automatic network calls, omit raw output by default, verify desktop/mobile display |
| CSV/JSONL datasets | Manual YAML authoring repeatedly blocks meaningful case coverage | Stable IDs, row-level errors, explicit mapping, bounded file processing, equivalent outcomes to YAML |
| Latency/token policy gates | Retained users need performance/usage release thresholds | Specify aggregation, sample adequacy, and unknown-usage semantics; distinguish diagnostics from enforced policy |
| Dedicated setup action | Existing pinned installation recipe remains a repeated CI barrier | Verified downloads/checksums, version pinning, platform coverage, transparent failure behavior |

Defer accounts, billing, hosted dashboards, broad tracing, and model-based judges. They are not needed to satisfy this release goal.

## 5. Timeline and Dependencies

The current planning allowance is approximately 10-17 focused engineering days. With external platform/provider checks and a minimum seven-day repeat-use pilot, allow roughly 3-5 calendar weeks if access and testers are available. This is a planning range, not a committed launch date.

1. Week 1: RR-01, RR-02, RR-03; draft RR-05.
2. Week 2: RR-04, finalize RR-05, begin RR-06.
3. Weeks 3-4: RR-07 and fixes; reverify changed candidates.
4. Weeks 4-5 if needed: finish external evidence and RR-08.

Critical path: trustworthy CLI behavior -> repeatable CI -> exact release assets -> real-user verification -> sign-off. Documentation and pilot recruitment can proceed in parallel; publishing cannot precede the evidence gates.

## 6. Release Decision Rules

Block release for silent success on invalid/failed checks, baseline corruption or unintended replacement, default sensitive-output exposure, broken advertised installation, incorrect failure exit codes, or unverified claims presented as verified support.

Do not block a narrow release merely because it lacks a hosted dashboard, semantic scoring, extra providers, or a large user count. Keep limitations explicit and restrict support claims to what was tested.

The stable launch threshold is completion of the applicable technical and pilot gates, not completion of every idea in the competitive audit. After launch, evaluate retained external CI use before expanding scope.

## 7. Immediate Next Task

Implement RR-01 and RR-02 first: establish the release evidence record, exercise the compiled CLI against controlled endpoint scenarios, and fix any confirmed release-blocking defects. Then make that same harness the basis for CI and archive verification.
