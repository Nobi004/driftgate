# Driftgate

Driftgate is a free, open-source CLI for checking expected AI outputs before a release.

It reads YAML suites, sends prompts to a supported model provider, runs assertions against the responses, and prints clear pass/fail output for local development or CI.

[![Go](https://img.shields.io/badge/Go-1.26+-00ADD8?style=flat&logo=go&logoColor=white)](https://golang.org)
[![License](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

> **Pull requests from forks:** GitHub does not give them your secrets, so a gate
> that calls a hosted model cannot run on them. See
> [forks](#pull-requests-from-forks).

This project is not related to the AI governance product at driftgate.ai.

## Current Status

| Version | Status |
| --- | --- |
| v0.4.0 | Latest release; this README describes it |
| v0.2.0 | Earlier release; no more fixes |

Versions that end in `-rc.N` were candidates for testing. Use v0.4.0 instead.

See the [v0.4.0 release notes](docs/releases/v0.4-release-notes.md) for what changes, and the [changelog](CHANGELOG.md) for all versions.

Implemented now:

- `driftgate init` scaffolds a versioned suite and refuses to overwrite existing suites unless `--force` is used.
- `driftgate validate` validates suites locally without API keys or network requests.
- `driftgate run` uses the same resolved suite configuration as validation.
- `driftgate run --output PATH` writes a versioned JSON run artifact.
- `driftgate run --output -` writes JSON to stdout and diagnostics to stderr.
- Legacy suites without `version` still work, with a migration warning.
- Supported live providers: `groq`, `ollama`, generic `http`, `anthropic`, and `openai-compatible`. `anthropic` is **unverified**: it has not passed a check with a real model yet. `openai-compatible` was checked with Groq's endpoint only.
- Supported assertions: `contains`, `equals`, `regex`, `is_json`, `json_schema`, and `one_of`.
- Runtime controls now include `--timeout`, `--concurrency`, `--repeat`, `--max-requests`, and `retry.max_retries`.
- Result cases now distinguish assertion failures from provider/runtime errors.
- A provider failure records its HTTP status code and a failure class, and only a rate limit, a server error or a network error is retried.
- `temperature` is sent only when the suite sets it, because some current models reject it. Set `request.temperature: 0` for steadier output on models that accept it.
- Validation rejects an unknown field in every block, including `http`, `retry` and `policy`, and rejects an optional assertion field the assertion type does not support.
- A provider credential is only sent over HTTPS, and only to the provider's own host unless the endpoint comes from a command line flag or an action input.
- A suite may only read a `DRIFTGATE_` variable, or a variable named with `--allow-header-env`, into an outbound request header. `DRIFTGATE_API_KEY` must always be named.
- JSON artifacts include schema/hash versions, target hashes, verdict reasons, summary counts, latency diagnostics, and nullable token usage.
- `driftgate run --markdown PATH` and `--junit PATH` export human and CI reports.
- `driftgate baseline accept` promotes a passing live run to an accepted baseline.
- `driftgate compare` and `driftgate run --compare` gate candidate runs against accepted baselines.
- `driftgate demo` runs a recorded, offline no-key demonstration.
- A first-party composite GitHub Action (`action.yml`) installs a pinned, checksum-verified release, runs the gate, uploads reports, and comments the verdict on the pull request.
- Artifact schemas are checked in under `docs/schemas/`.

Known limitations of the current build:

- The `request` block lets a suite reproduce the request your application actually sends: `system_prompt`, `temperature`, `max_tokens`, `max_completion_tokens`, `seed`, `json_mode`, and `response_schema`. Each provider honours what it supports: Anthropic sends `system` and constrains JSON output through structured outputs, which need `additionalProperties: false` on every object in the schema; `max_completion_tokens` is for Groq and OpenAI-compatible providers; Groq and OpenAI-compatible providers send `response_format`; Ollama uses `format` and `num_predict`.
- The `http` provider accepts a `response_pointer` that selects a string, object, array, number, boolean, or null. A selected string is used as-is; any other value is serialised as canonical JSON with sorted object keys, so a `json_schema` assertion can validate it directly.
- Cases live in YAML only. There is no CSV or JSONL dataset import.
- There is no native HTML report. For CI, use the first-party GitHub Action described below or the CI recipe in [docs/CI_QUICKSTART.md](docs/CI_QUICKSTART.md).
- Evaluation is limited to deterministic output contracts. There is no semantic scoring, LLM judge, or RAG metric.

Not shipped yet:

- A live check of Claude. Groq, Ollama, an HTTP application and the `openai-compatible` provider with Groq's endpoint passed on 2026-12-29. See the [live check results](docs/RELEASE_CHECKLIST.md#live-provider-verification).
- External pilot evidence. No third-party repository has yet run a sustained release gate.

## Install

### Release Archives

Download a versioned archive from [GitHub Releases](https://github.com/Nobi004/driftgate/releases). The latest release is **v0.4.0**, with archives for Linux and macOS (amd64 and arm64) and Windows (amd64). Each one was tested on its own platform before the release.

Archives contain `driftgate` (`driftgate.exe` on Windows), `LICENSE` and `THIRD_PARTY_NOTICES.txt`; no Go runtime is required. Download the matching `SHA256SUMS` from the same release. On Linux, use `sha256sum --ignore-missing -c SHA256SUMS`; on macOS compare `shasum -a 256 ARCHIVE` with its entry; on Windows compare `Get-FileHash ARCHIVE -Algorithm SHA256` with its entry. Stop if they differ. Checksums detect corruption; obtain both files from the trusted release page.

From v0.4.0-rc.3 on, GitHub also signs a record of where each archive was built. Check it
with the [GitHub CLI](https://cli.github.com):

```bash
gh attestation verify ARCHIVE \
  --repo Nobi004/driftgate \
  --signer-workflow Nobi004/driftgate/.github/workflows/release-build.yml \
  --source-ref refs/tags/v0.4.0
```

It must succeed before you run the program. Use the version you downloaded in the
last line.

Extract into a new directory, run `driftgate version`, then `driftgate demo`. Add that directory to PATH or invoke the executable by its full path. For CI, use the [pinned release quickstart](docs/CI_QUICKSTART.md).

### Build From Source

```bash
git clone https://github.com/nobi004/driftgate.git
cd driftgate
go build -o driftgate .
```

On Windows PowerShell:

```powershell
git clone https://github.com/nobi004/driftgate.git
cd driftgate
go build -o driftgate.exe .
```

### With Go

```bash
go install github.com/nobi004/driftgate@v0.4.0
```

In CI, name an exact version like this one instead of `@latest`, so an update never
changes your gate by surprise.

## Quick Start

Choose a provider and model explicitly when creating a new suite:

```bash
driftgate init --provider groq --model openai/gpt-oss-20b
```

`init` writes `.driftgate/suite.yaml`. If the file already exists, Driftgate refuses to overwrite it:

```bash
driftgate init --provider groq --model openai/gpt-oss-20b
# Error: .driftgate/suite.yaml already exists; use --force to overwrite
```

Use `--force` only when you intentionally want to replace the suite:

```bash
driftgate init --provider groq --model openai/gpt-oss-20b --force
```

Validate the suite without sending any model requests:

```bash
driftgate validate .driftgate/suite.yaml
```

Set the provider API key for a live hosted run:

```bash
export GROQ_API_KEY=gsk_your-key-here
```

On Windows PowerShell:

```powershell
$env:GROQ_API_KEY = "gsk_your-key-here"
```

Run the suite:

```bash
driftgate run .driftgate/suite.yaml
driftgate run .driftgate/suite.yaml --output artifacts/run.json
```

Example output:

```text
OK: .driftgate/suite.yaml has 1 selected test(s), 0 skipped
```

```text
✓ example test [smoke] (0.52s)

→ 1/1 passed
```

## Commands

```text
driftgate init
driftgate validate [suite-file]
driftgate run [suite-file]
driftgate demo
driftgate baseline accept RUN_ARTIFACT
driftgate compare BASELINE_ARTIFACT RUN_ARTIFACT
driftgate version
```

### `init`

Scaffold a new `.driftgate/suite.yaml`.

```bash
driftgate init --provider groq --model openai/gpt-oss-20b
driftgate init --provider ollama --model llama3.2
```

Required for new suites:

- `--provider`
- `--model` for all providers except `http`

Useful flag:

- `--force`: overwrite an existing `.driftgate/suite.yaml`.

### `validate`

Validate a suite without credentials or network calls.

```bash
driftgate validate
driftgate validate .driftgate/suite.yaml
driftgate validate .driftgate/suite.yaml --tag smoke
```

Validation catches:

- Unknown YAML fields, in every block: the root, a test, an assertion, the
  `http`, `retry` and `policy` blocks, and the `request` block.
- Duplicate YAML keys.
- Missing `suite_id` or test IDs in v1 suites.
- Duplicate test IDs.
- An optional assertion field the assertion type does not support.
- Unknown assertion types.
- Empty assertion lists.
- Missing template variables.
- Invalid timeout/concurrency/repeat/request-limit values.
- Empty selected runs, including typoed tags and all-skipped suites.

### `run`

Run a validated suite against the selected provider.

```bash
driftgate run
driftgate run .driftgate/suite.yaml
driftgate run .driftgate/suite.yaml --tag smoke
driftgate run .driftgate/suite.yaml --provider groq --model openai/gpt-oss-20b
driftgate run .driftgate/suite.yaml --timeout 45s -c 3 --repeat 2 --max-requests 20
driftgate run .driftgate/suite.yaml --output artifacts/run.json --markdown artifacts/run.md --junit artifacts/junit.xml
driftgate run .driftgate/suite.yaml --compare .driftgate/baseline.json
driftgate run .driftgate/suite.yaml --output -
```

`run` requires credentials for hosted providers:

- `GROQ_API_KEY` for `groq`
- `ANTHROPIC_API_KEY` for `anthropic`
- `OPENAI_API_KEY` for `openai-compatible` unless the endpoint is loopback

`ollama` can run without an API key against a local Ollama server.

The old `--baseline` flag is retired and exits 2 to protect accepted baselines. Use `--output`, `baseline accept`, and `compare`. Output paths cannot alias the suite, comparison baseline, or another report. Known baseline incompatibilities are rejected before endpoint requests.

### Baselines

Accept a passing live run:

```bash
driftgate run .driftgate/suite.yaml --output artifacts/run.json
driftgate baseline accept artifacts/run.json --path .driftgate/baseline.json --force
```

Compare a later run:

```bash
driftgate run .driftgate/suite.yaml --output artifacts/candidate.json
driftgate compare .driftgate/baseline.json artifacts/candidate.json --output artifacts/comparison.json --markdown artifacts/comparison.md
```

Or gate in one command:

```bash
driftgate run .driftgate/suite.yaml --compare .driftgate/baseline.json --compare-output artifacts/comparison.json
```


A changed prompt does not block a comparison. The comparison reports
`prompt_changed` so the change is visible, but the gate still passes when the
candidate behaviour is unchanged. A changed assertion, a changed target, a
changed policy and a changed suite are incompatible and block the comparison.

When you change a test on purpose, accept a new baseline. Run the suite without
`--compare`, review the result, then replace the baseline:

```bash
driftgate run .driftgate/suite.yaml --output artifacts/run.json
driftgate baseline accept artifacts/run.json --path .driftgate/baseline.json --force
```

### `demo`

Run the no-key recorded demo:

```bash
driftgate demo
driftgate demo --output-dir artifacts/demo
```

The demo is labeled `Recorded demo - no live model calls`. It uses recorded support-ticket outputs, the real assertion/report/comparison code, and intentionally shows one candidate regression. By default it writes nothing.

### JSON Artifacts

```bash
driftgate run .driftgate/suite.yaml --output artifacts/run.json
driftgate run .driftgate/suite.yaml --output -
```

JSON run artifacts use `schema_version: 2` and `kind: "run"`.

They include:

- run identity and timestamps
- `execution_mode: "live"`
- `hash_version: 3` (a baseline with an earlier version is refused; see [moving to v0.4.0](docs/MIGRATION_V0.4.md))
- contract, target, prompt, and assertion hashes
- selected and skipped case IDs
- case/sample statuses
- nullable `tokens_in` and `tokens_out`
- `usage_complete`
- latency summaries
- verdict reasons

By default, artifacts do not include raw model output. Use `--include-output` for local debugging when you are comfortable storing response content.

Schema files:

- [run.schema.json](docs/schemas/run.schema.json)
- [baseline.schema.json](docs/schemas/baseline.schema.json)
- [comparison.schema.json](docs/schemas/comparison.schema.json)

Examples:

- [classification-suite.yaml](docs/examples/classification-suite.yaml)
- [extraction-suite.yaml](docs/examples/extraction-suite.yaml)
- [http-application-suite.yaml](docs/examples/http-application-suite.yaml)
- [request-shape-suite.yaml](docs/examples/request-shape-suite.yaml)
- [Moving to v0.4.0](docs/MIGRATION_V0.4.md)
- [Moving to v0.2](docs/MIGRATION_V0.2.md)
- [Release checklist](docs/RELEASE_CHECKLIST.md)
- [v0.4.0 release evidence](docs/releases/v0.4.0-evidence.md)
- [v0.4.0 release notes](docs/releases/v0.4-release-notes.md)
- [v0.3.0 release evidence](docs/releases/v0.3-evidence.md)
- [v0.3.0 release notes](docs/releases/v0.3-release-notes.md)
- [v0.2.0 release evidence](docs/releases/v0.2-evidence.md)

## Suite Configuration

New suites use `version: 1`.

```yaml
version: 1
suite_id: ticket-routing
provider: groq
model: openai/gpt-oss-20b
timeout: 30s
concurrency: 5
repeat: 1
max_requests: 100

tests:
  - id: greeting
    name: Greeting response
    tags: [smoke]
    prompt: "Say hello"
    assertions:
      - type: contains
        value: "hello"
        case_sensitive: false

  - id: templated-message
    name: Template variables
    tags: [regression]
    prompt: "Hello {{.Name}}, your order {{.OrderID}} is ready"
    variables:
      Name: "Alice"
      OrderID: "12345"
    assertions:
      - type: contains
        value: "Alice"
```

### Suite Fields

| Field | Required | Description |
| --- | --- | --- |
| `version` | New suites | Always `1`. |
| `suite_id` | New suites | Stable suite identity, 1-100 ASCII letters, digits, `.`, `_`, or `-`. |
| `provider` | Yes | One of `groq`, `anthropic`, `ollama`, `openai-compatible`, or `http`. |
| `model` | Yes, except `http` | Provider model name. No default model is assumed for new suites. |
| `base_url` | Required for `openai-compatible` | Custom provider base URL. |
| `timeout` | Optional | Per-test timeout. Default: `30s`. Max: `10m`. |
| `concurrency` | Optional | Parallel test count. Default: `5`. Range: `1` to `64`. |
| `repeat` | Optional | Samples per selected test. Default: `1`. Range: `1` to `20`. |
| `max_requests` | Optional | Refuse runs whose planned requests exceed this value, including retries. Default: `1000`. |
| `retry.max_retries` | Optional | Provider-call retries per sample. Default: `2` for model providers, `0` for `http`. Range: `0` to `3`. |
| `policy.min_case_pass_rate` | Optional | Minimum pass rate for each case. Default: `1.0`. |
| `policy.max_regressed_cases` | Optional | Allowed matched-case pass-rate regressions during comparison. Default: `0`. |
| `api_key_env` | Optional | Environment variable name for the provider key. |
| `http` | Required for `http` | Generic JSON HTTP application provider configuration. |
| `tests` | Yes | Test cases. |

`api_key` is rejected in versioned suites. Put secrets in environment variables instead.

### Test Fields

| Field | Required | Description |
| --- | --- | --- |
| `id` | New suites | Stable test identity, unique in the suite. |
| `name` | Yes | Human-readable test name. |
| `tags` | Optional | Exact-match tags for `--tag`. |
| `prompt` | Yes, unless `prompt_file` is set | Prompt text. Go template variables are supported. A literal brace pair must be doubled; a single brace needs no escaping. |
| `prompt_file` | Yes, unless `prompt` is set | Prompt file path, resolved relative to the suite. Exactly one of `prompt` or `prompt_file` is allowed. |
| `variables` | Optional | String values available to the prompt as `{{.Name}}`. |
| `assertions` | Yes | Assertion list. |
| `skip` | Optional | Skip this test while keeping it visible in validation. |

## Assertions

An assertion type accepts only the optional fields it understands. A field
that a type does not support is an error, never a silent no-op, so a suite
cannot pass when the author expected it to fail.

| Type | `value` | `values` | `schema` / `schema_file` | `case_sensitive` | `negate` |
| --- | --- | --- | --- | --- | --- |
| `contains` | Required | | | Yes | Yes |
| `equals` | Optional | | | Yes | Yes |
| `regex` | Required | | | Yes | Yes |
| `one_of` | | Required | | Yes | Yes |
| `is_json` | | | | No | Yes |
| `json_schema` | | | Required | No | Yes |

`case_sensitive` defaults to `true`, so an unset field compares exactly. Set
it to `false` to ignore case. `negate: true` inverts the outcome of the
assertion.

### `contains`

```yaml
assertions:
  - type: contains
    value: "expected text"
    case_sensitive: false
    negate: false
```

Behavior:

- `value` is required and must be nonempty.
- `case_sensitive` defaults to `true`.
- `negate: true` checks that the response does not contain the value.

### `equals`

```yaml
assertions:
  - type: equals
    value: "exact expected response"
```

### `regex`

```yaml
assertions:
  - type: regex
    value: "^Order #[0-9]+ confirmed$"
```

### `is_json`

```yaml
assertions:
  - type: is_json
```

### `json_schema`

```yaml
assertions:
  - type: json_schema
    schema:
      type: object
      required: [status]
      properties:
        status:
          type: string
```

Use `schema_file` instead of `schema` to keep larger schemas beside the suite.
External JSON Schema references are rejected for deterministic local
validation. A schema file must sit inside the suite directory.

### `one_of`

```yaml
assertions:
  - type: one_of
    values:
      - approved
      - denied
```

## Configuration Precedence

For scalar runtime settings, Driftgate resolves configuration in this order:

1. Explicit CLI flag.
2. `DRIFTGATE_*` environment variable.
3. Suite YAML.
4. Documented default.

Supported environment overrides:

| Environment variable | Setting |
| --- | --- |
| `DRIFTGATE_PROVIDER` | Provider |
| `DRIFTGATE_MODEL` | Model |
| `DRIFTGATE_BASE_URL` | Base URL |
| `DRIFTGATE_TIMEOUT` | Timeout |
| `DRIFTGATE_CONCURRENCY` | Concurrency |
| `DRIFTGATE_REPEAT` | Repeat |
| `DRIFTGATE_MAX_REQUESTS` | Request ceiling |

An empty variable counts as unset.

If provider is changed by a CLI flag or environment variable, Driftgate does not silently reuse the old provider's model or custom base URL. Supply the matching model explicitly.

### The `.env` file

`run` and `validate` read `.env` from the working directory. Only these names
are loaded:

- the provider keys `ANTHROPIC_API_KEY`, `GROQ_API_KEY`, `OPENAI_API_KEY`,
  `OLLAMA_API_KEY` and `DRIFTGATE_API_KEY`
- the settings in the table above
- variables named with `--allow-header-env`

Any other name is ignored with a warning, so export a variable that a custom
`api_key_env` needs. A variable that is already set is never replaced.

Turn the file off with `--no-env-file` or `DRIFTGATE_NO_ENV_FILE=1`. The GitHub
Action always turns it off; do the same in any other CI.

## Providers

### Groq

```bash
export GROQ_API_KEY=gsk_your-key-here
driftgate run --provider groq --model openai/gpt-oss-20b
```

### Anthropic

```bash
export ANTHROPIC_API_KEY=sk-ant-your-key-here
driftgate run --provider anthropic --model claude-haiku-5-5
```

Leave `request.temperature` out for current Claude models; they reject it.

### Ollama

```bash
ollama serve
driftgate run --provider ollama --model llama3.2
```

Use a model that is installed locally on your machine.

### OpenAI-Compatible

```bash
export OPENAI_API_KEY=sk-your-key-here
driftgate run --provider openai-compatible --model gpt-6-luna --base-url https://api.openai.com/v1
```

Loopback endpoints can be used without an API key for local compatible servers.

OpenAI reasoning models reject `max_tokens` and may reject `temperature`. Set
only `max_completion_tokens` for them:

```yaml
request:
  max_completion_tokens: 2048
```

### Generic HTTP

Use `provider: http` to test your own app endpoint instead of a model API directly:

```yaml
provider: http
http:
  url: http://localhost:3000/api/ai
  headers:
    Authorization:
      env: DRIFTGATE_APP_TOKEN
      prefix: "Bearer "
  body:
    prompt: "{{.Prompt}}"
  response_pointer: /text
```

HTTP URLs must be HTTPS unless they point at loopback. Redirects are disabled, request bodies are JSON, and response pointers use JSON Pointer. The selected value may be any JSON value.

A header may read a variable whose name starts with `DRIFTGATE_`. To read any
other variable, name it on both commands:

```bash
driftgate validate .driftgate/suite.yaml --allow-header-env APP_API_TOKEN
driftgate run .driftgate/suite.yaml --allow-header-env APP_API_TOKEN
```

### Credential and endpoint rules

A suite file is a file in your repository, so anyone who can open a pull
request can write one. Driftgate applies these rules so that a suite file
cannot redirect a credential or read a secret:

- **HTTPS only.** A provider endpoint must use HTTPS unless it points at
  loopback. A suite file cannot downgrade a request to plain HTTP.
- **The official host only.** A hosted provider credential is sent to that
  provider's own host. A custom host is accepted only when the endpoint comes
  from a command line flag or an action input, never from a suite file, a
  `.env` file or an environment variable.
- **Named header variables only.** A suite may read an environment variable
  into a request header only when the variable starts with `DRIFTGATE_` or
  the operator named it with `--allow-header-env`. A suite cannot read
  `AWS_SECRET_ACCESS_KEY` or any other runner secret. `DRIFTGATE_API_KEY`
  holds the action's `api-key` input, so it is readable only when the
  operator names it with `--allow-header-env`.
- **Suite directory only.** A `prompt_file` or `schema_file` must sit inside
  the suite directory. A path that leaves it is refused, so a prompt cannot be
  read from `/etc` and sent to the provider.

In the GitHub Action, the `base-url` and `allow-header-env` inputs are the
trusted way to name a custom endpoint or an extra header variable.

Do not use `pull_request_target` with this action. It runs the workflow with
the secrets of the base branch, which lets a pull request change the suite
file and redirect a credential.

Driftgate is free and open source. Live tests run against your local model or your own provider account; external API, CI, hardware, or model costs may apply.

## Exit Codes

| Code | Meaning |
| --- | --- |
| `0` | Completed and all applicable gates passed. |
| `1` | Assertion, policy, or regression gate failed. |
| `2` | Usage/configuration error, empty selection, invalid artifact, baseline incompatibility, or refused overwrite. |
| `3` | Provider, transport, protocol, filesystem, or unexpected internal execution error. |
| `130` | User cancellation. |

## GitHub Action

The repository ships a first-party composite action at `action.yml`. It installs a pinned release, verifies the archive checksum and [where it was built](#release-archives), runs the gate, uploads the reports, and comments the verdict on the pull request.

```yaml
name: DriftGate
on:
  pull_request:

permissions:
  contents: read
  pull-requests: write

jobs:
  gate:
    # A pull request from a fork gets no secrets, so the gate cannot run there.
    if: github.event.pull_request.head.repo.full_name == github.repository
    runs-on: ubuntu-24.04
    steps:
      - uses: actions/checkout@v7
      - uses: Nobi004/driftgate@v0.4.0
        with:
          version: v0.4.0
          suite: .driftgate/suite.yaml
          baseline: .driftgate/baseline.json
          provider-key-env: GROQ_API_KEY
        env:
          GROQ_API_KEY: ${{ secrets.GROQ_API_KEY }}
```

v0.2.0 does not contain the action. Pin both the action and `version` to the same exact release. The action refuses a branch name or a moving tag, and it fails the job when the downloaded archive does not match the published checksum.

| Input | Default | Meaning |
| --- | --- | --- |
| `version` | — | Exact release to install, for example `v0.4.0`. Required. |
| `verify-provenance` | `true` | Check the signed build record and stop if that is not possible. Needs the GitHub CLI, which GitHub's own runners have. |
| `suite` | `.driftgate/suite.yaml` | Suite YAML to run. |
| `baseline` | — | Accepted baseline JSON to compare against. Empty skips the comparison. |
| `artifact-dir` | `artifacts` | Directory the run and comparison artifacts are written to. |
| `artifact-name` | `driftgate-reports` | Name of the uploaded reports and their pull request comment. Must be unique in the workflow run. |
| `tag` | — | Only run tests carrying this tag. |
| `extra-args` | — | Extra arguments appended to `driftgate run`. |
| `comment` | `true` | Post the summary comment on the pull request. |
| `provider-key-env` | — | Name of the environment variable holding the provider key. |
| `api-key` | — | Provider key value. Prefer `provider-key-env` and the CI secret store. |
| `base-url` | — | Custom provider endpoint. Must use HTTPS. May name a host other than the provider's own, because the value comes from the workflow. |
| `allow-header-env` | — | Space separated environment variables the suite may read into an outbound request header. |

Outputs are `verdict` (`pass`, `fail`, `error`, or `canceled`), `exit-code`, `run-artifact`, and `comparison-artifact`.

The action exits with the gate's own exit code, so an assertion failure, an incompatible baseline, and a provider error all fail the job. Uploading reports does not turn a failed gate green, and the action never accepts a candidate as the baseline.

### More than one gate

Give each gate its own `artifact-name`, or the second upload fails. Each name also
gets its own pull request comment. In a matrix:

```yaml
strategy:
  matrix:
    suite: [support, billing]
steps:
  - uses: Nobi004/driftgate@v0.4.0
    with:
      version: v0.4.0
      suite: .driftgate/${{ matrix.suite }}.yaml
      artifact-name: driftgate-${{ matrix.suite }}
```

If two gates run in the same job, also give each its own `artifact-dir`.

The action needs a runner of version 2.327.1 or later. GitHub's own runners are
newer; check this if you host your own.

### Pull requests from forks

GitHub does not give repository secrets to a pull request from a fork, so the
gate cannot call a hosted model there. The `if` line in the example skips the
job for forks. GitHub counts a skipped job as passed, even when the check is
required, so **a fork's pull request can be merged without the gate**.

For a repository that takes pull requests from forks:

- run `driftgate validate` on the pull request; it needs no key
- run the gate on `main` after the merge

Do not use `pull_request_target` to run pull request code with secrets. Require review for suite, policy, and baseline changes.

## CI Example

This example installs with Go instead of the action:

```yaml
name: Driftgate
on:
  push:
    branches: [main]

jobs:
  driftgate:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
      - uses: actions/setup-go@v7
        with:
          go-version: '1.26.12'
      - run: go install github.com/nobi004/driftgate@v0.4.0
      - run: driftgate validate .driftgate/suite.yaml
      - run: driftgate run .driftgate/suite.yaml --tag smoke --output artifacts/run.json --junit artifacts/junit.xml --compare .driftgate/baseline.json
        env:
          GROQ_API_KEY: ${{ secrets.GROQ_API_KEY }}
```

This example assumes `.driftgate/baseline.json` has already been accepted and committed.

To check the download before using it, follow the [pinned-binary CI quickstart](docs/CI_QUICKSTART.md); it retains failing exit codes and uploads reports on failure. Keep baseline and policy changes review-controlled. Never automatically accept a candidate as the baseline in CI.

## Troubleshooting

| Exit | Action |
| --- | --- |
| `1` | Inspect the failed case in JSON/Markdown/JUnit; correct the behavior or explicitly review an intended expectation change. |
| `2` | Run `validate`; inspect command arguments, artifact compatibility, and output paths. For an artifact with an earlier `hash_version`, rerun and accept a fresh baseline. |
| `3` | Check endpoint availability, credentials, timeout, and output-directory access. Provider payloads are intentionally omitted from default errors. |
| `130` | The run was canceled; rerun before making a release decision. |

A response pointer may select any JSON value. A selected string is used as-is; any other value is serialised as canonical JSON with sorted keys, so a `json_schema` assertion can validate it directly. JSON/schema assertions check the selected text, not factual accuracy. Native exports are JSON, Markdown, and JUnit; the development browser test page is not a shipped dashboard. Live verification status is recorded per provider/model in the release evidence.

## Development

Run tests:

```bash
go test ./...
```

Run vet:

```bash
go vet ./...
```

Run the offline release check on Windows PowerShell:

```powershell
.\scripts\release-check.ps1
```

Build without VCS stamping when local git ownership blocks build metadata:

```bash
go build -buildvcs=false -o driftgate .
```

On Windows PowerShell, if the default Go build cache is not writable, use a workspace cache:

```powershell
$env:GOCACHE = "$PWD\.codex-go-cache"
go test ./...
```

## Project Structure

```text
driftgate/
├── main.go
├── cmd/          commands
├── internal/     assertions, baselines, configuration, providers, reports, runner
├── e2e/          tests that run the built program
├── action.yml    GitHub Action
├── action/       Action scripts and their tests
├── demo/         demo suites
├── docs/         guides, example suites, schemas, release records
└── scripts/      release scripts
```

## Roadmap

Next are a live check of Claude and trials with other teams. Their feedback decides
what the next version changes. To take part, follow [Try DriftGate](docs/TRY_IT.md). See the [release checklist](docs/RELEASE_CHECKLIST.md).

## License

MIT License. See [LICENSE](LICENSE) for details. The licenses of the included projects are in [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt).

## Support

Use [GitHub Issues](https://github.com/nobi004/driftgate/issues) for bugs and feature requests. Do not paste API keys, `.env` files, private prompts, or confidential model outputs into public issues. Report security problems privately, as the [security policy](SECURITY.md) explains.
