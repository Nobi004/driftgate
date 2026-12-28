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

# Another try must not leave two drafts for one tag. A draft may hold edited
# notes, so it is never replaced here. GitHub can rename the tag of a draft, so
# the title is compared too.
$api = if ($env:GITHUB_API_URL) { $env:GITHUB_API_URL } else { 'https://api.github.com' }
$releases = "$api/repos/$env:GITHUB_REPOSITORY/releases"
$existing = @(Invoke-RestMethod -Uri "${releases}?per_page=100" -Headers $headers | ForEach-Object { $_ } |
    Where-Object { $_.tag_name -eq $Tag -or $_.name -eq $Title })
if ($existing.Count -gt 0) {
  $kind = if ($existing[0].draft) { 'draft' } else { 'published release' }
  throw "A $kind for $Tag already exists. If it is a draft you no longer need, delete it and run this job again."
}

# Create the draft release. Only a tag with a suffix, such as -rc.2, is a prerelease.
$body = @{
  tag_name    = $Tag
  name        = $Title
  body        = $notes
  draft       = $true
  prerelease  = $Tag.Contains('-')
} | ConvertTo-Json -Depth 4

$release = Invoke-RestMethod -Method Post -Uri $releases `
  -Headers $headers -Body $body -ContentType 'application/json'
Write-Host "created draft release id=$($release.id) html=$($release.html_url)"

# Upload every asset. An incomplete draft is removed, so the job can run again.
try {
  $uploadBase = $release.upload_url -replace '\{.*$', ''
  foreach ($asset in $assets) {
    $uploaded = Invoke-RestMethod -Method Post -Uri "${uploadBase}?name=$([uri]::EscapeDataString($asset.Name))" `
      -Headers $headers -Body ([System.IO.File]::ReadAllBytes($asset.FullName)) -ContentType 'application/octet-stream'
    Write-Host "uploaded $($uploaded.name) ($($uploaded.size) bytes)"
  }
} catch {
  $failure = $_
  try {
    Invoke-RestMethod -Method Delete -Uri "$releases/$($release.id)" -Headers $headers | Out-Null
    Write-Host 'removed the incomplete draft'
  } catch {
    Write-Host "could not remove the incomplete draft; delete it before the next try: $_"
  }
  throw $failure
}

$final = Invoke-RestMethod -Method Get -Uri "$releases/$($release.id)" -Headers $headers
Write-Host "draft release ready: $($final.html_url) with $($final.assets.Count) assets, draft=$($final.draft), prerelease=$($final.prerelease)"
