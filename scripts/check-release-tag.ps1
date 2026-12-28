# Checks a release tag before anything is built, and writes the version and the
# path of its release notes to $GITHUB_OUTPUT.
param([Parameter(Mandatory = $true)][string]$Tag)
$ErrorActionPreference = 'Stop'

$number = '(0|[1-9][0-9]*)'
if ($Tag -cnotmatch "^v$number\.$number\.$number(-rc\.[1-9][0-9]*)?\z") {
  throw "Tag '$Tag' is not a release name. Use vX.Y.Z or vX.Y.Z-rc.N, for example v0.4.0-rc.2."
}
$notes = "docs/releases/v$($Matches[1]).$($Matches[2])-release-notes.md"
if (-not (Test-Path -LiteralPath (Join-Path (Split-Path -Parent $PSScriptRoot) $notes))) {
  throw "Tag '$Tag' has no release notes. Add $notes first."
}
if ($env:GITHUB_OUTPUT) {
  "version=$Tag", "notes=$notes" | Out-File -LiteralPath $env:GITHUB_OUTPUT -Append -Encoding ascii
}
Write-Host "Release $Tag uses $notes"
