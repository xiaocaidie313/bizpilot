[CmdletBinding()]
param(
    [ValidateRange(1, 65535)][int]$BackendPort = 8080,
    [ValidateRange(1, 65535)][int]$FrontendPort = 5173,
    [switch]$SeedDemo
)

$ErrorActionPreference = 'Stop'
$projectRoot = $PSScriptRoot
$runtimeRoot = Join-Path $projectRoot '.local-run'
$backendRoot = Join-Path $projectRoot 'backend'
$frontendRoot = Join-Path $projectRoot 'frontend'
$backendBase = "http://127.0.0.1:$BackendPort"
$frontendBase = "http://localhost:$FrontendPort"
$databaseContainer = 'bizpilot-integration-20261129'
$backendBinary = Join-Path $runtimeRoot 'backend.exe'
$nextBinary = Join-Path $runtimeRoot 'backend-next.exe'

function Get-Status([string]$Url) {
    try {
        return [int](Invoke-WebRequest -Uri $Url -UseBasicParsing -TimeoutSec 3).StatusCode
    } catch {
        if ($_.Exception.Response) { return [int]$_.Exception.Response.StatusCode }
        return 0
    }
}
function Wait-Ready([string]$Url) {
    for ($attempt = 0; $attempt -lt 30; $attempt++) {
        if ((Get-Status $Url) -eq 200) { return }
        Start-Sleep -Milliseconds 500
    }
    throw "Service did not become ready: $Url. See $runtimeRoot."
}

foreach ($tool in @('docker', 'go', 'node')) { Get-Command $tool -ErrorAction Stop | Out-Null }
$vite = Join-Path $frontendRoot 'node_modules\vite\bin\vite.js'
if (-not (Test-Path -LiteralPath $vite)) { throw 'Run npm install in frontend first.' }
New-Item -ItemType Directory -Path $runtimeRoot -Force | Out-Null

# Preserve the existing local integration data. No reset or database deletion.
# Restore the engine before checking the existing data container.
docker info --format '{{.ServerVersion}}' 2>$null | Out-Null
if ($LASTEXITCODE -ne 0) {
    docker desktop start --timeout 45
    if ($LASTEXITCODE -ne 0) { throw 'Cannot start Docker Desktop. Start it and run this script again.' }
}
$existing = docker ps -a --filter "name=^/$databaseContainer$" --format '{{.Names}}'
if ($LASTEXITCODE -ne 0) { throw 'Start Docker Desktop first.' }
if ($existing -eq $databaseContainer) { docker start $databaseContainer | Out-Null }
else {
    docker run --detach --name $databaseContainer --publish 127.0.0.1:55439:5432 `
        --env POSTGRES_HOST_AUTH_METHOD=trust --env POSTGRES_DB=bizpilot_integration `
        pgvector/pgvector:pg18 | Out-Null
}
if ($LASTEXITCODE -ne 0) { throw 'Cannot start the local database.' }
$databaseReady = $false
for ($attempt = 0; $attempt -lt 30; $attempt++) {
    docker exec $databaseContainer pg_isready -U postgres -d bizpilot_integration *> $null
    if ($LASTEXITCODE -eq 0) { $databaseReady = $true; break }
    Start-Sleep -Milliseconds 500
}
if (-not $databaseReady) { throw 'Local database is not ready.' }

# Keep API keys in the Windows user environment, never in frontend variables.
foreach ($radarKeyName in @('DATAXAPI_API_KEY', 'FEEDA_API_KEY')) {
    if (-not [Environment]::GetEnvironmentVariable($radarKeyName, 'Process')) {
        $radarKeyValue = [Environment]::GetEnvironmentVariable($radarKeyName, 'User')
        if ($radarKeyValue) { [Environment]::SetEnvironmentVariable($radarKeyName, $radarKeyValue, 'Process') }
    }
}
$env:DB_DRIVER = 'postgres'
$env:DB_HOST = '127.0.0.1'
$env:DB_PORT = '55439'
$env:DB_USER = 'postgres'
$env:DB_PASSWORD = ''
$env:DB_NAME = 'bizpilot_integration'
$env:DB_SSLMODE = 'disable'
$env:HTTP_ADDR = "127.0.0.1:$BackendPort"
$env:AGENT_ENV_FILE = Join-Path $projectRoot 'backend\agent\.env'
$env:VITE_API_PROXY_TARGET = $backendBase

