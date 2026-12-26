<#
.SYNOPSIS
  Start the single shared local Mini Kanban hub (PostgreSQL 18 + optional backup + migrate + seed).
.DESCRIPTION
  Does not delete any data, never prints .env values or secrets, and preserves all existing projects.
  Multiple projects share this single hub with strict project_id and API-key isolation.
#>
param(
  [switch]$SkipBackup,
  [switch]$SkipSeed
)

$ErrorActionPreference = "Stop"
$RepoRoot = (Resolve-Path (Join-Path $PSScriptRoot "..\..")).Path
$BackendDir = Join-Path $RepoRoot "backend"
$EnvFile = Join-Path $BackendDir ".env"

if (-not (Test-Path $EnvFile)) {
  throw "Missing $EnvFile. Run kanban_bootstrap.py prepare-env first or copy backend\.env.example to backend\.env."
}

Write-Host "Starting shared Mini Kanban PostgreSQL container..."
docker compose -f (Join-Path $BackendDir "compose.yaml") up -d postgres
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

if (-not $SkipBackup) {
  $BackupScript = Join-Path $PSScriptRoot "backup_kanban.ps1"
  if ((Test-Path $BackupScript) -and (Test-Path (Join-Path $RepoRoot ".kanban-local.json"))) {
    Write-Host "Creating pre-migration additive database backup..."
    & $BackupScript
  } else {
    Write-Host "Skipping pre-migration backup (no .kanban-local.json locator yet)."
  }
}

Push-Location $BackendDir
try {
  $env:GOWORK = "off"
  Get-Content $EnvFile | ForEach-Object {
    if ($_ -match '^([A-Z0-9_]+)=(.*)$') {
      [System.Environment]::SetEnvironmentVariable($Matches[1], $Matches[2].Trim('"').Trim("'"), 'Process')
    }
  }
  Write-Host "Running goose migrations..."
  go run ./cmd/migrate
  if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

  if (-not $SkipSeed) {
    Write-Host "Ensuring idempotent seed..."
    go run ./cmd/seed
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
  }
} finally {
  Pop-Location
}

Write-Host ""
Write-Host "Shared Mini Kanban hub database is ready."
Write-Host "Start API:      cd `"$BackendDir`"; `$env:GOWORK='off'; go run ./cmd/api"
Write-Host "Start Frontend: cd `"$(Join-Path $RepoRoot 'frontend')`"; npm run dev"
