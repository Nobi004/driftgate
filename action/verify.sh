#!/usr/bin/env bash
# Checks the signed build record of a release archive.
#
# Usage: verify.sh ARCHIVE GIT_REF
#
# The checksum file comes from the same release as the archive, so it shows only
# that the download is intact. The build record is signed by GitHub. It must name
# this repository, its release workflow and the given ref. A rehearsal is built
# from a branch, so it never passes as a release.
set -euo pipefail

repo="${DRIFTGATE_REPO:-Nobi004/driftgate}"

gh attestation verify "$1" \
  --repo "$repo" \
  --signer-workflow "$repo/.github/workflows/release-build.yml" \
  --source-ref "$2" \
  --deny-self-hosted-runners
