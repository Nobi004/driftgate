# Moving to v0.4.0

## Accept new baselines

Every baseline made by an earlier version must be recorded again, including
one made by `v0.4.0-rc.1`. Comparing an old one stops with exit 2 before any
request is sent:

```text
artifact uses hash_version 2 but this release needs 3; run the suite again and accept a new baseline
```

Run the suite, review the result, then accept it:

```bash
driftgate run .driftgate/suite.yaml --output artifacts/run.json
driftgate baseline accept artifacts/run.json --path .driftgate/baseline.json --force
```

The same suite can now send a different request or give a different verdict,
so an old baseline would look comparable when it is not. Do not edit
`hash_version` by hand.

## What changed

| Area | Before | Now | What to do |
| --- | --- | --- | --- |
| Temperature | Every model provider sent `temperature: 0` | Nothing is sent unless the suite sets it | To keep the old request, set `request.temperature: 0`. Leave it out for models that reject it, such as current Claude models and OpenAI reasoning models |
| Claude schemas | `response_schema` used a forced tool call | It uses structured outputs | Set `additionalProperties: false` on every object in the schema. Claude rejects a schema without it |
| Token limit | Only `max_tokens` | `max_completion_tokens` is also available for `openai-compatible` and `groq` | Use it for OpenAI reasoning models. Set one limit, not both |
| Case-insensitive `regex` | An uppercase letter in the pattern could never match | Upper and lower case match each other | Review `regex` assertions with `case_sensitive: false`, above all negated ones: they can now fail where they passed by mistake |
| `.env` | Every variable in the file was loaded | Only provider keys and Driftgate settings are loaded | See [the `.env` file](../README.md#the-env-file) |
| GitHub Action | Read `.env` | Does not read `.env` | Pass settings through the workflow |
