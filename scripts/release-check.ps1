param(
  [string]$OutputDir = ".release-check"
)

$ErrorActionPreference = "Stop"

$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

New-Item -ItemType Directory -Force $OutputDir | Out-Null
$outputRoot = (Resolve-Path $OutputDir).Path
$OutputDir = Join-Path $outputRoot ([guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory $OutputDir | Out-Null
$cache = Join-Path $outputRoot "go-cache"
New-Item -ItemType Directory -Force $cache | Out-Null
$env:GOCACHE = (Resolve-Path $cache).Path

function Invoke-Checked {
  param([scriptblock]$Command)
  & $Command
  if ($LASTEXITCODE -ne 0) {
    throw "command failed with exit code $LASTEXITCODE"
  }
}

# Runs a command that is expected to fail, and asserts the exact exit code.
# The command's stderr is captured instead of streamed: under $ErrorActionPreference='Stop'
# a native command writing to stderr terminates the script before the exit code can be
# inspected, which would hide the very failure this check is meant to detect.
function Invoke-ExpectExit {
  param([scriptblock]$Command, [int]$Expected)
  $previous = $ErrorActionPreference
  $ErrorActionPreference = 'Continue'
  try {
    & $Command 2>&1 | Out-Null
  } finally {
    $ErrorActionPreference = $previous
  }
  if ($LASTEXITCODE -ne $Expected) {
    throw "expected exit code $Expected, got $LASTEXITCODE"
  }
}

Invoke-Checked { go test -count=1 -timeout 120s ./... }
Invoke-Checked { go vet ./... }
$binaryName = if ((go env GOOS) -eq 'windows') { 'driftgate.exe' } else { 'driftgate' }
$bin = Join-Path $OutputDir $binaryName
$binPath = $bin
Invoke-Checked { go build -buildvcs=false -o $binPath . }
Invoke-Checked { & $bin version }
Invoke-Checked { & $bin demo }
Invoke-Checked { & $bin demo --output-dir (Join-Path $OutputDir "demo") }

Invoke-ExpectExit { & $bin demo --output-dir (Join-Path $OutputDir "demo") } 2
Invoke-Checked { & $bin validate demo/http-suite.yaml }

# A suite that selects nothing must exit 2, not pass silently.
$emptySuite = Join-Path $OutputDir "empty-suite.yaml"
@'
version: 1
suite_id: release-check-empty
provider: ollama
model: llama3.2
tests:
  - id: only
    name: skipped case
    skip: true
    prompt: "Say hello"
    assertions:
      - type: contains
        value: "hello"
'@ | Set-Content -LiteralPath $emptySuite -Encoding utf8
Invoke-ExpectExit { & $bin validate $emptySuite } 2

Write-Host "release check passed: $OutputDir"

# $LASTEXITCODE still holds the expected-failure exit code from the last native
# command above. Reset it so the script reports success to the calling shell
# (CI uses this exit code to decide whether the step passed).
exit 0
