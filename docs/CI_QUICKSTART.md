# CI with a Pinned DriftGate Release

This recipe uses `v0.4.0`. You can replace it with a later published version that you reviewed. Commit that choice.

First run a representative suite locally and accept its passing live artifact:

```bash
driftgate validate .driftgate/suite.yaml
driftgate run .driftgate/suite.yaml --output artifacts/initial.json
driftgate baseline accept artifacts/initial.json --path .driftgate/baseline.json
```

Review and commit the suite and baseline. This repository ignores `.driftgate/` by default; use a tracked project-specific location or deliberately adjust that ignore rule. Treat assertions, policies, and baselines as reviewed release configuration. A failing candidate must never approve itself.

Example for trusted main-branch code against your HTTPS application endpoint:

```yaml
name: AI release gate
on:
  push:
    branches: [main]
  workflow_dispatch:
permissions:
  contents: read
jobs:
  gate:
    runs-on: ubuntu-24.04
    timeout-minutes: 10
    env:
      DRIFTGATE_VERSION: v0.4.0
      DRIFTGATE_NO_ENV_FILE: "1" # read settings from the workflow only
    steps:
      - uses: actions/checkout@v7
      - name: Install reviewed release
        shell: bash
        env:
          GH_TOKEN: ${{ github.token }}
        run: |
          set -euo pipefail
          asset="driftgate-${DRIFTGATE_VERSION}-linux-amd64.tar.gz"
          base="https://github.com/nobi004/driftgate/releases/download/${DRIFTGATE_VERSION}"
          mkdir -p "$RUNNER_TEMP/driftgate"
          cd "$RUNNER_TEMP/driftgate"
          curl --fail --location --proto '=https' --tlsv1.2 "$base/$asset" -o "$asset"
          curl --fail --location --proto '=https' --tlsv1.2 "$base/SHA256SUMS" -o SHA256SUMS
          awk -v asset="$asset" '$2 == asset {print}' SHA256SUMS > selected.sha256
          test "$(wc -l < selected.sha256)" -eq 1
          sha256sum -c selected.sha256
          # Stop unless this repository's release workflow built the archive.
          gh attestation verify "$asset" \
            --repo Nobi004/driftgate \
            --signer-workflow Nobi004/driftgate/.github/workflows/release-build.yml \
            --source-ref "refs/tags/$DRIFTGATE_VERSION"
          tar -xzf "$asset"
          ./driftgate version
          echo "$RUNNER_TEMP/driftgate" >> "$GITHUB_PATH"
      - name: Validate offline
        run: driftgate validate .driftgate/suite.yaml
      - name: Gate candidate
        run: >-
          driftgate run .driftgate/suite.yaml
          --compare .driftgate/baseline.json
          --output artifacts/run.json
          --markdown artifacts/run.md
          --junit artifacts/junit.xml
          --compare-output artifacts/comparison.json
        env:
          DRIFTGATE_APP_TOKEN: ${{ secrets.APP_API_TOKEN }}
      - uses: actions/upload-artifact@v7
        if: always()
        with:
          name: driftgate-reports
          path: artifacts/
          if-no-files-found: warn
          retention-days: 7
```

Store the token as the secret `APP_API_TOKEN`, and set `env: DRIFTGATE_APP_TOKEN` on the header in the suite, as in the [HTTP example](examples/http-application-suite.yaml). A suite may read only variables that start with `DRIFTGATE_`; to use another name, pass `--allow-header-env NAME` to both `validate` and `run`. `validate` does not check that the variable has a value; without one, `run` sends no request and exits 3. Local fixtures and offline validation need no hosted provider keys. An assertion/comparison failure remains a failed job; report upload does not turn it green.

GitHub gives no secrets to a pull request from a fork, so this gate cannot run on one. Run offline validation there and the gate after the merge. See [forks](../README.md#pull-requests-from-forks). Do not use `pull_request_target` to execute PR code with secrets. A protected predeployment workflow can run the secret-backed gate after review. Require review for baseline, suite policy, and workflow changes; the CLI cannot enforce repository ownership policies.

When a model or endpoint changes intentionally, review an explicit `--allow-target-change` comparison before accepting a replacement baseline. Changed assertions, repeat counts, and policies need separate reviewed baseline approval.
