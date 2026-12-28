#!/usr/bin/env bash
# Installs a pinned DriftGate release. It verifies the checksum and the signed
# build record before the program runs.
#
# The release archive and SHA256SUMS are fetched from the same GitHub release.
# The script fails rather than continuing with an unverified binary.
set -euo pipefail

version="${DRIFTGATE_VERSION:?DRIFTGATE_VERSION is required}"
repo="${DRIFTGATE_REPO:-Nobi004/driftgate}"
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

if [[ ! "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.-]+)?$ ]]; then
  echo "::error::DRIFTGATE_VERSION must be an exact release like v0.4.0, got '$version'" >&2
  exit 2
fi

os="$(uname -s | tr '[:upper:]' '[:lower:]')"
case "$os" in
  linux)   os="linux" ;;
  darwin)  os="darwin" ;;
  mingw*|msys*|cygwin*) os="windows" ;;
  *) echo "::error::unsupported operating system '$os'" >&2; exit 2 ;;
esac

arch="$(uname -m)"
case "$arch" in
  x86_64|amd64) arch="amd64" ;;
  arm64|aarch64) arch="arm64" ;;
  *) echo "::error::unsupported architecture '$arch'" >&2; exit 2 ;;
esac

if [[ "$os" == "windows" ]]; then
  asset="driftgate-${version}-${os}-${arch}.zip"
else
  asset="driftgate-${version}-${os}-${arch}.tar.gz"
fi

base="https://github.com/${repo}/releases/download/${version}"
install_dir="${RUNNER_TEMP:-/tmp}/driftgate-${version}"
mkdir -p "$install_dir"
cd "$install_dir"

echo "Downloading ${asset} from ${base}"
curl --fail --location --proto '=https' --tlsv1.2 --retry 3 --retry-delay 2 \
  "${base}/${asset}" -o "$asset"
curl --fail --location --proto '=https' --tlsv1.2 --retry 3 --retry-delay 2 \
  "${base}/SHA256SUMS" -o SHA256SUMS

awk -v asset="$asset" '$2 == asset {print}' SHA256SUMS > selected.sha256
if [[ "$(wc -l < selected.sha256)" -ne 1 ]]; then
  echo "::error::expected exactly one checksum entry for ${asset}, found $(wc -l < selected.sha256)" >&2
  exit 3
fi

if command -v sha256sum >/dev/null 2>&1; then
  sha256sum -c selected.sha256
elif command -v shasum >/dev/null 2>&1; then
  expected="$(awk '{print $1}' selected.sha256)"
  actual="$(shasum -a 256 "$asset" | awk '{print $1}')"
  if [[ "$expected" != "$actual" ]]; then
    echo "::error::checksum mismatch for ${asset}" >&2
    exit 3
  fi
else
  echo "::error::no sha256sum or shasum available to verify the download" >&2
  exit 3
fi

# Only the exact value "false" turns this off, so a typing error keeps it on.
if [[ "${DRIFTGATE_VERIFY_PROVENANCE:-true}" == "false" ]]; then
  echo "::warning::The build record of DriftGate ${version} was not checked, because verify-provenance is false."
elif ! bash "$script_dir/verify.sh" "$asset" "refs/tags/${version}"; then
  echo "::error::could not verify where ${asset} was built, so it was not installed. This needs the GitHub CLI (gh) and a release from v0.4.0 on." >&2
  exit 3
fi

if [[ "$os" == "windows" ]]; then
  unzip -o "$asset" >/dev/null
else
  tar -xzf "$asset"
fi

binary="$install_dir/driftgate"
if [[ "$os" == "windows" ]]; then
  binary="$install_dir/driftgate.exe"
fi

if [[ ! -x "$binary" ]]; then
  echo "::error::extracted archive did not contain an executable at ${binary}" >&2
  exit 3
fi

chmod +x "$binary"
"$binary" version
echo "$install_dir" >> "${GITHUB_PATH:-/dev/null}"
echo "DRIFTGATE_BIN=$binary" >> "${GITHUB_ENV:-/dev/null}"
echo "Installed DriftGate ${version} for ${os}/${arch}"
