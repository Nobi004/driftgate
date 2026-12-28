# Migrating to Driftgate v0.2

> This guide covers v0.2, which used the DriftGate name. The product is now Baseplumb; see [moving to v0.4.0](MIGRATION_V0.4.md).

Driftgate v0.2 keeps old `contains` suites working through a legacy adapter, but new suites should use the explicit v1 shape.

## Recommended Suite Shape

Add:

- `version: 1`
- stable `suite_id`
- stable `id` for every test
- explicit `provider`
- explicit `model` for model providers

Example:

```yaml
version: 1
suite_id: support-routing
provider: groq
model: openai/gpt-oss-20b
tests:
  - id: refund-route
    name: Refund route
    prompt: "Route this ticket: I need a refund. Return only the label."
    assertions:
      - type: one_of
        values: [billing]
```

## Key Changes

| Old behavior | v0.2 behavior |
| --- | --- |
| Test identity could depend on name/order | Every v1 test has a stable `id` |
| Missing or typoed tags could produce an empty green run | Empty selections are validation errors |
| Inline `api_key` could appear in suites | v1 rejects inline secrets; use environment variables |
| Most nonzero exits looked the same | Exit codes distinguish assertion, validation, runtime, and cancellation |
| Baseline snapshots were informal | `baseline accept` and `compare` are explicit release-gate commands |
| Only `contains` was supported | Six assertions are available |

## Baseline Migration

Old unversioned baseline files are not accepted for comparison. Create a fresh v0.2 run artifact and accept it after review:

```bash
driftgate validate .driftgate/suite.yaml
driftgate run .driftgate/suite.yaml --output artifacts/main.json
driftgate baseline accept artifacts/main.json --path .driftgate/baseline.json --force
```

Commit the reviewed suite and baseline together. Candidate branches should compare against that reviewed baseline:

```bash
driftgate run .driftgate/suite.yaml --compare .driftgate/baseline.json --output artifacts/candidate.json
```

## Provider Notes

- `groq`, `anthropic`, and `openai-compatible` require API keys through environment variables.
- `ollama` and loopback `openai-compatible` endpoints can run keyless.
- `provider: http` tests your own JSON endpoint and does not use `model`.
- `--base-url` applies to model providers; HTTP endpoints use `http.url`.

## Git Ignore Pattern

Do not ignore all of `.driftgate/` if you plan to commit suites or reviewed baselines. Prefer ignoring generated artifacts:

```gitignore
artifacts/
.driftgate/runs/
.driftgate/private/
```

Keep `.driftgate/suite.yaml` and intentional `.driftgate/baseline.json` files under review when they are part of your release gate.
# Release-Candidate Compatibility Note

The release-hardening pass uses `hash_version: 2` while keeping `schema_version: 1`. HTTP target identity now includes endpoint configuration, and completed cases preserve prompt/assertion hashes. Re-run suites and explicitly accept fresh baselines from this candidate; development artifacts with hash version 1 or missing hashes are rejected. Do not edit old artifact hashes by hand.

Changing comparison policy now requires deliberate baseline re-approval. `run --baseline` is retired (exit 2); use `run --output`, followed by `baseline accept`. Forced baseline replacement is written through a temporary file before replacement. Output paths cannot overwrite input artifacts or suites.
