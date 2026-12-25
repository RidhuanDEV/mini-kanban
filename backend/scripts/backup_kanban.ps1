[CmdletBinding()]
param(
    [string]$ConfigPath = "",
    [string]$BackupDir = ""
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$scriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$backendDir = Split-Path -Parent $scriptDir
$repoRoot = [System.IO.Path]::GetFullPath((Split-Path -Parent $backendDir)).TrimEnd('\')
$composeFile = Join-Path $backendDir "compose.yaml"
$envFile = Join-Path $backendDir ".env"

if (-not (Test-Path -LiteralPath $composeFile)) {
    throw "compose.yaml tidak ditemukan di $composeFile"
}
if (-not (Test-Path -LiteralPath $envFile)) {
    throw "backend/.env tidak ditemukan. Jalankan konfigurasi lokal terlebih dahulu."
}

$resolvedBackupDir = $BackupDir
if ([string]::IsNullOrWhiteSpace($resolvedBackupDir)) {
    $locatorPath = if ([string]::IsNullOrWhiteSpace($ConfigPath)) {
        Join-Path $repoRoot ".kanban-local.json"
    } else {
        $ConfigPath
    }
    if (Test-Path -LiteralPath $locatorPath) {
        $locator = Get-Content -LiteralPath $locatorPath -Raw | ConvertFrom-Json
        if ($null -ne $locator.backupDir -and -not [string]::IsNullOrWhiteSpace([string]$locator.backupDir)) {
            $resolvedBackupDir = [System.Environment]::ExpandEnvironmentVariables([string]$locator.backupDir)
        }
    }
}
if ([string]::IsNullOrWhiteSpace($resolvedBackupDir)) {
    if ([string]::IsNullOrWhiteSpace($env:LOCALAPPDATA)) {
        throw "LOCALAPPDATA kosong dan backupDir belum disetel di .kanban-local.json."
    }
    $resolvedBackupDir = Join-Path $env:LOCALAPPDATA "MiniKanban\backups\db"
}

$resolvedBackupDir = [System.IO.Path]::GetFullPath([System.Environment]::ExpandEnvironmentVariables($resolvedBackupDir)).TrimEnd('\')
$rootQualifier = [System.IO.Path]::GetPathRoot($resolvedBackupDir).TrimEnd('\')
if ([string]::IsNullOrWhiteSpace($resolvedBackupDir) -or $resolvedBackupDir -eq $rootQualifier) {
    throw "Ditolak: backupDir tidak boleh berupa root drive ($resolvedBackupDir)."
}
if ($resolvedBackupDir.Equals($repoRoot, [System.StringComparison]::OrdinalIgnoreCase) -or
    $resolvedBackupDir.StartsWith($repoRoot + "\", [System.StringComparison]::OrdinalIgnoreCase)) {
    throw "Ditolak: backupDir harus berada di luar repo Git ($repoRoot)."
}

if (-not (Test-Path -LiteralPath $resolvedBackupDir)) {
    New-Item -ItemType Directory -Path $resolvedBackupDir -Force | Out-Null
}

# Read only POSTGRES_USER and POSTGRES_DB in memory; never echo credentials.
$pgUser = "backend"
$pgDb = "backend"
foreach ($line in Get-Content -LiteralPath $envFile) {
    if ($line -match '^\s*POSTGRES_USER\s*=\s*(.+?)\s*$') {
        $pgUser = $Matches[1].Trim('"').Trim("'")
    } elseif ($line -match '^\s*POSTGRES_DB\s*=\s*(.+?)\s*$') {
        $pgDb = $Matches[1].Trim('"').Trim("'")
    }
}

$timestamp = (Get-Date).ToUniversalTime().ToString("yyyyMMdd-HHmmssZ")
$dumpFile = Join-Path $resolvedBackupDir "minikanban-$timestamp.sql"

$dockerArgs = @("compose", "-f", $composeFile, "exec", "-T", "postgres", "pg_dump", "-U", $pgUser, "-d", $pgDb, "--no-owner", "--no-acl")
$dumpOutput = & docker @dockerArgs
if ($LASTEXITCODE -ne 0) {
    throw "pg_dump gagal (exit code $LASTEXITCODE). Pastikan container postgres sedang berjalan."
}

$utf8NoBom = New-Object System.Text.UTF8Encoding($false)
[System.IO.File]::WriteAllLines($dumpFile, [string[]]$dumpOutput, $utf8NoBom)

$info = Get-Item -LiteralPath $dumpFile
if ($info.Length -le 0) {
    throw "File dump kosong: $dumpFile"
}

Write-Host "Backup selesai (aditif, di luar Git):"
Write-Host "  File : $($info.FullName)"
Write-Host "  Size : $($info.Length) bytes"
Write-Host ""
Write-Host "Perintah restore (manual, jalankan hanya jika diperlukan):"
Write-Host "  Get-Content -Raw `"$($info.FullName)`" | docker compose -f `"$composeFile`" exec -T postgres psql -U `"$pgUser`" -d `"$pgDb`""
