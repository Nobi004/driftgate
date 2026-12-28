#!/usr/bin/env bash
# Tests for action/run.sh.
#
# run.sh is the entry point every CI consumer uses to run the gate. It carries
# the gate's exit code, the verdict mapping, and the secret handling, none of
# which the Go test suite can reach. These tests drive the script with a stub
# `driftgate` on PATH so each branch is exercised deterministically.
#
# Run from the repository root:
#   bash action/test/run_test.sh

set -uo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../.." && pwd)"
run_script="$repo_root/action/run.sh"

passed=0
failed=0
work_dir="$(mktemp -d)"
trap 'rm -rf "$work_dir"' EXIT

fail() {
  echo "FAIL $1" >&2
  failed=$((failed + 1))
}

pass() {
  echo "PASS $1"
  passed=$((passed + 1))
}

# Runs run.sh with a stub driftgate that exits with $1.
# Usage: run_with_stub <stub_exit_code> [env assignments...]
run_with_stub() {
  local stub_code="$1"
  shift

  local case_dir="$work_dir/case-$RANDOM-$RANDOM"
  mkdir -p "$case_dir/bin" "$case_dir/out"

  cat > "$case_dir/bin/driftgate" <<STUB
#!/usr/bin/env bash
echo "driftgate invoked: \$*"
echo "base url variable: \${DRIFTGATE_BASE_URL-unset}"
exit ${stub_code}
STUB
  chmod +x "$case_dir/bin/driftgate"

  ( cd "$case_dir" \
    && export PATH="$case_dir/bin:$PATH" \
       GITHUB_OUTPUT="$case_dir/out/github_output" \
       GITHUB_ENV="$case_dir/out/github_env" \
       DRIFTGATE_SUITE="suite.yaml" \
       DRIFTGATE_ARTIFACT_DIR="artifacts" \
    && for assignment in "$@"; do export "$assignment"; done \
    && bash "$run_script" > "$case_dir/stdout" 2> "$case_dir/stderr" )
  echo $? > "$case_dir/exit_code"
  echo "$case_dir"
}

# Reads a key from the captured GITHUB_OUTPUT file.
output_value() {
  local case_dir="$1"
  local key="$2"
  if [[ -f "$case_dir/out/github_output" ]]; then
    grep "^${key}=" "$case_dir/out/github_output" | tail -1 | cut -d= -f2-
  fi
}

# ---------------------------------------------------------------- exit codes

test_exit_code_propagation() {
  local name="exit code 0 propagates as 0 with verdict pass"
  local dir; dir="$(run_with_stub 0)"
  local code; code="$(cat "$dir/exit_code")"

  if [[ "$code" != "0" ]]; then fail "$name (exit $code)"; return; fi
  if [[ "$(output_value "$dir" verdict)" != "pass" ]]; then fail "$name (verdict $(output_value "$dir" verdict))"; return; fi
  if [[ "$(output_value "$dir" exit-code)" != "0" ]]; then fail "$name (exit-code output)"; return; fi
  pass "$name"
}

test_failure_maps_to_fail_verdict() {
  local name="exit code 1 maps to verdict fail"
  local dir; dir="$(run_with_stub 1)"
  local code; code="$(cat "$dir/exit_code")"

  if [[ "$code" != "1" ]]; then fail "$name (exit $code)"; return; fi
  if [[ "$(output_value "$dir" verdict)" != "fail" ]]; then fail "$name (verdict $(output_value "$dir" verdict))"; return; fi
  pass "$name"
}

test_error_codes_map_to_error_verdict() {
  local name="exit codes 2 and 3 map to verdict error"
  for expected in 2 3; do
    local dir; dir="$(run_with_stub "$expected")"
    local code; code="$(cat "$dir/exit_code")"

    if [[ "$code" != "$expected" ]]; then fail "$name (exit $code, want $expected)"; return; fi
    if [[ "$(output_value "$dir" verdict)" != "error" ]]; then fail "$name (verdict $(output_value "$dir" verdict))"; return; fi
  done
  pass "$name"
}

test_canceled_maps_to_canceled_verdict() {
  local name="exit code 130 maps to verdict canceled"
  local dir; dir="$(run_with_stub 130)"
  local code; code="$(cat "$dir/exit_code")"

  if [[ "$code" != "130" ]]; then fail "$name (exit $code)"; return; fi
  if [[ "$(output_value "$dir" verdict)" != "canceled" ]]; then fail "$name (verdict $(output_value "$dir" verdict))"; return; fi
  pass "$name"
}

