[CmdletBinding()]
param(
    [switch]$PreflightOnly
)

$ErrorActionPreference = 'Stop'

# Resolve project assets from this script's location, not the caller's CWD.
$backendDirectory = $PSScriptRoot
if ([string]::IsNullOrWhiteSpace($backendDirectory)) {
    throw 'Could not determine the backend directory from the launcher path.'
}

$tokenPath = Join-Path $backendDirectory '.env.agent-token'
$agentPath = Join-Path $env:TEMP 'sentinel-agent-gpu-intel.exe'

if (-not (Test-Path -LiteralPath $tokenPath -PathType Leaf)) {
    throw "Agent API token file not found: $tokenPath"
}
if (-not (Test-Path -LiteralPath $agentPath -PathType Leaf)) {
    throw "Windows agent executable not found: $agentPath"
}

try {
    $tokenValue = [IO.File]::ReadAllText($tokenPath).Trim()
}
catch {
    throw "Could not read the agent API token file at $tokenPath. Check file access."
}

if ([string]::IsNullOrWhiteSpace($tokenValue)) {
    $tokenValue = $null
    throw "Agent API token file is empty: $tokenPath"
}
if ($tokenValue.Length -lt 32) {
    $tokenValue = $null
    throw 'Agent API token is shorter than the backend minimum of 32 characters.'
}

$runningAgents = @(Get-CimInstance -ClassName Win32_Process | Where-Object {
    $_.Name -like 'sentinel-agent*.exe'
})
if ($runningAgents.Count -gt 0) {
    $processList = ($runningAgents | ForEach-Object { "$($_.Name) (PID $($_.ProcessId))" }) -join ', '
    $tokenValue = $null
    throw "A Windows SENTINEL agent is already running: $processList. Stop only a process you have identified before retrying."
}

if ($PreflightOnly) {
    $tokenValue = $null
    Write-Output 'Preflight passed: token file exists and is valid, agent executable exists, and no Windows SENTINEL agent is running.'
    Write-Output 'Configured API URL: http://127.0.0.1:8080'
    return
}

$previousToken = [Environment]::GetEnvironmentVariable('SENTINEL_API_TOKEN', 'Process')
$previousApiURL = [Environment]::GetEnvironmentVariable('SENTINEL_API_URL', 'Process')

try {
    $env:SENTINEL_API_TOKEN = $tokenValue
    $env:SENTINEL_API_URL = 'http://127.0.0.1:8080'
    $tokenValue = $null

    Write-Host "Starting Windows SENTINEL agent: $agentPath"
    Write-Host 'API URL: http://127.0.0.1:8080'
    & $agentPath
    $agentExitCode = $LASTEXITCODE
    if ($agentExitCode -ne 0) {
        throw "Windows SENTINEL agent exited with code $agentExitCode."
    }
}
finally {
    [Environment]::SetEnvironmentVariable('SENTINEL_API_TOKEN', $previousToken, 'Process')
    [Environment]::SetEnvironmentVariable('SENTINEL_API_URL', $previousApiURL, 'Process')
    $tokenValue = $null
    $previousToken = $null
    $previousApiURL = $null
}
