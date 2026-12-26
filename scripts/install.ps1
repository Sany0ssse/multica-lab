# Modified by Multica community fork contributors.
# Build the Windows CLI from this source tree. Use -Mode with-server for Compose.
param([ValidateSet("default", "with-server", "local", "stop")][string]$Mode = "default")
$ErrorActionPreference = "Stop"
$SourceDir = Split-Path -Parent $PSScriptRoot
$InstallDir = if ($env:MULTICA_INSTALL_DIR) { $env:MULTICA_INSTALL_DIR } else { $SourceDir }

# Host ports Compose reported after `up -d`; set by Setup-Server and reused by
# the summary so the health check and the printed URLs cannot diverge.
$script:SelfHostBackendPort  = $null
$script:SelfHostFrontendPort = $null

# ---------------------------------------------------------------------------
# Helpers
# ---------------------------------------------------------------------------
function Write-Info  { param([string]$Msg) Write-Host "==> $Msg" -ForegroundColor Cyan }
function Write-Ok    { param([string]$Msg) Write-Host "[OK] $Msg" -ForegroundColor Green }
function Write-Warn  { param([string]$Msg) Write-Warning $Msg }
function Write-Fail  { param([string]$Msg) Write-Host "[ERROR] $Msg" -ForegroundColor Red; exit 1 }

function Test-CommandExists {
    param([string]$Name)
    $null -ne (Get-Command $Name -ErrorAction SilentlyContinue)
}

function New-RandomHex {
    param([int]$ByteCount)

    $bytes = New-Object byte[] $ByteCount
    $rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
    try {
        $rng.GetBytes($bytes)
    } finally {
        $rng.Dispose()
    }
    return -join ($bytes | ForEach-Object { "{0:x2}" -f $_ })
}

# Host port Docker Compose actually published for a service.
#
# This is the only authority. Compose's interpolation gives the calling process
# environment precedence over .env, so an ambient PORT / BACKEND_PORT / API_PORT
# / SERVER_PORT / FRONTEND_PORT moves the published port without touching the
# file. Re-deriving the port from .env alone made the installer probe and print
# a port the stack was never published on (#6145). Must be called from the
# installation directory, after `up -d`.
function Get-ComposePublishedPort {
    param(
        [Parameter(Mandatory = $true)][string]$Service,
        [Parameter(Mandatory = $true)][int]$ContainerPort
    )

    $output = $null
    try {
        $output = docker compose -f docker-compose.selfhost.yml port $Service $ContainerPort 2>$null
    } catch {
        return $null
    }
    if ($LASTEXITCODE -ne 0) {
        return $null
    }

    $line = @($output | Where-Object { $_ }) | Select-Object -Last 1
    if (-not $line) {
        return $null
    }

    $published = ($line -split ":")[-1].Trim()
    if ($published -notmatch '^[0-9]+$') {
        return $null
    }
    return $published
}

function Install-Cli {
    if (-not (Test-CommandExists "go")) { throw "Install Go 1.26.9 or newer first." }
    $server = Join-Path $SourceDir "server"
    if (-not (Test-Path -LiteralPath (Join-Path $server "cmd/multica/main.go"))) {
        throw "The complete Multica source checkout is required."
    }
    $binDir = if ($env:MULTICA_BIN_DIR) { $env:MULTICA_BIN_DIR } else { Join-Path $env:USERPROFILE ".multica-lab/bin" }
    New-Item -ItemType Directory -Path $binDir -Force | Out-Null
    $binDir = (Resolve-Path -LiteralPath $binDir).Path
    $target = Join-Path $binDir "multica.exe"
    $temp = Join-Path $binDir ("multica-" + [guid]::NewGuid().ToString("N") + ".exe")
    try {
        go build -C $server -trimpath -buildvcs=false -mod=readonly -o $temp ./cmd/multica
        if ($LASTEXITCODE -ne 0 -or -not (Test-Path -LiteralPath $temp) -or (Get-Item -LiteralPath $temp).Length -eq 0) {
            throw "CLI build failed. Existing CLI preserved."
        }
        if ([IO.File]::Exists($target)) {
            [IO.File]::Replace($temp, $target, [System.Management.Automation.Language.NullString]::Value)
        } else {
            [IO.File]::Move($temp, $target)
        }
    } finally {
        if (Test-Path -LiteralPath $temp) { Remove-Item -LiteralPath $temp -Force }
    }
    $env:Path = $binDir + [IO.Path]::PathSeparator + $env:Path
    Write-Ok "Installed $target and added it to PATH for this session."
}