# Build on every invocation, before replacing the running backend.
Push-Location $backendRoot
try {
    go build -o $nextBinary ./cmd
    if ($LASTEXITCODE -ne 0) { throw 'Backend build failed; the existing service was kept.' }
    if ($SeedDemo) {
        go run ./cmd/seed
        if ($LASTEXITCODE -ne 0) { throw 'Demo seed failed.' }
    }
} finally { Pop-Location }
$listeners = @(Get-NetTCPConnection -State Listen -LocalPort $BackendPort -ErrorAction SilentlyContinue)
foreach ($processId in @($listeners.OwningProcess | Select-Object -Unique)) {
    $process = Get-Process -Id $processId -ErrorAction Stop
    if ($process.Path -ne $backendBinary) {
        throw "Port $BackendPort is occupied by PID $processId ($($process.Path)). Stop the old BizPilot backend or choose -BackendPort."
    }
}
# Validate all listeners before stopping any managed instance.
foreach ($processId in @($listeners.OwningProcess | Select-Object -Unique)) {
    $process = Get-Process -Id $processId -ErrorAction SilentlyContinue
    if ($process) { Stop-Process -InputObject $process; $process.WaitForExit() }
}
Move-Item -LiteralPath $nextBinary -Destination $backendBinary -Force
$backendProcess = Start-Process -FilePath $backendBinary -WorkingDirectory $backendRoot `
    -WindowStyle Hidden -PassThru `
    -RedirectStandardOutput (Join-Path $runtimeRoot 'backend.stdout.log') `
    -RedirectStandardError (Join-Path $runtimeRoot 'backend.stderr.log')
$backendProcess.Id | Set-Content -LiteralPath (Join-Path $runtimeRoot 'backend.pid')
Wait-Ready "$backendBase/api/v1/shops"
$backendProcess.Refresh()
if ($backendProcess.HasExited) { throw 'The new backend exited; another listener may be answering health checks. Check backend.stderr.log.' }
$selectedShop = 1
if ($env:VITE_SHOP_ID -match '^[1-9][0-9]*$') { $selectedShop = [int]$env:VITE_SHOP_ID }
else {
    $frontendEnv = Join-Path $frontendRoot '.env.local'
    if (Test-Path -LiteralPath $frontendEnv) {
        foreach ($line in Get-Content -LiteralPath $frontendEnv) {
            if ($line -match '^\s*VITE_SHOP_ID=([1-9][0-9]*)\s*$') { $selectedShop = [int]$Matches[1] }
        }
    }
}
if ((Get-Status "$backendBase/api/v1/shops/$selectedShop") -ne 200) {
    throw "Backend is running but frontend shop #$selectedShop is unavailable. Check DB_DRIVER/DB_PORT/DB_NAME; health alone does not verify store data."
}
if ((Get-Status "$backendBase/api/v1/shops/1/chat/stream") -ne 405) {
    throw 'The backend does not expose the frontend POST chat endpoint.'
}

if ((Get-Status "$frontendBase/api/v1/shops") -ne 200) {
    if ((Get-Status "$frontendBase/") -ne 0) {
        throw "A frontend is already listening at $frontendBase but its API proxy is wrong. Restart that BizPilot Vite process with VITE_API_PROXY_TARGET=$backendBase."
    }
    $frontendProcess = Start-Process -FilePath (Get-Command node).Source `
        -ArgumentList @(('"{0}"' -f $vite), '--host=localhost', "--port=$FrontendPort", '--strictPort', '--bypass-lock') `
        -WorkingDirectory $frontendRoot -WindowStyle Hidden -PassThru `
        -RedirectStandardOutput (Join-Path $runtimeRoot 'frontend.stdout.log') `
        -RedirectStandardError (Join-Path $runtimeRoot 'frontend.stderr.log')
    $frontendProcess.Id | Set-Content -LiteralPath (Join-Path $runtimeRoot 'frontend.pid')
    Wait-Ready "$frontendBase/api/v1/shops"
}
if ((Get-Status "$frontendBase/api/v1/shops/1/chat/stream") -ne 405) { throw 'Frontend proxy does not reach the current chat route.' }
if ((Get-Status "$frontendBase/api/v1/shops/$selectedShop") -ne 200) {
    throw "Frontend proxy cannot read shop #$selectedShop. Check the Vite proxy target and database configuration."
}
Write-Host "Frontend: $frontendBase"
Write-Host "Backend:  $backendBase/api/v1"
Write-Host "Agent:    $(Join-Path $projectRoot 'backend\agent\.env')"
Write-Host "Logs:     $runtimeRoot"
Write-Host 'Use localhost for the frontend; 127.0.0.1:5173 may belong to another project.'