test_unknown_exit_code_maps_to_error() {
  local name="an unmapped exit code maps to verdict error"
  local dir; dir="$(run_with_stub 42)"
  local code; code="$(cat "$dir/exit_code")"

  if [[ "$code" != "42" ]]; then fail "$name (exit $code)"; return; fi
  if [[ "$(output_value "$dir" verdict)" != "error" ]]; then fail "$name (verdict $(output_value "$dir" verdict))"; return; fi
  pass "$name"
}

# ------------------------------------------------------------- artifacts

test_run_artifact_path_is_reported() {
  local name="the run artifact path is reported"
  local dir; dir="$(run_with_stub 0)"
  local value; value="$(output_value "$dir" run-artifact)"

  if [[ "$value" != "artifacts/run.json" ]]; then fail "$name (got '$value')"; return; fi
  pass "$name"
}

test_comparison_artifact_only_with_baseline() {
  local name="the comparison artifact is reported only when a baseline is used"
  local dir; dir="$(run_with_stub 0)"
  if [[ -n "$(output_value "$dir" comparison-artifact)" ]]; then
    fail "$name (reported without a baseline)"; return
  fi

  # Provide a baseline file so the script proceeds past its existence check.
  local case_dir="$dir"
  echo '{}' > "$case_dir/baseline.json"
  ( cd "$case_dir" \
    && PATH="$case_dir/bin:$PATH" \
       GITHUB_OUTPUT="$case_dir/out/github_output" \
       DRIFTGATE_SUITE="suite.yaml" \
       DRIFTGATE_ARTIFACT_DIR="artifacts" \
       DRIFTGATE_BASELINE="baseline.json" \
       bash "$run_script" > /dev/null 2>&1 )

  if [[ "$(output_value "$case_dir" comparison-artifact)" != "artifacts/comparison.json" ]]; then
    fail "$name (got '$(output_value "$case_dir" comparison-artifact)')"; return
  fi
  pass "$name"
}

test_missing_baseline_is_refused() {
  local name="a missing baseline is refused with exit 2"
  local dir; dir="$(run_with_stub 0 DRIFTGATE_BASELINE="does-not-exist.json")"
  local code; code="$(cat "$dir/exit_code")"

  if [[ "$code" != "2" ]]; then fail "$name (exit $code)"; return; fi
  if [[ "$(output_value "$dir" verdict)" != "error" ]]; then fail "$name (verdict $(output_value "$dir" verdict))"; return; fi
  if ! grep -q "baseline not found" "$dir/stderr"; then fail "$name (no diagnostic on stderr)"; return; fi
  pass "$name"
}

# ------------------------------------------------------------- arguments

test_suite_and_artifact_flags_are_passed() {
  local name="the suite and report flags reach the CLI"
  local dir; dir="$(run_with_stub 0)"

  local invoked; invoked="$(grep '^driftgate invoked:' "$dir/stdout")"
  for expected in "run suite.yaml" "--output artifacts/run.json" "--markdown artifacts/run.md" "--junit artifacts/junit.xml"; do
    if [[ "$invoked" != *"$expected"* ]]; then fail "$name (missing '$expected' in: $invoked)"; return; fi
  done
  pass "$name"
}

test_tag_is_passed() {
  local name="the tag filter reaches the CLI"
  local dir; dir="$(run_with_stub 0 DRIFTGATE_TAG="smoke")"
  local invoked; invoked="$(grep '^driftgate invoked:' "$dir/stdout")"

  if [[ "$invoked" != *"--tag smoke"* ]]; then fail "$name (got: $invoked)"; return; fi
  pass "$name"
}

test_extra_args_are_passed() {
  local name="extra arguments reach the CLI"
  local dir; dir="$(run_with_stub 0 DRIFTGATE_EXTRA_ARGS="--timeout 45s --repeat 2")"
  local invoked; invoked="$(grep '^driftgate invoked:' "$dir/stdout")"

  if [[ "$invoked" != *"--timeout 45s"* ]]; then fail "$name (got: $invoked)"; return; fi
  if [[ "$invoked" != *"--repeat 2"* ]]; then fail "$name (got: $invoked)"; return; fi
  pass "$name"
}

