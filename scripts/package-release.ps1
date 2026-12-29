param(
  [Parameter(Mandatory=$true)][ValidatePattern('^v[0-9]+\.[0-9]+\.[0-9]+(-[A-Za-z0-9.-]+)?$')][string]$Version,
  [Parameter(Mandatory=$true)][ValidatePattern('^[a-f0-9]{40}(-dirty)?$')][string]$Commit,
  [string]$OutputDir = '.release-check/packages',
  # Builds for GOOS and GOARCH without running the program. The evidence says so.
  [switch]$WithoutNativeTest
)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Push-Location $root
$oldBinary = $env:DRIFTGATE_TEST_BINARY
$oldCGO = $env:CGO_ENABLED
try {
  function Invoke-Checked {
    param([scriptblock]$Command)
    & $Command
    if ($LASTEXITCODE -ne 0) { throw "command failed: $LASTEXITCODE" }
  }
  $targetOS = go env GOOS
  $targetArch = go env GOARCH
  if (-not $WithoutNativeTest -and ($targetOS -ne (go env GOHOSTOS) -or $targetArch -ne (go env GOHOSTARCH))) { throw 'Packaging requires native execution on the target OS/architecture' }
  $name = "driftgate-$Version-$targetOS-$targetArch"
  $dir = Join-Path $OutputDir $name
  if (Test-Path -LiteralPath $dir) { throw "Refusing to overwrite $dir" }
  New-Item -ItemType Directory -Path $dir | Out-Null
  $dir = (Resolve-Path $dir).Path
  $stage = Join-Path $dir 'stage'
  $extract = Join-Path $dir 'verified'
  New-Item -ItemType Directory -Path $stage,$extract | Out-Null
  $binaryName = if ($targetOS -eq 'windows') { 'driftgate.exe' } else { 'driftgate' }
  $date = [DateTime]::UtcNow.ToString('yyyy-MM-ddTHH:mm:ssZ')
  $sourceFiles = @(Get-Item main.go,go.mod,go.sum) + @(Get-ChildItem cmd,internal -Recurse -Filter '*.go')
  $sourceLines = $sourceFiles | Sort-Object FullName | ForEach-Object {
    $relative = $_.FullName.Substring($root.Length + 1).Replace('\','/')
    "$((Get-FileHash -LiteralPath $_.FullName -Algorithm SHA256).Hash.ToLowerInvariant())  $relative"
  }
  $sourceLines | Set-Content -LiteralPath (Join-Path $dir 'source-manifest.txt') -Encoding ascii
  $sourceDigest = (Get-FileHash -LiteralPath (Join-Path $dir 'source-manifest.txt') -Algorithm SHA256).Hash.ToLowerInvariant()
  $env:CGO_ENABLED = '0'
  $flags = "-X github.com/nobi004/driftgate/cmd.version=$Version -X github.com/nobi004/driftgate/cmd.commit=$Commit -X github.com/nobi004/driftgate/cmd.date=$date"
  Invoke-Checked { go build -buildvcs=false -trimpath -ldflags $flags -o (Join-Path $stage $binaryName) . }
  Copy-Item -LiteralPath LICENSE, THIRD_PARTY_NOTICES.txt -Destination $stage
  if ($targetOS -eq 'windows') {
    $archive = Join-Path $dir "$name.zip"
    Compress-Archive -Path (Join-Path $stage '*') -DestinationPath $archive
    Expand-Archive -LiteralPath $archive -DestinationPath $extract
  } else {
    $archive = Join-Path $dir "$name.tar.gz"
    Invoke-Checked { tar -czf $archive -C $stage $binaryName LICENSE THIRD_PARTY_NOTICES.txt }
    Invoke-Checked { tar -xzf $archive -C $extract }
  }
  $packaged = Join-Path $extract $binaryName
  if ($WithoutNativeTest) {
    $metadata = go version -m $packaged
    $text = [Text.Encoding]::GetEncoding(28591).GetString([IO.File]::ReadAllBytes($packaged))
    if ($LASTEXITCODE -ne 0 -or $metadata -notcontains "`tbuild`tGOOS=$targetOS" -or $metadata -notcontains "`tbuild`tGOARCH=$targetArch" -or
      -not $text.Contains($Version) -or -not $text.Contains($Commit)) { throw 'Packaged binary metadata mismatch' }
    foreach ($file in 'LICENSE', 'THIRD_PARTY_NOTICES.txt') {
      if ((Get-FileHash -LiteralPath $file).Hash -ne (Get-FileHash -LiteralPath (Join-Path $extract $file)).Hash) { throw "The archive has a different $file" }
    }
    $metadata = "$($metadata[0] -replace '^.*: ') $targetOS/$targetArch"
    $nativeTest = 'not run'
  } else {
    $env:DRIFTGATE_TEST_BINARY = $packaged
    $metadata = & $packaged version
    if ($LASTEXITCODE -ne 0 -or ($metadata -join ' ') -notmatch [regex]::Escape($Version) -or ($metadata -join ' ') -notmatch [regex]::Escape($Commit)) { throw 'Packaged binary metadata mismatch' }
    Invoke-Checked { go test -count=1 -timeout 120s -v ./e2e }
    $nativeTest = 'passed'
  }
  $hash = (Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash.ToLowerInvariant()
  "$hash  $(Split-Path -Leaf $archive)" | Set-Content -LiteralPath (Join-Path $dir "checksums-$targetOS-$targetArch.txt") -Encoding ascii
  [ordered]@{
    version=$Version; commit=$Commit; date=$date; os=$targetOS; arch=$targetArch
    archive=(Split-Path -Leaf $archive); sha256=$hash; native_e2e=$nativeTest
    provider_verification='see docs/RELEASE_CHECKLIST.md for the live provider matrix'
    metadata=($metadata -join ' '); source_manifest_sha256=$sourceDigest
  } | ConvertTo-Json | Set-Content -LiteralPath (Join-Path $dir "evidence-$targetOS-$targetArch.json") -Encoding ascii
  Write-Host "Packaged $archive (native test: $nativeTest)"
} finally {
  $env:DRIFTGATE_TEST_BINARY = $oldBinary
  $env:CGO_ENABLED = $oldCGO
  Pop-Location
}
