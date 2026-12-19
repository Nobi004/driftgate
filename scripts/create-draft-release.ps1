param(
  [Parameter(Mandatory = $true)][string]$Tag,
  [Parameter(Mandatory = $true)][string]$NotesFile,
  [Parameter(Mandatory = $true)][string]$AssetDir,
  [AllowEmptyString()][string]$Token,
  [string]$Title
)
$ErrorActionPreference = 'Stop'

# An empty token would otherwise surface as an opaque parameter binding error.
if (-not $Token) { throw 'A release token is required. Pass -Token with a non-empty value.' }

if (-not $Title) { $Title = "DriftGate $Tag" }

$headers = @{
  'Authorization' = "Bearer $Token"
  'Accept'        = 'application/vnd.github+json'
  'X-GitHub-Api-Version' = '2022-11-28'
  'User-Agent'    = 'driftgate-release'
}

if (-not (Test-Path -LiteralPath $NotesFile)) { throw "Release notes not found: $NotesFile" }
$notes = Get-Content -LiteralPath $NotesFile -Raw

$assets = @(Get-ChildItem -LiteralPath $AssetDir -File | Sort-Object Name)
if ($assets.Count -eq 0) { throw "No release assets found in $AssetDir" }
Write-Host "assets ($($assets.Count)): $($assets.Name -join ', ')"

# Create the draft release.
$body = @{
  tag_name    = $Tag
  name        = $Title
  body        = $notes
  draft       = $true
  prerelease  = $true
} | ConvertTo-Json -Depth 4

$release = Invoke-RestMethod -Method Post -Uri "https://api.github.com/repos/$env:GITHUB_REPOSITORY/releases" `
  -Headers $headers -Body $body -ContentType 'application/json'
Write-Host "created draft release id=$($release.id) html=$($release.html_url)"

# Upload every asset.
foreach ($asset in $assets) {
  $uploadUri = "https://uploads.github.com/repos/$env:GITHUB_REPOSITORY/releases/$($release.id)/assets?name=$([uri]::EscapeDataString($asset.Name))"
  $bytes = [System.IO.File]::ReadAllBytes($asset.FullName)
  $uploadHeaders = @{
    'Authorization' = "Bearer $Token"
    'Content-Type'  = 'application/octet-stream'
    'User-Agent'    = 'driftgate-release'
  }
  $uploaded = Invoke-RestMethod -Method Post -Uri $uploadUri -Headers $uploadHeaders -Body $bytes
  Write-Host "uploaded $($uploaded.name) ($($uploaded.size) bytes)"
}

$final = Invoke-RestMethod -Method Get -Uri "https://api.github.com/repos/$env:GITHUB_REPOSITORY/releases/$($release.id)" -Headers $headers
Write-Host "draft release ready: $($final.html_url) with $($final.assets.Count) assets, draft=$($final.draft), prerelease=$($final.prerelease)"
