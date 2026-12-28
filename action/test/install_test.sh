#!/usr/bin/env bash
# Tests for action/install.sh.
#
# install.sh downloads a pinned release and verifies its checksum before use.
# The script must refuse anything that is not an exact release, and must fail
# rather than continue with an unverified binary. The download is
# replaced by local files; these tests cover the decisions that guard it.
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

# Runs install.sh with the given DRIFTGATE_VERSION and captures the exit code.
# The script fails before any network access when the version is rejected, so
# these cases are safe to run offline.
run_install() {
  local version="$1"
  local case_dir="$work_dir/case-$RANDOM-$RANDOM"
  mkdir -p "$case_dir"

  ( cd "$case_dir" \
    && RUNNER_TEMP="$case_dir/runner" \
       DRIFTGATE_VERSION="$version" \
       DRIFTGATE_REPO="owner/repo-that-does-not-exist" \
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
  for version in "v0.2.0" "v1.0.0" "v0.3.0-rc.1"; do
    local dir; dir="$(run_install "$version")"
    local code; code="$(cat "$dir/exit_code")"

    if [[ "$code" == "2" ]]; then
      fail "$name ($version was rejected by the pinning check)"; return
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
       env -u DRIFTGATE_VERSION \
       bash "$install_script" > "$case_dir/stdout" 2> "$case_dir/stderr" )
  local code=$?

  if [[ "$code" == "0" ]]; then fail "$name (exited 0)"; return; fi
  if ! grep -q "DRIFTGATE_VERSION is required" "$case_dir/stderr"; then
    fail "$name (no diagnostic on stderr)"; return
  fi
  pass "$name"
}

# ------------------------------------------------------------- provenance

# Runs install.sh against a local archive, with stubs for the network and for gh.
# The stub program leaves a file named "ran", so a test can tell that it started.
# Usage: run_download <gh_exit_code> <tamper|intact> [env assignments...]
run_download() {
  local gh_code="$1" archive="$2"
  shift 2
  local case_dir="$work_dir/case-$RANDOM-$RANDOM"
  local asset="driftgate-v0.4.0-linux-amd64.tar.gz"
  mkdir -p "$case_dir/bin" "$case_dir/release" "$case_dir/program"

  printf '#!/usr/bin/env bash\ntouch "%s/ran"\n' "$case_dir" > "$case_dir/program/driftgate"
  chmod +x "$case_dir/program/driftgate"
  tar -czf "$case_dir/release/$asset" -C "$case_dir/program" driftgate
  ( cd "$case_dir/release" && sha256sum "$asset" | sed 's/ \*/  /' > SHA256SUMS )
  if [[ "$archive" == "tamper" ]]; then echo changed >> "$case_dir/release/$asset"; fi

  cat > "$case_dir/bin/curl" <<STUB
#!/usr/bin/env bash
for argument in "\$@"; do
  case "\$argument" in https://*) url="\$argument" ;; esac
  output="\$argument"
done
cp "$case_dir/release/\${url##*/}" "\$output"
STUB
  cat > "$case_dir/bin/gh" <<STUB
#!/usr/bin/env bash
echo "\$*" > "$case_dir/gh_arguments"
exit $gh_code
STUB
  cat > "$case_dir/bin/uname" <<'STUB'
#!/usr/bin/env bash
if [[ "$1" == "-m" ]]; then echo x86_64; else echo Linux; fi
STUB
  chmod +x "$case_dir/bin/"*

  ( cd "$case_dir" \
    && export PATH="$case_dir/bin:$PATH" RUNNER_TEMP="$case_dir/runner" \
       DRIFTGATE_VERSION="v0.4.0" \
       GITHUB_PATH="$case_dir/github_path" GITHUB_ENV="$case_dir/github_env" \
    && for assignment in "$@"; do export "$assignment"; done \
    && bash "$install_script" > "$case_dir/stdout" 2> "$case_dir/stderr" )
  echo $? > "$case_dir/exit_code"
  echo "$case_dir"
}

test_installs_a_verified_archive() {
  local name="install.sh installs an archive with a valid build record"
  local dir; dir="$(run_download 0 intact)"
  if [[ "$(cat "$dir/exit_code")" != "0" || ! -e "$dir/ran" ]]; then
    fail "$name: $(cat "$dir/stderr")"; return
  fi
  # A build from another repository, workflow, branch or tag must not pass.
  local flag
  for flag in "--repo Nobi004/driftgate" \
    "--signer-workflow Nobi004/driftgate/.github/workflows/release-build.yml" \
    "--source-ref refs/tags/v0.4.0" "--deny-self-hosted-runners"; do
    if ! grep -qF -- "$flag" "$dir/gh_arguments"; then fail "$name: missing $flag"; return; fi
  done
  pass "$name"
}

test_refuses_a_tampered_archive() {
  local name="install.sh refuses a tampered archive"
  local dir; dir="$(run_download 0 tamper)"
  if [[ "$(cat "$dir/exit_code")" == "0" || -e "$dir/ran" ]]; then fail "$name"; return; fi
  pass "$name"
}

test_refuses_without_a_build_record() {
  local name="install.sh refuses an archive without a valid build record"
  local code setting dir
  # 1: no valid record. 127: gh is not installed.
  for code in 1 127; do
    for setting in "" "true" "no"; do
      dir="$(run_download "$code" intact "DRIFTGATE_VERIFY_PROVENANCE=$setting")"
      if [[ "$(cat "$dir/exit_code")" != "3" || -e "$dir/ran" || -s "$dir/github_path" ]]; then
        fail "$name (gh exit $code, setting '$setting')"; return
      fi
    done
  done
  pass "$name"
}

test_check_can_be_turned_off() {
  local name="install.sh skips the build record only when told to"
  local dir; dir="$(run_download 1 intact "DRIFTGATE_VERIFY_PROVENANCE=false")"
  if [[ "$(cat "$dir/exit_code")" != "0" || ! -e "$dir/ran" ]]; then fail "$name"; return; fi
  if ! grep -q "::warning::" "$dir/stdout"; then fail "$name: no warning"; return; fi
  dir="$(run_download 0 tamper "DRIFTGATE_VERIFY_PROVENANCE=false")"
  if [[ "$(cat "$dir/exit_code")" == "0" || -e "$dir/ran" ]]; then fail "$name: checksum was skipped too"; return; fi
  pass "$name"
}

test_rejects_branch_names
test_rejects_malformed_versions
test_accepts_exact_release_versions
test_requires_a_version
test_installs_a_verified_archive
test_refuses_a_tampered_archive
test_refuses_without_a_build_record
test_check_can_be_turned_off

echo
echo "install.sh: $passed passed, $failed failed"
[[ "$failed" -eq 0 ]]
