# Driftgate: Market Assessment and Product Direction

Research date: 2026-09-13. Proposed release: v0.2.0.

Historical assessment: implementation gaps below describe the project at that date. Use the [September 27 competitive audit](COMPETITIVE_AUDIT_2026-09.md) for updated market analysis and [release evidence](releases/v0.2-evidence.md) for current implementation/verification status.

Companion: [implementation specification](V0.2_IMPLEMENTATION_PLAN.md).

Updated decision: launch a completely free, MIT-licensed product to attract and retain users. The [free launch plan](FREE_LAUNCH_PLAN.md) governs launch scope, distribution, and success criteria. Earlier paid-pilot/subscription suggestions are superseded; competitor prices below remain market context.

## 1. Decision

Build Driftgate into a dependable, local CLI for regression checks on AI application releases. Start with structured extraction and classification services whose outputs have clear contracts. The buyer should be able to answer: "Can I merge this prompt, model, or application change without breaking the behaviors my customers depend on?"

Keep all launch features free and open source. Prioritize trustworthy results, application endpoint testing, reviewed baselines, useful CI artifacts, and a recorded demo requiring no API key. A hosted dashboard, tracing platform, autonomous agents, and monetization are outside this launch.

Suggested positioning: **Driftgate checks AI output contracts in CI, using one binary and baselines stored in your repository.**

This is a proposed focus, not a claim of unique functionality or validated product-market fit. Competitors already support release evaluations. The opportunity to test is whether a smaller installation and workflow meaningfully reduce adoption and maintenance effort for a specific group of teams.

## 2. Evidence and Limits

This assessment combines inspection of the local source with current public product documentation and pricing. It includes five commercial/open-source alternatives and the substitute of maintaining custom scripts. Vendor documentation establishes advertised capabilities, not independent performance or customer satisfaction.

No customer interviews, verified active-user counts, revenue, retention, market-size dataset, or controlled competitor benchmark were available. Pricing, effort, conversion targets, and product priorities below are explicitly estimates or hypotheses. No interviews, outreach, purchases, publishing, or competitor trials were performed.

The earlier live project check demonstrated that a small Groq suite can run. That is useful evidence for the basic workflow; it does not establish release-gate reliability, support across every provider, or commercial demand. This planning task does not rerun paid inference or implement application changes.

## 3. Competitive Landscape

Prices are public USD list prices observed on the research date. Included usage, inference charges, retention, and billing units differ; these are positioning anchors, not equal-workload cost comparisons.

