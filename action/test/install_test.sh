#!/usr/bin/env bash
# Tests for action/install.sh.
#
# install.sh downloads a pinned release and verifies its checksum before use.
# The script must refuse anything that is not an exact release, and must fail
# rather than continue with an unverified binary. The download itself is not
# exercised here; these tests cover the decision logic that guards it.
#
# Run from the repository root:
#   bash action/test/install_test.sh

set -uo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../.." && pwd)"
install_script="$repo_root/action/install.sh"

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

# Runs install.sh with the given BASEPLUMB_VERSION and captures the exit code.
# The script fails before any network access when the version is rejected, so
# these cases are safe to run offline.
run_install() {
  local version="$1"
  local case_dir="$work_dir/case-$RANDOM-$RANDOM"
  mkdir -p "$case_dir"

  ( cd "$case_dir" \
    && RUNNER_TEMP="$case_dir/runner" \
       BASEPLUMB_VERSION="$version" \
       BASEPLUMB_REPO="owner/repo-that-does-not-exist" \
       bash "$install_script" > "$case_dir/stdout" 2> "$case_dir/stderr" )
  echo $? > "$case_dir/exit_code"
  echo "$case_dir"
}

# ------------------------------------------------------- version pinning

test_rejects_branch_names() {
  local name="install.sh rejects a branch name as the version"
  for version in main master develop latest HEAD; do
    local dir; dir="$(run_install "$version")"
    local code; code="$(cat "$dir/exit_code")"

    if [[ "$code" != "2" ]]; then fail "$name ($version gave exit $code)"; return; fi
    if ! grep -q "must be an exact release" "$dir/stderr"; then
      fail "$name ($version gave no diagnostic)"; return
    fi
  done
  pass "$name"
}

test_rejects_malformed_versions() {
  local name="install.sh rejects a malformed version"
  for version in "v0.2" "v0.2.0.1" "v1" "0.2.0" "v0.2.0-" "release-1"; do
    local dir; dir="$(run_install "$version")"
    local code; code="$(cat "$dir/exit_code")"

    if [[ "$code" != "2" ]]; then fail "$name ($version gave exit $code)"; return; fi
  done
  pass "$name"
}

test_accepts_exact_release_versions() {
  local name="install.sh accepts an exact release version"
  # A valid version proceeds past the pinning check and fails later on the
  # network fetch, which is a different exit code than the pinning refusal.
  for version in "v0.4.0" "v1.0.0" "v0.4.0-rc.2" "v0.10.0"; do
    local dir; dir="$(run_install "$version")"
    local code; code="$(cat "$dir/exit_code")"

    if [[ "$code" == "2" ]]; then
      fail "$name ($version was rejected by the pinning check)"; return
    fi
  done
  pass "$name"
}

test_explains_releases_under_the_old_name() {
  local name="install.sh explains a release published under the old name"
  for version in "v0.2.0" "v0.3.0-rc.1" "v0.4.0-rc.1"; do
    local dir; dir="$(run_install "$version")"
    local code; code="$(cat "$dir/exit_code")"

    if [[ "$code" != "2" ]] || ! grep -q "published as DriftGate" "$dir/stderr"; then
      fail "$name ($version gave exit $code)"; return
    fi
  done
  pass "$name"
}

test_requires_a_version() {
  local name="install.sh fails when no version is supplied"
  local case_dir="$work_dir/case-$RANDOM-$RANDOM"
  mkdir -p "$case_dir"

  ( cd "$case_dir" \
    && RUNNER_TEMP="$case_dir/runner" \
       env -u BASEPLUMB_VERSION \
       bash "$install_script" > "$case_dir/stdout" 2> "$case_dir/stderr" )
  local code=$?

  if [[ "$code" == "0" ]]; then fail "$name (exited 0)"; return; fi
  if ! grep -q "BASEPLUMB_VERSION is required" "$case_dir/stderr"; then
    fail "$name (no diagnostic on stderr)"; return
  fi
  pass "$name"
}

test_rejects_branch_names
test_rejects_malformed_versions
test_accepts_exact_release_versions
test_explains_releases_under_the_old_name
test_requires_a_version

echo
echo "install.sh: $passed passed, $failed failed"
[[ "$failed" -eq 0 ]]
