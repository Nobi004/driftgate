# CI with a Pinned Baseplumb Release

Use this recipe after the selected release assets are published and verified. `v0.4.0` below is an example, not a claim that it is published. Replace it with the reviewed published version and commit that choice. Releases before v0.4.0 use the DriftGate name, so this recipe does not work with them.

First run a representative suite locally and accept its passing live artifact:

```bash
baseplumb validate .baseplumb/suite.yaml
baseplumb run .baseplumb/suite.yaml --output artifacts/initial.json
baseplumb baseline accept artifacts/initial.json --path .baseplumb/baseline.json
```

Review and commit the suite and baseline. This repository ignores `.baseplumb/` by default; use a tracked project-specific location or deliberately adjust that ignore rule. Treat assertions, policies, and baselines as reviewed release configuration. A failing candidate must never approve itself.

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
      BASEPLUMB_VERSION: v0.4.0
      BASEPLUMB_NO_ENV_FILE: "1" # read settings from the workflow only
    steps:
      - uses: actions/checkout@v4
      - name: Install reviewed release
        shell: bash
        run: |
          set -euo pipefail
          asset="baseplumb-${BASEPLUMB_VERSION}-linux-amd64.tar.gz"
          base="https://github.com/nobi004/baseplumb/releases/download/${BASEPLUMB_VERSION}"
          mkdir -p "$RUNNER_TEMP/baseplumb"
          cd "$RUNNER_TEMP/baseplumb"
          curl --fail --location --proto '=https' --tlsv1.2 "$base/$asset" -o "$asset"
          curl --fail --location --proto '=https' --tlsv1.2 "$base/SHA256SUMS" -o SHA256SUMS
          awk -v asset="$asset" '$2 == asset {print}' SHA256SUMS > selected.sha256
          test "$(wc -l < selected.sha256)" -eq 1
          sha256sum -c selected.sha256
          tar -xzf "$asset"
          ./baseplumb version
          echo "$RUNNER_TEMP/baseplumb" >> "$GITHUB_PATH"
      - name: Validate offline
        run: baseplumb validate .baseplumb/suite.yaml
      - name: Gate candidate
        run: >-
          baseplumb run .baseplumb/suite.yaml
          --compare .baseplumb/baseline.json
          --output artifacts/run.json
          --markdown artifacts/run.md
          --junit artifacts/junit.xml
          --compare-output artifacts/comparison.json
        env:
          APP_API_TOKEN: ${{ secrets.APP_API_TOKEN }}
      - uses: actions/upload-artifact@v4
        if: always()
        with:
          name: baseplumb-reports
          path: artifacts/
          if-no-files-found: warn
          retention-days: 7
```

Configure `APP_API_TOKEN` through your CI secret store and reference it in the suite's HTTP header configuration. Local fixtures and offline validation need no hosted provider keys. An assertion/comparison failure remains a failed job; report upload does not turn it green.

For pull requests from untrusted contributors, run offline validation or fixtures without secrets. Do not use `pull_request_target` to execute PR code with secrets. A protected predeployment workflow can run the secret-backed gate after review. Require review for baseline, suite policy, and workflow changes; the CLI cannot enforce repository ownership policies.

When a model or endpoint changes intentionally, review an explicit `--allow-target-change` comparison before accepting a replacement baseline. Changed assertions, repeat counts, and policies need separate reviewed baseline approval.