function Test-Docker {
    docker info | Out-Null
    if ($LASTEXITCODE -ne 0) { throw "Start Docker with Compose first." }
}

function Install-Server {
    Push-Location -LiteralPath $InstallDir
    try {
        if (-not (Test-Path -LiteralPath "docker-compose.selfhost.yml")) { throw "Missing local Compose checkout." }
        if (-not (Test-Path -LiteralPath ".env")) {
            $jwt = New-RandomHex 32
            $pgpass = New-RandomHex 24
            $content = Get-Content -LiteralPath ".env.example"
            $content = $content -replace '^JWT_SECRET=.*', "JWT_SECRET=$jwt"
            $content = $content -replace '^POSTGRES_PASSWORD=.*', "POSTGRES_PASSWORD=$pgpass"
            $content = $content -replace '^(DATABASE_URL=postgres://[^:]+:)[^@]*(@.*)', "`${1}$pgpass`${2}"
            [IO.File]::WriteAllLines((Join-Path (Get-Location) ".env"), [string[]]$content)
        }
        docker compose -f docker-compose.selfhost.yml up -d --build
        if ($LASTEXITCODE -ne 0) { throw "Compose source build or startup failed." }
        # Read the ports Compose actually published, once, and reuse them for both
        # the health check and the summary so the two can never disagree.
        $script:SelfHostBackendPort = Get-ComposePublishedPort -Service "backend" -ContainerPort 8080
        if (-not $script:SelfHostBackendPort) {
            Write-Fail "Started the stack but could not read the backend host port from Docker Compose.`n  Check it with: cd $InstallDir; docker compose -f docker-compose.selfhost.yml ps"
        }
        $script:SelfHostFrontendPort = Get-ComposePublishedPort -Service "frontend" -ContainerPort 3000
        if (-not $script:SelfHostFrontendPort) {
            Write-Fail "Started the stack but could not read the frontend host port from Docker Compose.`n  Check it with: cd $InstallDir; docker compose -f docker-compose.selfhost.yml ps"
        }

        Write-Info "Waiting for backend to be ready..."
        $ready = $false
        for ($i = 1; $i -le 45; $i++) {
            try {
                $null = Invoke-WebRequest -Uri "http://localhost:$($script:SelfHostBackendPort)/health" -UseBasicParsing -TimeoutSec 2
                $ready = $true
                break
            } catch {
                Start-Sleep -Seconds 2
            }
        }

        if (-not $ready) { throw "Backend health check timed out. Inspect docker compose -f docker-compose.selfhost.yml logs." }
    } finally {
        Pop-Location
    }
}

function Start-LocalInstall {
    Test-Docker
    Install-Cli
    Install-Server
    Write-Host "Frontend: http://localhost:$($script:SelfHostFrontendPort)"
    Write-Host "Backend: http://localhost:$($script:SelfHostBackendPort)"
    Write-Host "Stop services with ./scripts/install.ps1 -Mode stop"
}

# ---------------------------------------------------------------------------
# Entry point
# ---------------------------------------------------------------------------
if (-not $PSBoundParameters.ContainsKey("Mode") -and $env:MULTICA_MODE) { $Mode = $env:MULTICA_MODE }
switch ($Mode) {
    "with-server" { Start-LocalInstall }
    "local" { Start-LocalInstall }
    "default" { Install-Cli }
    "stop" {
        Push-Location -LiteralPath $InstallDir
        try {
            docker compose -f docker-compose.selfhost.yml down
            if ($LASTEXITCODE -ne 0) { throw "Compose shutdown failed." }
        } finally {
            Pop-Location
        }
        Write-Host "To stop a separately started daemon, run multica --profile lab daemon stop."
        return
    }
    default { throw "Unknown installation mode." }
}
if (-not $script:SelfHostBackendPort) {
    Write-Host "For the isolated .env.lab deployment, run the following command only when you want to connect this machine."
    Write-Host "  multica --profile lab setup self-host --server-url http://127.0.0.1:8400 --app-url http://127.0.0.1:3400"
    return
}
if (-not $script:SelfHostFrontendPort) { $script:SelfHostFrontendPort = 3000 }
Write-Host "Connect when ready (starts the daemon after login)"
Write-Host "  multica --profile lab setup self-host --server-url http://localhost:$($script:SelfHostBackendPort) --app-url http://localhost:$($script:SelfHostFrontendPort)"