test_extra_args_do_not_expand_globs() {
  local name="extra arguments keep a glob character literal"
  local case_dir="$work_dir/glob-case"
  mkdir -p "$case_dir/bin" "$case_dir/out"

  cat > "$case_dir/bin/driftgate" <<'STUB'
#!/usr/bin/env bash
echo "driftgate invoked: $*"
exit 0
STUB
  chmod +x "$case_dir/bin/driftgate"

  # A file that a glob would match. An unquoted expansion would replace the
  # argument with the matching file names.
  echo "expansion" > "$case_dir/secret.txt"

  ( cd "$case_dir" \
    && PATH="$case_dir/bin:$PATH" \
       GITHUB_OUTPUT="$case_dir/out/github_output" \
       DRIFTGATE_SUITE="suite.yaml" \
       DRIFTGATE_ARTIFACT_DIR="artifacts" \
       DRIFTGATE_EXTRA_ARGS="--allow-header-env *.txt" \
       bash "$run_script" > "$case_dir/stdout" 2>&1 )

  local invoked; invoked="$(grep '^driftgate invoked:' "$case_dir/stdout")"
  if [[ "$invoked" != *"--allow-header-env *.txt"* ]]; then
    fail "$name (the glob was expanded: $invoked)"; return
  fi
  pass "$name"
}

test_base_url_is_passed_to_the_cli() {
  local name="the base url reaches the CLI"
  local dir; dir="$(run_with_stub 0 DRIFTGATE_BASE_URL="https://gateway.internal.example.com")"
  local invoked; invoked="$(grep '^driftgate invoked:' "$dir/stdout")"

  if [[ "$invoked" != *"--base-url https://gateway.internal.example.com"* ]]; then
    fail "$name (got: $invoked)"; return
  fi
  pass "$name"
}

test_allowed_header_envs_are_passed_to_the_cli() {
  local name="the allowed header variables reach the CLI"
  local dir; dir="$(run_with_stub 0 DRIFTGATE_ALLOWED_HEADER_ENVS="APP_TOKEN OTHER_TOKEN")"
  local invoked; invoked="$(grep '^driftgate invoked:' "$dir/stdout")"

  if [[ "$invoked" != *"--allow-header-env APP_TOKEN"* ]]; then
    fail "$name (missing APP_TOKEN: $invoked)"; return
  fi
  if [[ "$invoked" != *"--allow-header-env OTHER_TOKEN"* ]]; then
    fail "$name (missing OTHER_TOKEN: $invoked)"; return
  fi
  pass "$name"
}

# --------------------------------------------------------------- secrets

test_extra_args_do_not_expand_globs
test_base_url_is_passed_to_the_cli
test_allowed_header_envs_are_passed_to_the_cli
test_missing_provider_key_env_is_refused() {
  local name="a named but unset provider key variable is refused"
  local dir; dir="$(run_with_stub 0 DRIFTGATE_PROVIDER_KEY_ENV="QA_ABSENT_KEY")"
  local code; code="$(cat "$dir/exit_code")"

  if [[ "$code" != "2" ]]; then fail "$name (exit $code)"; return; fi
  if [[ "$(output_value "$dir" verdict)" != "error" ]]; then fail "$name (verdict $(output_value "$dir" verdict))"; return; fi
  if ! grep -q "QA_ABSENT_KEY" "$dir/stderr"; then fail "$name (variable not named on stderr)"; return; fi
  pass "$name"
}

test_provider_key_env_is_exported() {
  local name="a named provider key variable is exported to the CLI"
  local case_dir="$work_dir/secret-case"
  mkdir -p "$case_dir/bin" "$case_dir/out"

  cat > "$case_dir/bin/driftgate" <<'STUB'
#!/usr/bin/env bash
echo "QA_TEST_SECRET=[${QA_TEST_SECRET:-unset}]"
exit 0
STUB
  chmod +x "$case_dir/bin/driftgate"

  ( cd "$case_dir" \
    && PATH="$case_dir/bin:$PATH" \
       GITHUB_OUTPUT="$case_dir/out/github_output" \
       DRIFTGATE_SUITE="suite.yaml" \
       DRIFTGATE_ARTIFACT_DIR="artifacts" \
       DRIFTGATE_PROVIDER_KEY_ENV="QA_TEST_SECRET" \
       QA_TEST_SECRET="s3cret-value" \
       bash "$run_script" > "$case_dir/stdout" 2>&1 )

  if ! grep -q "QA_TEST_SECRET=\[s3cret-value\]" "$case_dir/stdout"; then
    fail "$name (variable not exported to the CLI)"; return
  fi
  pass "$name"
}

