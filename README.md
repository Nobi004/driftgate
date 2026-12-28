# Baseplumb

Baseplumb is a free, open-source CLI for checking expected AI outputs before a release.

It reads YAML suites, sends prompts to a supported model provider, runs assertions against the responses, and prints clear pass/fail output for local development or CI.

[![Go](https://img.shields.io/badge/Go-1.26+-00ADD8?style=flat&logo=go&logoColor=white)](https://golang.org)
[![License](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

> **Baseplumb was named DriftGate before v0.4.0.** Releases up to
> `v0.4.0-rc.1` use the old name for the program, variables and folder. See
> [moving to v0.4.0](docs/MIGRATION_V0.4.md#rename).

## Current Status

This repository has published **v0.2.0** and has verified **v0.3.0** and **v0.4.0 release candidates**. Core DG-01 through DG-09 and DG-11 features are implemented, and native execution is verified on all five release targets. The v0.4.0 candidate closes the two ways a suite file could use Baseplumb to read a secret or spend billed calls on requests that cannot succeed: a suite may now read only a `BASEPLUMB_` variable into a request header, and a provider credential only reaches the provider's official host. It also rejects an unknown field in every configuration block, records a provider failure's status code and failure class, and retries only a rate limit, a server error or a network error. Live-provider checks and external pilots still need recorded sign-off. See the [v0.4.0 evidence](docs/releases/v0.4-evidence.md), the [v0.3.0 evidence](docs/releases/v0.3-evidence.md), the [v0.2.0 evidence](docs/releases/v0.2-evidence.md), and the [release plan](docs/RELEASE_READY_IMPROVEMENT_PLAN.md).

Implemented now:

- `baseplumb init` scaffolds a versioned suite and refuses to overwrite existing suites unless `--force` is used.
- `baseplumb validate` validates suites locally without API keys or network requests.
- `baseplumb run` uses the same resolved suite configuration as validation.
- `baseplumb run --output PATH` writes a versioned JSON run artifact.
- `baseplumb run --output -` writes JSON to stdout and diagnostics to stderr.
- Legacy suites without `version` still work, with a migration warning.
- Supported live providers: `groq`, `anthropic`, `ollama`, `openai-compatible`, and generic `http`.
- Supported assertions: `contains`, `equals`, `regex`, `is_json`, `json_schema`, and `one_of`.
- Runtime controls now include `--timeout`, `--concurrency`, `--repeat`, `--max-requests`, and `retry.max_retries`.
- Result cases now distinguish assertion failures from provider/runtime errors.
- A provider failure records its HTTP status code and a failure class, and only a rate limit, a server error or a network error is retried.
- `temperature` is sent only when the suite sets it, because some current models reject it. Set `request.temperature: 0` for steadier output on models that accept it.
- Validation rejects an unknown field in every block, including `http`, `retry` and `policy`, and rejects an optional assertion field the assertion type does not support.
- A provider credential is only sent over HTTPS, and only to the provider's own host unless the endpoint comes from a command line flag or an action input.
- A suite may only read a `BASEPLUMB_` variable, or a variable named with `--allow-header-env`, into an outbound request header. `BASEPLUMB_API_KEY` must always be named.
- JSON artifacts include schema/hash versions, target hashes, verdict reasons, summary counts, latency diagnostics, and nullable token usage.
- `baseplumb run --markdown PATH` and `--junit PATH` export human and CI reports.
- `baseplumb baseline accept` promotes a passing live run to an accepted baseline.
- `baseplumb compare` and `baseplumb run --compare` gate candidate runs against accepted baselines.
- `baseplumb demo` runs a recorded, offline no-key demonstration.
- A first-party composite GitHub Action (`action.yml`) installs a pinned, checksum-verified release, runs the gate, uploads reports, and comments the verdict on the pull request.
- Artifact schemas are checked in under `docs/schemas/`.

Known limitations of the current build:

- The `request` block lets a suite reproduce the request your application actually sends: `system_prompt`, `temperature`, `max_tokens`, `max_completion_tokens`, `seed`, `json_mode`, and `response_schema`. Each provider honours what it supports: Anthropic sends `system` and constrains JSON output through structured outputs, which need `additionalProperties: false` on every object in the schema; `max_completion_tokens` is for Groq and OpenAI-compatible providers; Groq and OpenAI-compatible providers send `response_format`; Ollama uses `format` and `num_predict`.
- The `http` provider accepts a `response_pointer` that selects a string, object, array, number, boolean, or null. A selected string is used as-is; any other value is serialised as canonical JSON with sorted object keys, so a `json_schema` assertion can validate it directly.
- Cases live in YAML only. There is no CSV or JSONL dataset import.
- There is no native HTML report. For CI, use the first-party GitHub Action described below or the CI recipe in [docs/CI_QUICKSTART.md](docs/CI_QUICKSTART.md).
- Evaluation is limited to deterministic output contracts. There is no semantic scoring, LLM judge, or RAG metric.

Not shipped yet:

- Live hosted-provider verification beyond Groq. The v0.3.0 candidate was verified against a live Groq call and a live HTTP round trip against a local application. Anthropic was attempted and rejected with HTTP 401 by the configured credential, so it stays unverified. Ollama and OpenAI-compatible had no reachable server. The v0.4.0 candidate made no live provider call, so it adds no new provider row. See the [provider matrix](docs/releases/v0.3-evidence.md#live-provider-verification).
- External pilot evidence. No third-party repository has yet run a sustained release gate.

See the [v0.2 implementation plan](docs/V0.2_IMPLEMENTATION_PLAN.md) and the [release readiness plan](docs/RELEASE_READY_IMPROVEMENT_PLAN.md) for the full roadmap.

## Install

### Release Archives

Download a versioned archive from [GitHub Releases](https://github.com/Nobi004/baseplumb/releases). The latest published release is **v0.2.0**, which still uses the DriftGate name; the first Baseplumb release will be v0.4.0. Until then, [build from source](#build-from-source). v0.2.0 was verified by native execution on Linux amd64/arm64, macOS amd64/arm64, and Windows amd64. Choose the OS/architecture listed as verified in its release notes.

Archives contain `baseplumb` (`baseplumb.exe` on Windows) and `LICENSE`; no Go runtime is required. Download the matching `SHA256SUMS` from the same release. On Linux, use `sha256sum --ignore-missing -c SHA256SUMS`; on macOS compare `shasum -a 256 ARCHIVE` with its entry; on Windows compare `Get-FileHash ARCHIVE -Algorithm SHA256` with its entry. Stop if they differ. Checksums detect corruption; obtain both files from the trusted release page.

Extract into a new directory, run `baseplumb version`, then `baseplumb demo`. Add that directory to PATH or invoke the executable by its full path. For CI, use the [pinned release quickstart](docs/CI_QUICKSTART.md).

### Build From Source

```bash
git clone https://github.com/nobi004/baseplumb.git
cd baseplumb
go build -o baseplumb .
```

On Windows PowerShell:

```powershell
git clone https://github.com/nobi004/baseplumb.git
cd baseplumb
go build -o baseplumb.exe .
```

### With Go

```bash
go install github.com/nobi004/baseplumb@latest
```

This works from v0.4.0 on. During active development, building from the repository is the most reliable way to test the latest code.

## Quick Start

Choose a provider and model explicitly when creating a new suite:

```bash
baseplumb init --provider groq --model openai/gpt-oss-20b
```

`init` writes `.baseplumb/suite.yaml`. If the file already exists, Baseplumb refuses to overwrite it:

```bash
baseplumb init --provider groq --model openai/gpt-oss-20b
# Error: .baseplumb/suite.yaml already exists; use --force to overwrite
```

Use `--force` only when you intentionally want to replace the suite:

```bash
baseplumb init --provider groq --model openai/gpt-oss-20b --force
```

Validate the suite without sending any model requests:

```bash
baseplumb validate .baseplumb/suite.yaml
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
baseplumb run .baseplumb/suite.yaml
baseplumb run .baseplumb/suite.yaml --output artifacts/run.json
```

Example output:

```text
OK: .baseplumb/suite.yaml has 2 selected test(s), 0 skipped
```

```text
✓ example test [smoke] (0.52s)
✓ math test [regression] (0.50s)

→ 2/2 passed
```

## Commands

```text
baseplumb init
baseplumb validate [suite-file]
baseplumb run [suite-file]
baseplumb demo
baseplumb baseline accept RUN_ARTIFACT
baseplumb compare BASELINE_ARTIFACT RUN_ARTIFACT
baseplumb version
```

### `init`

Scaffold a new `.baseplumb/suite.yaml`.

```bash
baseplumb init --provider groq --model openai/gpt-oss-20b
baseplumb init --provider ollama --model llama3.2
```

Required for new suites:

- `--provider`
- `--model` for all providers except `http`

Useful flag:

- `--force`: overwrite an existing `.baseplumb/suite.yaml`.

### `validate`

Validate a suite without credentials or network calls.

```bash
baseplumb validate
baseplumb validate .baseplumb/suite.yaml
baseplumb validate .baseplumb/suite.yaml --tag smoke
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
baseplumb run
baseplumb run .baseplumb/suite.yaml
baseplumb run .baseplumb/suite.yaml --tag smoke
baseplumb run .baseplumb/suite.yaml --provider groq --model openai/gpt-oss-20b
baseplumb run .baseplumb/suite.yaml --timeout 45s -c 3 --repeat 2 --max-requests 20
baseplumb run .baseplumb/suite.yaml --output artifacts/run.json --markdown artifacts/run.md --junit artifacts/junit.xml
baseplumb run .baseplumb/suite.yaml --compare .baseplumb/baseline.json
baseplumb run .baseplumb/suite.yaml --output -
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
baseplumb run .baseplumb/suite.yaml --output artifacts/run.json
baseplumb baseline accept artifacts/run.json --path .baseplumb/baseline.json --force
```

Compare a later run:

```bash
baseplumb run .baseplumb/suite.yaml --output artifacts/candidate.json
baseplumb compare .baseplumb/baseline.json artifacts/candidate.json --output artifacts/comparison.json --markdown artifacts/comparison.md
```

Or gate in one command:

```bash
baseplumb run .baseplumb/suite.yaml --compare .baseplumb/baseline.json --compare-output artifacts/comparison.json
```


A changed prompt does not block a comparison. The comparison reports
`prompt_changed` so the change is visible, but the gate still passes when the
candidate behaviour is unchanged. A changed assertion, a changed target, a
changed policy and a changed suite are incompatible and block the comparison.

### `demo`

Run the no-key recorded demo:

```bash
baseplumb demo
baseplumb demo --output-dir artifacts/demo
```

The demo is labeled `Recorded demo - no live model calls`. It uses recorded support-ticket outputs, the real assertion/report/comparison code, and intentionally shows one candidate regression. By default it writes nothing.

### JSON Artifacts

```bash
baseplumb run .baseplumb/suite.yaml --output artifacts/run.json
baseplumb run .baseplumb/suite.yaml --output -
```

JSON run artifacts use `schema_version: 1` and `kind: "run"`.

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
- [Migration guide](docs/MIGRATION_V0.2.md)
- [Release checklist](docs/RELEASE_CHECKLIST.md)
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
| `version` | New suites | Use `1` for the v0.2 suite schema. |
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

For scalar runtime settings, Baseplumb resolves configuration in this order:

1. Explicit CLI flag.
2. `BASEPLUMB_*` environment variable.
3. Suite YAML.
4. Documented default.

Supported environment overrides:

| Environment variable | Setting |
| --- | --- |
| `BASEPLUMB_PROVIDER` | Provider |
| `BASEPLUMB_MODEL` | Model |
| `BASEPLUMB_BASE_URL` | Base URL |
| `BASEPLUMB_TIMEOUT` | Timeout |
| `BASEPLUMB_CONCURRENCY` | Concurrency |
| `BASEPLUMB_REPEAT` | Repeat |
| `BASEPLUMB_MAX_REQUESTS` | Request ceiling |

An empty variable counts as unset.

If provider is changed by a CLI flag or environment variable, Baseplumb does not silently reuse the old provider's model or custom base URL. Supply the matching model explicitly.

### The `.env` file

`run` and `validate` read `.env` from the working directory. Only these names
are loaded:

- the provider keys `ANTHROPIC_API_KEY`, `GROQ_API_KEY`, `OPENAI_API_KEY`,
  `OLLAMA_API_KEY` and `BASEPLUMB_API_KEY`
- the settings in the table above
- variables named with `--allow-header-env`

Any other name is ignored with a warning, so export a variable that a custom
`api_key_env` needs. A variable that is already set is never replaced.

Turn the file off with `--no-env-file` or `BASEPLUMB_NO_ENV_FILE=1`. The GitHub
Action always turns it off; do the same in any other CI.

## Providers

### Groq

```bash
export GROQ_API_KEY=gsk_your-key-here
baseplumb run --provider groq --model openai/gpt-oss-20b
```

### Anthropic

```bash
export ANTHROPIC_API_KEY=sk-ant-your-key-here
baseplumb run --provider anthropic --model claude-haiku-4-5-20251001
```

### Ollama

```bash
ollama serve
baseplumb run --provider ollama --model llama3.2
```

Use a model that is installed locally on your machine.

### OpenAI-Compatible

```bash
export OPENAI_API_KEY=sk-your-key-here
baseplumb run --provider openai-compatible --model gpt-4.1-mini --base-url https://api.openai.com/v1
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
      env: APP_API_TOKEN
      prefix: "Bearer "
  body:
    prompt: "{{.Prompt}}"
  response_pointer: /text
```

HTTP URLs must be HTTPS unless they point at loopback. Redirects are disabled, request bodies are JSON, response pointers use JSON Pointer, and the selected response value must be a string.

### Credential and endpoint rules

A suite file is a file in your repository, so anyone who can open a pull
request can write one. Baseplumb applies these rules so that a suite file
cannot redirect a credential or read a secret:

- **HTTPS only.** A provider endpoint must use HTTPS unless it points at
  loopback. A suite file cannot downgrade a request to plain HTTP.
- **The official host only.** A hosted provider credential is sent to that
  provider's own host. A custom host is accepted only when the endpoint comes
  from a command line flag or an action input, never from a suite file, a
  `.env` file or an environment variable.
- **Named header variables only.** A suite may read an environment variable
  into a request header only when the variable starts with `BASEPLUMB_` or
  the operator named it with `--allow-header-env`. A suite cannot read
  `AWS_SECRET_ACCESS_KEY` or any other runner secret. `BASEPLUMB_API_KEY`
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

Baseplumb is free and open source. Live tests run against your local model or your own provider account; external API, CI, hardware, or model costs may apply.

## Exit Codes

| Code | Meaning |
| --- | --- |
| `0` | Completed and all applicable gates passed. |
| `1` | Assertion, policy, or regression gate failed. |
| `2` | Usage/configuration error, empty selection, invalid artifact, baseline incompatibility, or refused overwrite. |
| `3` | Provider, transport, protocol, filesystem, or unexpected internal execution error. |
| `130` | User cancellation. |

## GitHub Action

The repository ships a first-party composite action at `action.yml`. It installs a pinned release, verifies the archive checksum against the release `SHA256SUMS`, runs the gate, uploads the reports, and comments the verdict on the pull request.

```yaml
name: Baseplumb
on:
  pull_request:

permissions:
  contents: read
  pull-requests: write

jobs:
  gate:
    runs-on: ubuntu-24.04
    steps:
      - uses: actions/checkout@v4
      - uses: Nobi004/baseplumb@v0.4.0
        with:
          version: v0.4.0
          suite: .baseplumb/suite.yaml
          baseline: .baseplumb/baseline.json
          provider-key-env: GROQ_API_KEY
        env:
          GROQ_API_KEY: ${{ secrets.GROQ_API_KEY }}
```

Pin `version` to an exact published release, v0.4.0 or later. The action refuses a branch name or a moving tag, and it fails the job when the downloaded archive does not match the published checksum.

| Input | Default | Meaning |
| --- | --- | --- |
| `version` | — | Exact release to install, for example `v0.4.0`. Required. |
| `suite` | `.baseplumb/suite.yaml` | Suite YAML to run. |
| `baseline` | — | Accepted baseline JSON to compare against. Empty skips the comparison. |
| `artifact-dir` | `artifacts` | Directory the run and comparison artifacts are written to. |
| `tag` | — | Only run tests carrying this tag. |
| `extra-args` | — | Extra arguments appended to `baseplumb run`. |
| `comment` | `true` | Post the summary comment on the pull request. |
| `provider-key-env` | — | Name of the environment variable holding the provider key. |
| `api-key` | — | Provider key value. Prefer `provider-key-env` and the CI secret store. |
| `base-url` | — | Custom provider endpoint. Must use HTTPS. May name a host other than the provider's own, because the value comes from the workflow. |
| `allow-header-env` | — | Space separated environment variables the suite may read into an outbound request header. |

Outputs are `verdict` (`pass`, `fail`, `error`, or `canceled`), `exit-code`, `run-artifact`, and `comparison-artifact`.

The action exits with the gate's own exit code, so an assertion failure, an incompatible baseline, and a provider error all fail the job. Uploading reports does not turn a failed gate green, and the action never accepts a candidate as the baseline.

For pull requests from untrusted contributors, omit both key inputs and run offline validation or local fixtures instead. Do not use `pull_request_target` to run pull request code with secrets. Require review for suite, policy, and baseline changes.

## CI Example

Current minimal GitHub Actions example:

```yaml
name: Baseplumb
on:
  push:
  pull_request:

jobs:
  baseplumb:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: '1.26.4'
      - run: go install github.com/nobi004/baseplumb@latest
      - run: baseplumb validate .baseplumb/suite.yaml
      - run: baseplumb run .baseplumb/suite.yaml --tag smoke --output artifacts/run.json --junit artifacts/junit.xml --compare .baseplumb/baseline.json
        env:
          GROQ_API_KEY: ${{ secrets.GROQ_API_KEY }}
```

This example assumes `.baseplumb/baseline.json` has already been accepted and committed.

The source-build example above is for development. For release use, follow the [pinned-binary CI quickstart](docs/CI_QUICKSTART.md); it retains failing exit codes and uploads reports on failure. Keep baseline and policy changes review-controlled. Never automatically accept a candidate as the baseline in CI.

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
go build -buildvcs=false -o baseplumb .
```

On Windows PowerShell, if the default Go build cache is not writable, use a workspace cache:

```powershell
$env:GOCACHE = "$PWD\.codex-go-cache"
go test ./...
```

## Project Structure

```text
baseplumb/
├── main.go
├── cmd/
│   ├── cmd.go
│   ├── init.go
│   ├── init_test.go
│   ├── root.go
│   ├── run.go
│   ├── validate.go
│   └── version.go
├── internal/
│   ├── assertion/
│   ├── baseline/
│   ├── config/
│   ├── provider/
│   ├── report/
│   └── runner/
├── docs/
│   ├── DG03_DG07_IMPLEMENTATION_PLAN.md
│   ├── DG08_DG11_COMPLETION_PLAN.md
│   ├── MIGRATION_V0.2.md
│   ├── RELEASE_CHECKLIST.md
│   ├── RELEASE_READINESS_V0.3.md
│   ├── examples/
│   ├── releases/
│   │   ├── v0.2-evidence.md
│   │   ├── v0.2-release-notes.md
│   │   ├── v0.3-evidence.md
│   │   └── v0.3-release-notes.md
│   ├── schemas/
│   └── V0.2_IMPLEMENTATION_PLAN.md
├── demo/
│   └── suite.yaml
├── action.yml
├── action/
│   ├── install.sh
│   ├── run.sh
│   └── test/
│       ├── install_test.sh
│       └── run_test.sh
├── scripts/
│   ├── package-release.ps1
│   └── release-check.ps1
├── go.mod
├── go.sum
├── LICENSE
└── README.md
```

## Roadmap

The immediate engineering sequence is:

1. DG-01: strict validation, safe init, correct config precedence. Status: implemented.
2. DG-02: versioned result schema, statuses, and full exit-code mapping. Status: implemented.
3. DG-03: six assertion types. Status: implemented.
4. DG-04: compatible chat and HTTP application providers. Status: implemented.
5. DG-05: bounded retries, cancellation, and stronger runner limits. Status: implemented.
6. DG-06: JSON, JUnit, Markdown, and privacy-safe reports. Status: implemented.
7. DG-07: explicit baseline accept and compare. Status: implemented.
8. DG-08: examples, migration docs, and README release polish. Status: implemented.
9. DG-11: offline recorded demo. Status: implemented.
10. DG-09: packaging, OS checks, and release scaffolding. Status: implemented; v0.2.0 published with native execution verified on all five targets.
11. DG-10: live provider verification and pilot fixes. Status: external sign-off required.

See [completion plan](docs/DG08_DG11_COMPLETION_PLAN.md) and [release checklist](docs/RELEASE_CHECKLIST.md) for the remaining public-launch gates.

## License

MIT License. See [LICENSE](LICENSE) for details.

## Support

Use [GitHub Issues](https://github.com/nobi004/baseplumb/issues) for bugs and feature requests. Do not paste API keys, `.env` files, private prompts, or confidential model outputs into public issues.
