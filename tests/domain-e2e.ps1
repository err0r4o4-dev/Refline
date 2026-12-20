param(
    [string]$DockerPath = 'docker',
    [string]$GoPath = 'go',
    [string]$NodePath = 'node',
    [string]$ChromePath = '',
    [string]$DockerContext = '',
    [ValidateRange(1024,65535)][int]$FrontendPort = 13106,
    [ValidateRange(1024,65535)][int]$DatabasePort = 15436
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $false
$repoRoot = Split-Path -Parent $PSScriptRoot
if (-not $DockerContext) {
    $DockerContext = (& $DockerPath context show).Trim()
    if ($LASTEXITCODE -ne 0) { throw 'Cannot resolve Docker context.' }
}

function Invoke-Docker {
    & $DockerPath --context $DockerContext @args
    if ($LASTEXITCODE -ne 0) { throw "Docker command failed (exit $LASTEXITCODE)." }
}

$endpoint = Invoke-Docker context inspect $DockerContext --format '{{.Endpoints.docker.Host}}'
if ($endpoint -notin @('unix:///var/run/docker.sock','npipe:////./pipe/dockerDesktopLinuxEngine')) { throw 'A local Docker Linux engine is required.' }
if ($FrontendPort -eq $DatabasePort) { throw 'Fixture ports must be distinct.' }
foreach ($port in @($FrontendPort,$DatabasePort)) {
    $listener = [Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback,$port)
    try { $listener.Start() } finally { $listener.Stop() }
}
if (-not (Test-Path (Join-Path $repoRoot 'frontend/.next/BUILD_ID'))) { throw 'Build the frontend before running the domain E2E fixture.' }
$node = (Get-Command $NodePath -ErrorAction Stop).Source
if (-not $ChromePath) {
    $ChromePath = if ($IsWindows) { Join-Path $env:ProgramFiles 'Google/Chrome/Application/chrome.exe' } else { 'google-chrome' }
}
$chrome = (Get-Command $ChromePath -ErrorAction Stop).Source
$id = [Guid]::NewGuid().ToString('N')
$container = "refline-domain-$id"
$database = "refline_test_domain_$id"
$names = 'POSTGRES_PASSWORD','REFLINE_DOMAIN_TEST_DATABASE_URL','REFLINE_TEST_DATABASE_PORT','REFLINE_DOMAIN_FRONTEND_PORT','REFLINE_E2E_NODE','REFLINE_E2E_CHROME'
$previous = @{}
foreach ($name in $names) { $previous[$name] = [Environment]::GetEnvironmentVariable($name) }
$started = $false
try {
    $env:POSTGRES_PASSWORD = [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(24))
    $env:REFLINE_DOMAIN_TEST_DATABASE_URL = "postgres://refline:$($env:POSTGRES_PASSWORD)@127.0.0.1:${DatabasePort}/${database}?sslmode=disable"
    $env:REFLINE_TEST_DATABASE_PORT = "$DatabasePort"
    $env:REFLINE_DOMAIN_FRONTEND_PORT = "$FrontendPort"
    $env:REFLINE_E2E_NODE = $node
    $env:REFLINE_E2E_CHROME = $chrome
    Invoke-Docker run --pull never --detach --rm --name $container --tmpfs /var/lib/postgresql -e POSTGRES_PASSWORD -e POSTGRES_USER=refline -e "POSTGRES_DB=$database" -p "127.0.0.1:${DatabasePort}:5432" postgres:18.7 | Out-Null
    $started = $true
    $deadline = [DateTime]::UtcNow.AddSeconds(60)
    do {
        & $DockerPath --context $DockerContext exec $container pg_isready -h 127.0.0.1 -U refline -d $database | Out-Null
        $ready = $LASTEXITCODE -eq 0
        if (-not $ready) { Start-Sleep -Seconds 1 }
    } until ($ready -or [DateTime]::UtcNow -gt $deadline)
    if (-not $ready) { throw 'Disposable PostgreSQL did not become ready.' }
    Push-Location (Join-Path $repoRoot 'backend')
    try {
        & $GoPath test -tags=integration ./internal/database -run '^Test(FullStackDomainDisposable|DomainProcessTimeout)$' -count=1 -v
        if ($LASTEXITCODE -ne 0) { throw 'Full-stack domain E2E failed.' }
    } finally { Pop-Location }
} finally {
    try {
        if ($started) { Invoke-Docker stop $container | Out-Null }
    } finally {
        foreach ($name in $names) { [Environment]::SetEnvironmentVariable($name,$previous[$name]) }
    }
}