| Alternative | Verified offering | Public entry pricing | Implication for Driftgate |
| --- | --- | --- | --- |
| Promptfoo | Local/self-hosted evaluations, provider integrations, custom app integration; CI documentation includes gates and JSON/JUnit/HTML artifacts | Community evaluations free; Enterprise custom | Closest direct competitor. YAML, local execution, assertions, and CI are established features, not differentiation. Compete on demonstrably simpler operation for a narrow workflow. [Pricing](https://www.promptfoo.dev/pricing/), [CI documentation](https://www.promptfoo.dev/docs/integrations/ci-cd/) |
| DeepEval / Confident AI | Python evaluation framework supports application and component evaluations in CI; Confident AI adds cloud reports and collaboration | Cloud Free: 1 project, 2 seats, 5 runs/week; Starter $200/month | Attractive to Python teams needing richer metrics. Cloud plan limits must not be represented as limits on the open-source framework. [Evaluation docs](https://deepeval.com/docs/evaluation-introduction), [pricing](https://www.confident-ai.com/pricing) |
| Braintrust | Evaluation/observability platform with experiment baselines and programmatic comparison | Starter $0 plus usage; Pro $249/month plus usage | Compete for teams who only need a repo-owned gate, not teams already benefiting from the full platform. [Pricing](https://www.braintrust.dev/pricing), [experiment comparison](https://www.braintrust.dev/docs/evaluate/compare-experiments) |
| Langfuse | Observability, prompt management, online/offline evaluation, experiment comparison | Hobby free; Core $29/month plus usage; Pro $199/month plus usage | Low entry pricing weakens a generic "cheaper eval platform" pitch. Complement existing observability instead of duplicating it. [Pricing](https://langfuse.com/pricing), [evaluation](https://langfuse.com/docs/evaluation/overview) |
| LangSmith | Tracing, online/offline evaluation, datasets, and broader agent development services | Developer $0 for 1 seat plus usage; Plus $39/seat/month plus usage | Framework/application teams have an established integrated option. Driftgate must show workflow value without promising feature parity. [Pricing and features](https://www.langchain.com/pricing) |
| Internal scripts/manual checks | A team can write API calls and assertions within its existing tests | Engineering time and model calls; no separate vendor bill | Likely the first substitute to displace. Measure setup and maintenance time, failure diagnosis, and reuse across repositories. This is analyst reasoning, not measured adoption data. |

### What the evidence supports

CI evaluation, baselines, and machine-readable output are already part of the competitive standard. Promptfoo documents Node.js as a prerequisite for its CLI CI workflow, while Driftgate can distribute a compiled Go executable. That creates a packaging difference worth testing, but does not prove faster evaluations or lower total costs. [Promptfoo CI prerequisites](https://www.promptfoo.dev/docs/integrations/ci-cd/)

Baseline comparisons should preserve test identity and evaluator definitions. Langfuse's guidance also warns that missing cases are not passes and aggregate scores can hide individual regressions. Driftgate needs these properties before relying on the word "gate." [Comparison guidance](https://langfuse.com/docs/evaluation/experiments/compare-experiments)

Free alternatives make charging for basic assertions or a local test runner difficult. Paid collaboration/support offerings across the market suggest a possible later business, but competitors' pricing does not establish willingness to pay for Driftgate.

## 4. First Customer

All segment sizes and characteristics here define recruitment criteria, not measured market shares.

| Segment | Problem and purchase trigger | Fit for v0.2 | Priority |
| --- | --- | --- | --- |
| Small SaaS teams with 2-20 engineers shipping JSON extraction/classification | A prompt/model release broke a schema or label; team wants PR checks | Strong: deterministic output contracts map to concrete failures | First |
| Agencies delivering AI integrations to several clients | Repeated acceptance checks and handover reports | Strong: reusable YAML, endpoint tests, portable artifacts | Second |
| Platform teams with constrained CI environments | Packaging, data movement, and maintenance requirements | Potentially strong; slower evaluation/procurement | Design partners |
| RAG/chat teams seeking factuality and answer-quality scoring | Need contextual and human/model-graded evaluation | Partial: final output contracts only | Later |
| Enterprises buying red teaming, governance, or agent observability | Need broad security, audit, and deployment capabilities | Poor fit for current resources | Exclude initially |

User/champion: backend or AI application engineer. Initial budget owner: engineering lead, CTO, or agency owner. Desired activation: run a real customer-relevant suite and deliberately block one bad candidate in CI. Downloads and stars are discovery signals, not activation.

First supported business example: classify a support ticket into a finite routing label and emit valid JSON. A changed prompt that invents a label or drops a required field must fail. Passing that check does not establish semantic correctness for all tickets.

### Jobs to be done

1. Before merging a prompt change, compare the candidate with an explicitly approved run using the same assertions.
2. Before changing model providers, test the application's final endpoint and inspect which known cases deteriorated.
3. When CI fails, distinguish a broken output contract from an API outage or invalid suite within the report.
4. Hand a client or reviewer a readable result and machine-readable evidence without needing a new account.

## 5. Current Product Versus Required Trust

These are source-review findings, not newly executed reproduction tests. Paths and line numbers refer to the workspace inspected on the research date.

| Finding | Evidence | Business consequence | Release response |
| --- | --- | --- | --- |
| Only `contains` executes; unknown assertion types are ignored | `internal/runner/runner.go:128` | A misspelled/unsupported check can report success | P0: validate all checks before requests; never silently pass |
| Baselines are written/loaded, but no comparison is executed | `internal/runner/runner.go:181`, `:195`; README claims comparison at `README.md:566` | Central product promise is incomplete | P0: explicit comparison and baseline approval workflow |
| CLI constructs fixed 30s timeout; ignores suite concurrency and does not forward base URL | `cmd/run.go:63`, `:75`; `cmd/root.go:24` | Documented controls cannot be trusted | P0: one resolver and precedence contract |
| Suite is parsed twice, with credential/model checks before runner overrides | `cmd/run.go:25`; `internal/runner/runner.go:61`; `internal/config/config.go:119` | Switching provider/model can validate the wrong settings | P0: resolve once, validate effective target |
| Skipped/no-match tests can leave an empty successful run | `internal/runner/runner.go:79`; `cmd/run.go:110` | CI can appear green without executing any checks | P0: explicit skipped state and empty-selection error |
| Responses, usage, and per-assertion outcomes are discarded from saved TestResult | `internal/runner/runner.go:147` | Slow diagnosis and weak historical evidence | P0: versioned artifacts and controlled output retention |
| `init` overwrites the existing suite | `cmd/init.go:39` | User can lose authored tests | P0: refuse overwrite without explicit force |
| Ollama token field names differ from documented API fields | `internal/provider/ollama.go:72` | Reported usage would be unreliable | Correct `prompt_eval_count` / `eval_count`; fixture coverage. [Ollama API](https://docs.ollama.com/api/generate) |
| Existing runner tests cover helpers/baseline persistence, not execution behavior; provider HTTP tests absent | `internal/runner/runner_test.go`, provider directory | Passing existing tests leaves main workflow risks untested | P0: offline end-to-end and transport fault tests |
| Docs still contain old Go CI examples, fixed free-tier claim, and broad safety/correctness claims | `README.md:422`, `:465`, `:477`; `cmd/root.go:10` | First-run failures and overselling undermine adoption | Audit docs against released behavior; remove unsupported guarantees |

Keep the existing Go CLI, YAML suites, tags, templates, provider adapters, and worker-pool structure where useful. The product needs stronger contracts and verification, not a rewrite into a web platform.

## 6. Prioritization

This ranking uses severity, first-user value, and implementation dependency. It is not a numerical RICE score: reach and customer impact have not been measured.

| Capability | Priority | Reason |
| --- | --- | --- |
| Strict validation, correct configuration, safe initialization | P0, first | Removes false confidence and prevents loss of user work |
| JSON/enum/equality/regex assertions | P0 | Makes extraction and classification use cases useful |
| Structured result artifacts and actionable CI output | P0 | Shortens diagnosis and enables comparison |
| Explicit baseline approval, matching, and regression policy | P0 | Completes core product promise |
| Generic application HTTP endpoint and compatible chat endpoint | P0 | Tests the deployed application behavior; broadens adoption |
| Bounded retries, repeats, cancellation, request ceiling | P0 | Makes CI failures and inference consumption predictable |
| Versioned binaries, checksums, working CI examples | P0 | Makes single-binary positioning real |
| CSV/JSONL datasets, model matrices, estimated dollar cost | v0.3 candidates | Useful after teams adopt the core workflow |
| LLM judges, semantic similarity, RAG/trajectory metrics | Later | Requires calibration, added cost, and a broader product promise |
| Cloud dashboard, accounts, billing, tracing, MCP server | Excluded from v0.2 | Large support surface without validated need |

## 7. Free Launch Model

For v0.2, retain the MIT core with unrestricted local execution, CI reporting, and baseline comparison. Users pay their model/endpoint provider directly. Do not meter assertions, hide useful reports, or require a Driftgate account.

The launch objective is repeated use in real repositories. No paid onboarding, subscriptions, credit card requirement, premium assertions, run quotas imposed for commercial reasons, or gated reports. Operational request/concurrency limits remain configurable safeguards, not paid upgrades.

Provide a fully offline recorded demo, an optional local-model route, and an optional bring-your-own-API route. Driftgate charges nothing; users' hardware, hosted model APIs, and CI services can have independent costs. Do not advertise free unlimited hosted inference.

Maintain sustainability through a small local product, reusable documentation, public support, bounded optional onboarding sessions, and no managed inference service. Track maintainer hours and infrastructure expenses. Revenue is not a launch gate, and a donation or future commercial plan is not assumed to fund delivery.

Do not publish a large TAM based on generic AI-market reports. A better initial reachable-market experiment is a manually qualified list of 100 teams meeting the criteria above, followed by a measured recruitment funnel. This is a research sample, not an estimate of total demand.

## 8. Validation and Distribution

The following is a plan for future work; no outreach has been sent.

| Stage | Activity | Proposed success signal | Decision if missed |
| --- | --- | --- | --- |
| Discovery, first 2 weeks | Interview 10 qualified teams; ask for the last actual regression, existing checks, and recovery time | At least 6 describe a recent relevant incident; 4 offer a real test fixture or workflow | Narrow/revise segment before adding features |
| Usability, weeks 3-6 | Observe 5 teams running 10 real cases and inserting a known defect; compare setup with their current method | 4/5 create a meaningful failed check in 15 minutes after prerequisites; median setup overhead under 5 minutes | Fix onboarding and reporting before promoting |
| Pilot, weeks 7-10 | Run the candidate in 5 repositories for 2 weeks; include successful and deliberately broken PRs | At least 3 retain an enabled CI gate and can interpret failures without maintainer help | Investigate false failures, cost, or weak need |
| Retention, next 30 days | Follow activated teams with consent; count weekly runs and gate removal | At least 60% of activated pilot teams still use it in week 4 | Do not treat install growth as adoption |
| Free adoption test | Offer free, optional onboarding to qualified early users | 5 real repositories activate and 3 keep using the gate after 2 weeks | Fix friction/use-case fit before increasing promotion |

These are decision thresholds chosen for this project, not industry benchmarks. A five-team pilot is directional and should not be presented as statistically representative.

Interview prompts: What broke most recently? How did you find it? Show the existing check. Who decides whether a release ships? What happens when that check flakes? Which data may be retained? Which endpoint/authentication must work? What would cause you to remove Driftgate after a week? Ask for actual behavior before feature preferences or price opinions.

Distribution order: tested release binaries and precise README; three domain examples; complete GitHub Actions workflow; a short known-regression demo; technical walkthroughs in relevant Go/backend/AI communities; agency design partners. Publish only supported claims. Use opt-in pilot logs and interviews for measurement; do not add hidden CLI telemetry.

### Pilot metrics

- Activation rate = teams completing a real suite plus an intentional CI failure / teams attempting setup.
- Four-week retention = activated teams still running an enabled gate in week 4 / activated teams observed for 4 weeks.
- Diagnosis time = time from opening a failed report to correctly identifying contract failure, invalid config, or infrastructure error.
- No-change failure rate = policy failures across repeated runs of the same fixture/config; separate true model variation from runner defects.
- Maintainer cost = onboarding and support hours per active team per month.
- Customer outcome = concrete escaped regressions caught before release, supported by the relevant PR/test case.

## 9. Strategic Risks and Responses

| Risk | Response |
| --- | --- |
| Promptfoo/custom scripts already solve the problem well enough | Run a fair side-by-side onboarding and maintenance trial; abandon generic breadth as the selling point |
| A single binary is easy for competitors to replicate | Build useful domain fixtures, dependable compatibility, strong docs, and a reputation for reliable results; no moat is established yet |
| Content checks overstate AI correctness | Call them output contracts; explicitly document unsupported semantic, security, and compliance guarantees |
| Nondeterministic model behavior makes users disable gates | Preserve every sample, expose observed instability, and never rerun a failed assertion until it passes |
| Endpoint tests accidentally perform actions | Use sandbox/test tenants and fixtures; HTTP retries are off by default; do not imply a general agent replay engine |
| Prompt/output artifacts disclose confidential content | Metadata-only default, explicit local content capture, no automatic uploads; see implementation contract |
| Scope becomes a small copy of five large platforms | Protect v0.2 scope; require pilot evidence for v0.3 expansion |
| Inference quotas/deprecations break onboarding | Explicit selected models, bounded requests, actionable provider errors, periodic maintained examples |

## 10. Release Investment

Planning assumption: one experienced Go engineer full time, founder/product work around 4-6 hours/week, and scheduled free pilot feedback. The original backlog totals 41-48 engineering days; the free recorded demo adds 2-3 days, for 43-51 days. Plan approximately 10-12 calendar weeks with feedback and release coordination. This is an estimate, not a delivery commitment; two engineers will not halve dependency-heavy work.

At an illustrative $40-$75/hour and eight hours/day, direct engineering labor would be $13,760-$30,600. Substitute the actual team rate. The product being free does not remove development effort. Pilot inference spending and product/support time are additional; establish an explicit provider spend cap for live checks.

Publish an alpha after strict validation, assertions, and result reporting work; publish the full v0.2 release only after the baseline and CI release gates in the companion specification pass. If time is constrained, delay the release date or call the smaller artifact an alpha. Do not label missing baseline comparison as a completed v0.2.

## 11. Decision Record

Adopt the local CI release-check focus with a completely free launch. Start implementation with DG-01, include DG-11 for the recorded demo, and follow the free launch plan's release gates. Run user discovery alongside engineering and revisit the target segment after 10 interviews. Judge progress by real activation and retention rather than payment or stars. Reserve cloud and richer semantic evaluation for evidence-backed follow-up releases.

Sources are linked beside the claims they support. Public prices and product capabilities should be rechecked before external sales material is published.
