# Installs the installer silently into a temporary folder, renders every page of the installed app against the
# test data, fails when a required page does not work, and uninstalls. Used by build.yml and release.yml.
# With -RequireSignature the installer, the installed app and the uninstaller must carry a valid, timestamped
# Authenticode signature.
param(
  [Parameter(Mandatory)] [string] $Installer,
  [switch] $RequireSignature
)
$ErrorActionPreference = 'Stop'

function Assert-Signature([string] $File) {
  if (-not $RequireSignature) { return }
  $signtool = Get-ChildItem "${env:ProgramFiles(x86)}\Windows Kits\10\bin\*\x64\signtool.exe" |
    Sort-Object FullName | Select-Object -Last 1
  if (-not $signtool) { throw 'signtool.exe not found' }
  # /tw fails on a signature without a timestamp (exit code 2).
  & $signtool.FullName verify /pa /tw /v $File
  if ($LASTEXITCODE -ne 0) { throw "no valid, timestamped signature: $File (signtool exit code $LASTEXITCODE)" }
}

$env:WOW_FOREVER_DIR = Join-Path $PSScriptRoot 'fixtures\goldperhour'
Assert-Signature $Installer
$dir = Join-Path $env:RUNNER_TEMP 'wow-tools-forever'
$setup = Start-Process -FilePath $Installer -ArgumentList '/S', '--updated', "/D=$dir" -PassThru -Wait
if ($setup.ExitCode -ne 0) { throw "the installer failed with exit code $($setup.ExitCode)" }
$exe = Join-Path $dir 'WoW Tools Forever.exe'
Assert-Signature $exe
Assert-Signature (Join-Path $dir 'Uninstall.exe')
$app = Start-Process -FilePath $exe -ArgumentList '--capture=smoke', '--lang=en', '--require=connection,goldperhour' -WorkingDirectory app -PassThru -Wait
Get-Content app/smoke/report.json -ErrorAction SilentlyContinue
if ($app.ExitCode -ne 0) { throw "the installed app failed its smoke test (exit code $($app.ExitCode))" }
$report = Get-Content app/smoke/report.json -Raw | ConvertFrom-Json
if (-not $report.packaged) { throw 'not the installed app' }
if ($report.bridge -ne $exe) { throw "the bridge was not the installed app: $($report.bridge)" }
$uninstall = Start-Process -FilePath (Join-Path $dir 'Uninstall.exe') -ArgumentList '/S' -PassThru -Wait
if ($uninstall.ExitCode -ne 0) { throw "the uninstaller failed with exit code $($uninstall.ExitCode)" }
# The uninstaller runs as a copy of itself, so its files go a moment after it returned.
for ($i = 0; $i -lt 40 -and (Test-Path $exe); $i++) { Start-Sleep -Milliseconds 500 }
if (Test-Path $exe) { throw 'the uninstaller left the app behind' }
