#!/usr/bin/env bash
# Runs the DriftGate gate and records the verdict for later steps.
#
# The gate's exit code is preserved: a failed assertion, an incompatible
# baseline, and a provider error must all fail the job. The verdict is written
# to the step output instead of being signalled by the exit code alone.
set -uo pipefail

suite="${DRIFTGATE_SUITE:-.driftgate/suite.yaml}"
baseline="${DRIFTGATE_BASELINE:-}"
artifact_dir="${DRIFTGATE_ARTIFACT_DIR:-artifacts}"
tag="${DRIFTGATE_TAG:-}"
extra_args="${DRIFTGATE_EXTRA_ARGS:-}"
api_key="${DRIFTGATE_API_KEY:-}"
provider_key_env="${DRIFTGATE_PROVIDER_KEY_ENV:-}"

mkdir -p "$artifact_dir"

args=(
  run "$suite"
  --output "${artifact_dir}/run.json"
  --markdown "${artifact_dir}/run.md"
  --junit "${artifact_dir}/junit.xml"
)

if [[ -n "$baseline" ]]; then
  if [[ ! -f "$baseline" ]]; then
    echo "::error::baseline not found: ${baseline}" >&2
    echo "exit-code=2" >> "${GITHUB_OUTPUT:-/dev/null}"
    echo "verdict=error" >> "${GITHUB_OUTPUT:-/dev/null}"
    exit 2
  fi
  args+=(--compare "$baseline" --compare-output "${artifact_dir}/comparison.json")
fi

if [[ -n "$tag" ]]; then
  args+=(--tag "$tag")
fi

if [[ -n "$extra_args" ]]; then
  # Word splitting is intended: extra args is a list of CLI arguments.
  # shellcheck disable=SC2206
  args+=($extra_args)
fi

# Export the provider key only when the caller named an environment variable
# to read it from. A workflow that must not expose secrets to untrusted code
# should omit both key inputs entirely.
if [[ -n "$provider_key_env" ]]; then
  if [[ -z "${!provider_key_env:-}" ]]; then
    echo "::error::environment variable ${provider_key_env} is not set" >&2
    echo "exit-code=2" >> "${GITHUB_OUTPUT:-/dev/null}"
    echo "verdict=error" >> "${GITHUB_OUTPUT:-/dev/null}"
    exit 2
  fi
  export "$provider_key_env"
fi
if [[ -n "$api_key" ]]; then
  export "${provider_key_env:-DRIFTGATE_API_KEY}"="$api_key"
fi

set +e
driftgate "${args[@]}"
code=$?
set -e

verdict="pass"
case "$code" in
  0) verdict="pass" ;;
  1) verdict="fail" ;;
  2) verdict="error" ;;
  3) verdict="error" ;;
  130) verdict="canceled" ;;
  *) verdict="error" ;;
esac

echo "verdict=${verdict}" >> "${GITHUB_OUTPUT:-/dev/null}"
echo "exit-code=${code}" >> "${GITHUB_OUTPUT:-/dev/null}"
echo "run-artifact=${artifact_dir}/run.json" >> "${GITHUB_OUTPUT:-/dev/null}"
if [[ -n "$baseline" ]]; then
  echo "comparison-artifact=${artifact_dir}/comparison.json" >> "${GITHUB_OUTPUT:-/dev/null}"
fi

exit "$code"
