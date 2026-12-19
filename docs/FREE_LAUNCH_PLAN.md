# Driftgate: Fully Free Launch Plan

Date: 2026-09-13. Release target: v0.2.0. Status: execution-ready plan, not a completed product release.

The free-launch policy still applies. Its original engineering sequence is historical; follow the [release-ready improvement plan](RELEASE_READY_IMPROVEMENT_PLAN.md) and [current evidence](releases/v0.2-evidence.md) for remaining work and sign-off.

This plan supersedes the earlier paid-pilot and subscription proposals. It governs launch positioning, onboarding, distribution, and adoption goals. Technical contracts remain in the [v0.2 implementation specification](V0.2_IMPLEMENTATION_PLAN.md), with the DG-11 demo addition below. [Market research](MARKET_RESEARCH.md) provides competitive context.

## 1. Launch Decision

Launch a free, MIT-licensed CLI that lets developers check expected AI behavior and compare releases. All assertions, local execution, baseline comparison, provider adapters, and report formats ship in the same free binary. No account, email gate, credit card, trial expiry, paid feature tier, or license server.

Primary audience: developers maintaining a real AI-powered extraction or classification feature and small agencies maintaining those features for clients. A developer should be able to try the product immediately, then adopt it in an existing repository without changing frameworks.

Free is an access policy, not sufficient differentiation: Promptfoo already offers free local evaluations. Lead with a working example, installation simplicity, clear failures, and repo-owned results; avoid claims of unique capability or unmeasured speed superiority. [Promptfoo pricing](https://www.promptfoo.dev/pricing/)

The launch succeeds when users keep useful checks enabled. Downloads, stars, and social attention support discovery but are not evidence of retained use.

## 2. The Free Promise

| Included free | Practical boundary |
| --- | --- |
| All launch features and source | MIT license; no paid upgrade required to run CI, compare baselines, or export results |
| Recorded offline demo | No API calls, model installation, account, or network after downloading the executable; explicitly simulated outputs |
| Local Ollama integration | Local model/hardware supplied by user; model download, memory, electricity, and licensing requirements are external |
| Hosted model/application integration | Optional user-selected endpoint/key; provider/CI charges remain the user's responsibility |
| Local test execution | No commercial run quota; configurable request/concurrency ceilings are operational safeguards |
| Public documentation and support | Best-effort maintainer help, not unlimited private integration work or an SLA |

Public cost wording: **"Driftgate is free and open source. Try the recorded demo without an API key. Live tests run against your local model or your own API; external service charges may apply."**

The product does not provide free hosted inference or run everyone's tests on the maintainer's infrastructure. Do not make indefinite promises about all future services. Keep this release's useful capabilities fully available under MIT.

Ollama supports Windows, macOS, and Linux. The guide must explicitly select a locally installed model, not a cloud-tagged model, for the local route. Publish the model name, download size, and tested machine requirements only after validating the chosen launch example. [Ollama quickstart](https://docs.ollama.com/quickstart)

## 3. Positioning and First Use Case

Product description: **"Free, local regression checks for AI applications."**

Supporting copy: "Define expected outputs in YAML, compare a candidate with an approved baseline, and get a clear pass or failure in CI. One executable. No account."

Use a support-ticket routing example first: a known billing request should still route to billing after a prompt or model change. A valid-but-wrong routing label must fail the case's expected outcome. JSON validity alone is not enough to demonstrate value.

The next examples are extracting known fields from synthetic documents and testing a staging application's HTTP response. Expected values must be reviewed fixture values, not outputs automatically blessed as correct. Explain that test coverage is limited to authored expectations; do not imply these tests prove overall AI correctness, security, or compliance.

## 4. The First-User Journey

| Step | User action | Deliverable | Completion evidence |
| --- | --- | --- | --- |
| Discover | Open repository/release link | Clear description, supported OS downloads, short terminal recording, free-cost explanation | A new reader can describe what is being tested |
| Install | Download/extract the matching binary | Versioned archives and checksum instructions for PowerShell and POSIX shells | `driftgate version` works without Go/Node/Python |
| Understand | Run `driftgate demo` | Recorded good/bad outputs evaluated by the real engine | User sees the changed routing case and understands why it failed |
| Test own feature | Select local model or their own endpoint; initialize/edit suite | One real passing case and one intentional failing expectation | User correctly distinguishes a pass, assertion failure, and provider error |
| Keep using | Accept a passing live run; add comparison to CI | Reviewed baseline, useful report, meaningful nonzero exit on regression | Real repository gate runs again in a later week |
| Contribute | Submit feedback or a sanitized fixture | Issue/discussion/contribution instructions | Reproducible problem or reusable example, with consent |

No signup is needed at any step. Measure recorded-demo setup separately from model installation and downloads; do not market an unmeasured universal "30-second install." Initial usability targets: recorded demo understood within 5 minutes after download, and first real case within 15 minutes after external prerequisites are ready.

### Planned command sequence

These commands require the planned release; they are not all available in today's code. `YOUR_LOCAL_MODEL` is intentionally a user-supplied installed model, not a valid literal launch default.

```sh
driftgate version
driftgate demo
driftgate init --provider ollama --model YOUR_LOCAL_MODEL
driftgate validate .driftgate/suite.yaml
driftgate run .driftgate/suite.yaml --output artifacts/first.json
driftgate baseline accept artifacts/first.json --path .driftgate/baselines/main.json
driftgate run .driftgate/suite.yaml --compare .driftgate/baselines/main.json --output artifacts/next.json
```

The final README supplies tested OS-specific installation steps, explains how to edit the initial case, and provides separate local/API/HTTP paths. Do not make users inspect three long documents to get their first result.

## 5. Mandatory Product Scope

| Launch blocker | Why it matters | Engineering work |
| --- | --- | --- |
| Correct validation and configuration | Invalid/misspelled checks must never pass; requested timeout/base URL/concurrency must work | DG-01 |
| Explicit status and evidence | Show assertion failure, provider error, skipped case, and cancellation distinctly | DG-02, DG-06 |
| Six assertions | Contains, equality, regex, JSON validity, JSON Schema, finite expected outputs | DG-03 |
| Real targets | Existing Anthropic/Groq/Ollama plus compatible chat and HTTP application endpoint | DG-04 |
| Bounded execution | Repeats, request ceilings, cancellation, selective retries without hiding failures | DG-05 |
| Baseline approval/comparison | Stable IDs, compatible definitions, no silent overwrite or missing-case pass | DG-07 |
| Working examples and migration | Existing suites have a documented upgrade path | DG-08 |
| Portable artifacts and real CI checks | Versioned binaries, checksums, native test matrix, complete example workflows | DG-09 |
| Free-user feedback and bug fixing | Observe real onboarding and keep false-pass bugs out of the launch | DG-10 |
| No-key first experience | Clear recorded demo that exercises the same evaluation engine | DG-11 |

Defer hosted dashboards, accounts, billing, managed scheduling, automatic PR comments, Marketplace action, a new marketing website, package-manager taps, model matrices, LLM judges, agent trajectory replay, and CSV/JSONL datasets. These are not required to make the promised first workflow useful. Scheduled live checks can use the user's existing CI once documented; no Driftgate-hosted scheduler is promised.

If the full scope cannot be delivered, publish a clearly labeled preview with an honest supported-feature list. Do not remove reliability gates or announce a completed baseline workflow before it works.

## 6. DG-11: Recorded Demo Specification

Owner: Go engineer. Estimated effort: 2-3 focused engineering days including tests. Dependencies: DG-03, DG-06, DG-07; completion required before DG-09 release sign-off.

- Command: `driftgate demo`, with optional `--output-dir PATH`. Reject unrelated provider/model/key/compare flags. Do not load `.env`, inspect stored credentials, or construct a live provider.
- Embed three synthetic ticket cases and two sets of recorded response strings. All baseline cases pass. Candidate has exactly one wrong routing outcome; expected summary is baseline 3/3, candidate 2/3, one regression. Labels and assertions are embedded alongside the responses and visible in source.
- Use the production assertion compilation, evaluation, comparison, and report functions. No hard-coded pass/fail printing and no second fake evaluation implementation. Refactor shared runner/evaluation helpers only as needed.
- Every screen/artifact clearly labels the mode as `Recorded demo - no live model calls`. The lesson is how checks work, not evidence of any real model's accuracy.
- Return 0 only if all expected demo outcomes were observed; return 1 if the self-check outcomes differ, 2 for invalid options, 3 for internal/I/O failures, and 130 for cancellation. Explicitly explain that the deliberately regressed candidate would exit 1 in a normal live run. Demo success is not a production release verdict.
- Default: no filesystem writes, no network, no subprocesses, no model installation, no automatic switch to live inference. Package all inputs into the binary.
- Optional export creates exactly `demo-baseline.json`, `demo-candidate.json`, and `demo-summary.md` in the requested directory; refuse if any named file exists. Do not touch the current project's suite or accepted baseline. Use guarded/atomic file operations consistent with the technical specification.
- Serialized run records use `execution_mode: recorded_demo`. Public `baseline accept`, standalone `compare`, and `run --compare` reject these records with exit 2. Only the dedicated demo workflow uses them for its internal comparison; there is no public flag to bypass this guard.
- Regular run artifacts use `execution_mode: live`, including local Ollama and user HTTP endpoints. This field records the source mode; it is not cryptographic proof that a report is authentic.

Acceptance checks: run with an empty environment and unavailable network; verify zero transport invocations; verify no workspace changes by default; inject a wrong expected outcome and require nonzero exit; confirm export refusal leaves existing files unchanged; reject demo records as production baselines; confirm equivalent results on Windows/Linux/macOS; test that altered recorded output changes assertion outcomes. Include the demo in process-level E2E and release-binary smoke tests.

## 7. Launch Assets and Owners

All assets below are planned deliverables. This document does not claim they have been created, published, or tested.

| ID | Asset | Owner | Done when |
| --- | --- | --- | --- |
| LA-01 | Concise README with download/demo/real-run/CI paths | Founder + engineer | Five new testers follow it; claims match the release binary |
| LA-02 | Tagged release archives and checksums | Engineer | Fresh machine installs pass on every advertised OS/architecture; version matches tag |
| LA-03 | Three 10-case example suites | Engineer + founder | Routing, extraction, HTTP examples use synthetic fixtures; green and deliberate-failure paths are separate and documented |
| LA-04 | Complete GitHub Actions workflow | Engineer | Offline checks run without keys; authorized live run preserves failure exit and uploads reports; baseline read from trusted base revision |
| LA-05 | 60-90 second terminal recording with captions | Founder | Shows install/version, recorded demo label, one failure explanation, then a separately labeled real test; no keys or invented results |
| LA-06 | Release notes and migration page | Engineer | List supported features, changed exits, old-baseline migration, known limits, rollback version |
| LA-07 | Bug/feedback templates, CONTRIBUTING, support guidance | Founder + engineer | Ask version/OS/sanitized repro; never ask users to paste `.env`; identify a working private route for sensitive reports before advertising one |
| LA-08 | Launch announcement and short tutorial | Founder | Use the copy in section 10 only after validating it against shipped features |
| LA-09 | Aggregate launch scorecard | Founder | Definitions, denominators, weekly observations, source, and consent rules recorded; no hidden tracking |

GitHub Releases can distribute binaries with release notes. Use the repository as the launch destination; a separate website is not needed for this release. [GitHub Releases documentation](https://docs.github.com/en/repositories/releasing-projects-on-github/about-releases)

## 8. Build and Launch Schedule

One experienced Go engineer full time: 41-48 days from the existing backlog plus 2-3 days for DG-11 = 43-51 engineering days. Allow approximately 10-12 calendar weeks for review, pilot feedback, and packaging. This is a planning estimate, not a promise or a shortened estimate justified by the product being free. Founder work: 4-6 hours/week alongside engineering; if the same person does both roles, extend the calendar.

| Phase | Work | Exit condition |
| --- | --- | --- |
| Weeks 1-2 | DG-01/02; identify 10 relevant users; prepare README structure | Invalid suites cannot appear green; clear result contract; initial conversations scheduled |
| Weeks 3-4 | DG-03/04; collect synthetic or permissioned cases | Assertions and target fixtures work; example expectations reviewed |
| Weeks 5-6 | DG-05/06; invite free preview testers | Bounded execution and usable reports; known gaps labeled |
| Weeks 7-9 | DG-07/08/11; observe onboarding | Baseline workflow and recorded demo complete; major onboarding blockers resolved |
| Weeks 10-12 | DG-09/10; finish launch assets and free pilot checks | Release checklist passes; choose launch date based on evidence |

### Promotion calendar relative to an approved release date

| When | Activity | Purpose |
| --- | --- | --- |
| T-14 to T-7 days | Invite 5-10 relevant developers to a free release-candidate trial through existing relationships/permitted communities | Discover install failures and unclear value before broad promotion |
| T-7 to T-1 | Observe five clean onboarding sessions, complete native binary checks, finish video/FAQ, freeze feature additions | Release readiness |
| Day 0 | Publish verified tag/assets and release notes; share one factual announcement from the project owner's channel | One clear source of truth and working download |
| Days 1-3 | Respond to reports; patch blockers; publish the routing example walkthrough | Turn interest into a useful first test |
| Days 4-7 | Share in one relevant developer community where promotion is allowed; consider Show HN only if the substantial working release fits current rules | Reach users with the matching problem, without repetitive promotion |
| Days 8-14 | Publish HTTP/CI walkthrough; hold one optional free group onboarding session; check pilot retention | Help users move from demo to real repositories |
| Days 15-21 | Publish a contributor/user example with permission; address the most common adoption blocker | Evidence and repeatable documentation |
| Days 22-30 | Review retained usage and support load; publish factual progress; select next work from observed friction | Improve sustained use rather than adding generic features |

Prioritize GitHub and one relevant community, not a simultaneous launch on every platform. Do not scrape contact lists, mass-message strangers, or manufacture stars/upvotes. Posting/outreach are future founder actions, not authorized tool actions in this planning task. Check each community's current rules before sharing.

Show HN expects something people can try, discourages signup barriers, and disallows asking others to upvote. Ordinary version updates may not qualify; the owner should assess whether this release is a substantial enough project presentation. It is an optional channel, not a required launch milestone. [Show HN guidelines](https://news.ycombinator.com/showhn.html)

## 9. Adoption Measurement

No hidden CLI telemetry, mandatory registration, automatic artifact upload, or claim that download counts equal people. Use aggregate release-asset downloads for reach and a consenting pilot cohort for deeper behavior. Count real repositories once, excluding the project's own test repos.

| Metric | Definition and collection | Initial target |
| --- | --- | --- |
| Onboarding completion | Observed new testers completing and explaining recorded demo after download | At least 4/5 within 5 minutes |
| Real activation | Consenting external repositories running >=5 meaningful cases plus a deliberate failure; evidence via optional sanitized report or observed session | 5 by day 30 |
| CI adoption | Activated external repositories with an enabled baseline comparison job, verified with consent | 3 by day 30 |
| Four-week retention | Activated repositories with a meaningful run during days 22-28 after their own activation / cohort members old enough to observe | At least 3 of first 5 eligible repos |
| Acquisition signal | Aggregate non-maintainer-filterable release downloads, reported as downloads only; ask pilot users optionally where they found the project | Track weekly trend, no numerical popularity launch gate |
| Diagnostic usability | New tester correctly identifies assertion failure vs provider error from the report | 4/5 observed testers |
| Maintainer burden | Actual engineering/support hours per week spent on user issues | Aim <=4 support hours/week after initial launch support |

Targets are hypotheses selected for this launch, not benchmarks or growth forecasts. Report numerator and denominator, not just percentages. Day-30 review cannot give four-week retention for users who joined late; first complete retention review is day 60, restricted to mature cohorts. Demo runs do not count as real activation.

GitHub release assets expose `download_count`. Downloads include repeat installs/CI/bots and do not provide an active-user denominator. Do not calculate an installation-to-activation rate from unmatched download and consenting-pilot data. [GitHub release asset API](https://docs.github.com/en/rest/releases/assets)

Use an optional public discussion for sanitized successes and feedback; no email required to use the product. Keep a private, access-limited pilot note only with consent, record contact preference, and delete contact details when the pilot ends unless continued contact is agreed. Do not commit a user roster, private artifacts, or credentials to the repository.

### Decision rules

- Many downloads but fewer than five real activations: investigate demo-to-real transition and relevance before expanding reach.
- Real runs but few CI integrations: inspect workflow complexity, baseline setup, flakiness, and external inference expense.
- Good initial use but weak mature-cohort retention: interview departed users; do not infer that more features will fix it.
- Repeated false passes or damaged baselines: stop promoting that release, publish a clear advisory/known-issue note, and fix before resuming.
- At least three retained CI repositories with similar unmet needs: prioritize that shared need for the next free release.

## 10. Launch Copy

Drafts for the founder to use after the release criteria pass. No announcements have been sent.

### Short announcement

> Driftgate is a free, open-source CLI for testing expected AI outputs before a release.
>
> Write checks in YAML, compare a candidate with an approved baseline, and get a readable failure in CI. It runs as one executable with no account.
>
> Start with `driftgate demo`: a recorded example that needs no API key. Then connect a local model or your own application endpoint. External APIs may charge for live requests.
>
> The first examples cover ticket routing, structured extraction, and HTTP applications. I am looking for feedback from developers already shipping these features: what would stop you from keeping a check enabled in your repository?
>
> Download and quickstart: https://github.com/nobi004/driftgate

Validate every feature claim and the repository's public accessibility before publishing this draft. Include the actual versioned release link once it exists. Do not use invented user counts, testimonials, benchmark results, or urgency.

### Optional feedback invitation

> I am preparing a free CLI for AI regression checks and looking for a few developers to try it on a small real test suite. There is no account or payment. A short setup session is optional; a sanitized example and honest feedback would help. The recorded demo needs no key, while live API usage stays on your own provider account.

This invitation belongs in permitted channels or existing relevant conversations. It is not a template for automated bulk outreach.

### Demo recording sequence

1. State the failure being tested: a known billing ticket changes route after an update.
2. Show the shipped CLI version and `driftgate demo` with the recorded label visible.
3. Show baseline 3/3 and candidate 2/3; explain the changed expected route.
4. Show a separate, genuinely executed user-endpoint or local-model example and label it live. Record the actual outcome rather than editing a failure into a pass.
5. Show the CI report and the free/API-cost wording, then point to download/demo instructions.

## 11. Release Readiness Checklist

All boxes are intentionally unchecked until evidence exists. Founder owns launch sign-off; engineer supplies test evidence. Unchecked technical blockers mean release candidate/preview status, not launch-ready.

- [ ] DG-01 through DG-11 acceptance checks pass; no known silent-pass or baseline-loss defect remains.
- [ ] Unknown assertions, empty selections, and incompatible baselines fail before paid requests.
- [ ] Every advertised binary is installed and run on its claimed OS/architecture; no required runtime toolchain.
- [ ] Unit/integration/process E2E pass; Linux race test passes; required native/live provider checks are recorded.
- [ ] Recorded demo works without keys/network and cannot be accepted as a live production baseline.
- [ ] Five clean-user onboarding observations completed; at least four meet demo and diagnosis targets.
- [ ] Three external free pilot repositories run real checks, and two repeat a meaningful run at least seven days later. These are prelaunch evidence gates; day-30 targets remain higher.
- [ ] README, examples, CLI help, recorded video, and release notes match the actual binary.
- [ ] Optional hosted-model routes explain external charges; local route uses a verified local model.
- [ ] CI examples preserve failures, protect secrets, and compare against a trusted baseline.
- [ ] MIT license and no-account/no-paywall behavior are visible; no hidden network telemetry.
- [ ] Reports omit sensitive content by default; exported examples contain only synthetic data.
- [ ] Release archives, checksums, known issues, and previous-version rollback instructions exist.
- [ ] Bug report route works; maintainer has time reserved for the first 48 hours of feedback.

If a serious issue appears after publication, document the affected version, point users to a verified previous version or explicitly disable the affected workflow, stop recommending the broken artifact, and release a patch with a regression test. Do not silently replace a published version's binaries; use a new version and checksums.

## 12. Cost and Maintenance Boundaries

Free to users does not mean zero cost to maintain. Avoid managed inference, a hosted database, a paid advertising campaign, and recurring infrastructure the launch does not need. Use repository docs and release assets first; any CI/hosting/model expenditure must have an explicit maintainer budget. No purchases are made by this plan.

Engineering effort remains 43-51 days under the stated assumptions. Maintenance starts with a scheduled public issue review, reusable troubleshooting docs, and one optional group onboarding slot per week. Provide best-effort support without promising deadlines or unlimited custom work. Initial launch support can exceed the steady-state four-hour target; track it honestly.

At day 30 review reach, activation, repeat use, common bugs, and maintainer burden. At day 60 review mature-cohort retention and the next shared user need. Monetization is not a milestone in this launch plan. Continue making the product useful and free without assuming future donations or subscriptions will cover current obligations.

## 13. Immediate Next Work

Implement DG-01 first: strict configuration/validation, correct overrides, no empty green runs, and safe initialization. Prepare LA-01's README outline and collect five potential free-test users in parallel. Then follow the engineering dependencies, including DG-11 before packaging, and use this checklist to decide when to announce.

This planning change creates and aligns documents only. No product implementation, repository publication, outreach, paid infrastructure, or scheduled automation has been performed.