test_api_key_input_is_exported_to_default_variable() {
  local name="an inline api key is exported as DRIFTGATE_API_KEY"
  local case_dir="$work_dir/apikey-case"
  mkdir -p "$case_dir/bin" "$case_dir/out"

  cat > "$case_dir/bin/driftgate" <<'STUB'
#!/usr/bin/env bash
echo "DRIFTGATE_API_KEY=[${DRIFTGATE_API_KEY:-unset}]"
exit 0
STUB
  chmod +x "$case_dir/bin/driftgate"

  ( cd "$case_dir" \
    && PATH="$case_dir/bin:$PATH" \
       GITHUB_OUTPUT="$case_dir/out/github_output" \
       DRIFTGATE_SUITE="suite.yaml" \
       DRIFTGATE_ARTIFACT_DIR="artifacts" \
       DRIFTGATE_API_KEY="inline-value" \
       bash "$run_script" > "$case_dir/stdout" 2>&1 )

  if ! grep -q "DRIFTGATE_API_KEY=\[inline-value\]" "$case_dir/stdout"; then
    fail "$name (key not exported as DRIFTGATE_API_KEY)"; return
  fi
  pass "$name"
}

test_no_key_inputs_leaves_no_key_exported() {
  local name="omitting both key inputs exports no credential"
  local case_dir="$work_dir/nokey-case"
  mkdir -p "$case_dir/bin" "$case_dir/out"

  cat > "$case_dir/bin/driftgate" <<'STUB'
#!/usr/bin/env bash
echo "DRIFTGATE_API_KEY=[${DRIFTGATE_API_KEY:-unset}]"
exit 0
STUB
  chmod +x "$case_dir/bin/driftgate"

  ( cd "$case_dir" \
    && PATH="$case_dir/bin:$PATH" \
       GITHUB_OUTPUT="$case_dir/out/github_output" \
       DRIFTGATE_SUITE="suite.yaml" \
       DRIFTGATE_ARTIFACT_DIR="artifacts" \
       env -u DRIFTGATE_API_KEY bash "$run_script" > "$case_dir/stdout" 2>&1 )

  if ! grep -q "DRIFTGATE_API_KEY=\[unset\]" "$case_dir/stdout"; then
    fail "$name (a credential was exported without a key input)"; return
  fi
  pass "$name"
}

test_env_file_is_turned_off() {
  local name="the .env file is turned off for the gate"
  local case_dir="$work_dir/envfile-case"
  mkdir -p "$case_dir/bin" "$case_dir/out"

  cat > "$case_dir/bin/driftgate" <<'STUB'
#!/usr/bin/env bash
echo "DRIFTGATE_NO_ENV_FILE=[${DRIFTGATE_NO_ENV_FILE:-unset}]"
exit 0
STUB
  chmod +x "$case_dir/bin/driftgate"

  ( cd "$case_dir" \
    && PATH="$case_dir/bin:$PATH" \
       GITHUB_OUTPUT="$case_dir/out/github_output" \
       DRIFTGATE_SUITE="suite.yaml" \
       DRIFTGATE_ARTIFACT_DIR="artifacts" \
       bash "$run_script" > "$case_dir/stdout" 2>&1 )

  if ! grep -q "DRIFTGATE_NO_ENV_FILE=\[1\]" "$case_dir/stdout"; then
    fail "$name ($(cat "$case_dir/stdout"))"; return
  fi
  pass "$name"
}

# The action sets the variable even when the input is empty. v0.3.0 refused an
# HTTP suite then, so only the flag may carry the value.
test_base_url_variable_does_not_reach_the_cli() {
  local name="the base url variable does not reach the CLI"
  local value dir
  for value in "" "https://proxy.example.com"; do
    dir="$(run_with_stub 0 "DRIFTGATE_BASE_URL=$value")"
    if ! grep -qx "base url variable: unset" "$dir/stdout"; then
      fail "$name: input '$value'"
      return
    fi
  done
  pass "$name"
}

test_env_file_is_turned_off
test_exit_code_propagation
test_failure_maps_to_fail_verdict
test_error_codes_map_to_error_verdict
test_canceled_maps_to_canceled_verdict
test_unknown_exit_code_maps_to_error
test_run_artifact_path_is_reported
test_comparison_artifact_only_with_baseline
test_missing_baseline_is_refused
test_suite_and_artifact_flags_are_passed
test_tag_is_passed
test_extra_args_are_passed
test_extra_args_do_not_expand_globs
test_base_url_is_passed_to_the_cli
test_base_url_variable_does_not_reach_the_cli
test_allowed_header_envs_are_passed_to_the_cli
test_missing_provider_key_env_is_refused
test_provider_key_env_is_exported
test_api_key_input_is_exported_to_default_variable
test_no_key_inputs_leaves_no_key_exported

echo
echo "run.sh: $passed passed, $failed failed"
[[ "$failed" -eq 0 ]]
