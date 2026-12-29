# Collects the verified package of every target into one folder and writes
# SHA256SUMS. It stops if a target is missing or a package does not match. Only a
# prerelease may include the darwin-arm64 archive without a native test.
param(
  [Parameter(Mandatory = $true)][string]$PackageDir,
  [Parameter(Mandatory = $true)][string]$OutputDir,
  [Parameter(Mandatory = $true)][string]$Version,
  [Parameter(Mandatory = $true)][string]$Commit
)
$ErrorActionPreference = 'Stop'

New-Item -ItemType Directory $OutputDir | Out-Null
$files = @(Get-ChildItem -LiteralPath $PackageDir -Recurse -File)
$checksums = foreach ($target in 'linux-amd64', 'linux-arm64', 'darwin-amd64', 'darwin-arm64', 'windows-amd64') {
  $evidence = @($files | Where-Object Name -eq "evidence-$target.json")
  if ($evidence.Count -ne 1) { throw "Expected one verified package for $target, found $($evidence.Count)" }
  $record = Get-Content -LiteralPath $evidence[0].FullName -Raw | ConvertFrom-Json
  if ($record.commit -ne $Commit -or $record.version -ne $Version) { throw "Evidence mismatch for $target" }
  if ($record.native_e2e -ne 'passed') {
    if ($target -ne 'darwin-arm64' -or $record.native_e2e -ne 'not run' -or $Version -notmatch '-') { throw "$target was not tested on its own platform" }
    Write-Host "::warning::$target was built but not tested on its own platform"
  }
  $archive = @($files | Where-Object Name -eq $record.archive)
  if ($archive.Count -ne 1) { throw "Expected one archive for $target, found $($archive.Count)" }
  if ((Get-FileHash -LiteralPath $archive[0].FullName -Algorithm SHA256).Hash.ToLowerInvariant() -ne $record.sha256) { throw "Checksum mismatch for $target" }
  Copy-Item -LiteralPath $archive[0].FullName, $evidence[0].FullName -Destination $OutputDir
  "$($record.sha256)  $($record.archive)"
}
$checksums | Sort-Object | Set-Content (Join-Path $OutputDir 'SHA256SUMS') -Encoding ascii
Write-Host "Assembled $($checksums.Count) targets for $Version"
