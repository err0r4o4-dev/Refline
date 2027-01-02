param(
    [string]$DockerPath = 'docker',
    [string]$GoPath = 'go',
    [string]$DockerContext = '',
    [ValidateRange(1024,65535)][int]$FrontendPort = 3100,
    [ValidateRange(1024,65535)][int]$ApiPort = 8100,
    [ValidateRange(1024,65535)][int]$DatabasePort = 5433
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $false
$repoRoot = Split-Path -Parent $PSScriptRoot

function Invoke-Docker {
    & $DockerPath --context $DockerContext @args
    if ($LASTEXITCODE -ne 0) { throw "Docker command failed (exit $LASTEXITCODE)." }
}

function Assert-FreePort([int]$Port) {
    $listener = [Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback, $Port)
    try { $listener.Start() }
    catch { throw "Required local port $Port is occupied." }
    finally { $listener.Stop() }
}

function Wait-Health([string]$Url, [int]$Status, [string]$Health) {
    $deadline = [DateTime]::UtcNow.AddMinutes(3)
    do {
        try {
            $response = Invoke-WebRequest -Uri $Url -TimeoutSec 4 -SkipHttpErrorCheck -MaximumRedirection 0 -NoProxy
            if ($response.StatusCode -eq $Status -and ($response.Content | ConvertFrom-Json).status -eq $Health) {
                Write-Host "PASS $Url ($Status, $Health)"
                return
            }
        } catch { }
        Start-Sleep -Seconds 1
    } while ([DateTime]::UtcNow -lt $deadline)
    throw "Health check failed: $Url (expected $Status, $Health)."
}

if (-not $DockerContext) {
    $DockerContext = (& $DockerPath context show).Trim()
    if ($LASTEXITCODE -ne 0) { throw 'Cannot resolve Docker context.' }
}
$endpoint = Invoke-Docker context inspect $DockerContext --format '{{.Endpoints.docker.Host}}'
if ($endpoint -notin @('unix:///var/run/docker.sock', 'npipe:////./pipe/dockerDesktopLinuxEngine')) {
    throw 'Foundation smoke requires a local Docker Linux engine.'
}
if (@($FrontendPort, $ApiPort, $DatabasePort | Select-Object -Unique).Count -ne 3) { throw 'Smoke ports must be distinct.' }
$FrontendPort, $ApiPort, $DatabasePort | ForEach-Object { Assert-FreePort $_ }
$frontendOrigin = "http://127.0.0.1:$FrontendPort"
$apiOrigin = "http://127.0.0.1:$ApiPort"

$fixtureVariables = 'REFLINE_TEST_DB', 'POSTGRES_PASSWORD', 'DATABASE_URL', 'REFLINE_TEST_DATABASE_URL', 'REFLINE_AUTH_TEST_DATABASE_URL', 'REFLINE_GITHUB_TEST_DATABASE_URL', 'REFLINE_TASK_TEST_DATABASE_URL',
    'REFLINE_GITHUB_MANAGEMENT_TEST_DATABASE_URL', 'REFLINE_GITHUB_CACHE_TEST_DATABASE_URL', 'REFLINE_GITHUB_PULL_REQUEST_STORAGE_TEST_DATABASE_URL', 'REFLINE_GITHUB_MERGE_TEST_DATABASE_URL', 'REFLINE_GITHUB_BRANCH_TEMPLATE_TEST_DATABASE_URL',
    'APP_ORIGIN', 'GITHUB_CLIENT_ID', 'GITHUB_CLIENT_SECRET', 'SESSION_SECRET', 'GITHUB_CALLBACK_URL', 'GITHUB_APP_SLUG', 'GITHUB_WEBHOOK_SECRET', 'TOKEN_ENCRYPTION_KEY',
    'REFLINE_SMOKE_FRONTEND_PORT', 'REFLINE_SMOKE_API_PORT', 'REFLINE_TEST_DATABASE_PORT'
# Suites that only need their own fresh refline_test_github_* database.
$githubSuites = 'SHARED_ROSTER', 'CONNECTION', 'SLOW_SYNC', 'STALE_RESULT', 'PARALLEL', 'DISCOVERY', 'ISOLATION', 'INVALID_JSON', 'TASK_ORDER', 'SESSION', 'EPOCH_MIGRATION', 'EPOCH_CACHE', 'EPOCH_WEBHOOK', 'EPOCH_DUPLICATE', 'EPOCH_RETRY', 'EPOCH_VALIDATION', 'EPOCH_SYNC', 'EPOCH_CONCURRENT', 'SHARED_SCAN', 'EPOCH_RECHECK', 'CHANGE_SYNC', 'TOKEN_REFRESH', 'SIGN_OUT', 'PULL_REQUEST_EVENT', 'BRANCH_DELETION', 'UNMERGED_DELETION', 'BRANCH_NAME', 'BRANCH_NAME_REUSE', 'BRANCH_RESTORE', 'BRANCH_RESTORE_MIGRATION', 'BRANCH_COMMITS', 'NOTIFICATION', 'MERGED_STATUS', 'REOPEN', 'HYBRID_MEMBERS', 'BRANCH_RULES', 'ACCESS_ROUNDS', 'ACCESS_TIMING', 'ACCESS_DENIED', 'ACCESS_SWITCH', 'ACCESS_BRANCH_EVENT', 'ACCESS_REUSE', 'ACCESS_WAIT', 'ACCESS_END', 'ACCESS_RACE', 'ACCESS_REFUSAL', 'ACCESS_EXPIRY', 'ACCESS_STATE', 'ACCESS_SINGLE', 'ACCESS_MUTATION'
$fixtureVariables += $githubSuites | ForEach-Object { "REFLINE_GITHUB_${_}_TEST_DATABASE_URL" }
$callerEnvironment = @{}
$fixtureVariables | ForEach-Object { $callerEnvironment[$_] = [Environment]::GetEnvironmentVariable($_) }
$runId = [Guid]::NewGuid().ToString('N')
$projectName = "refline-smoke-$runId"
$env:REFLINE_TEST_DB = "refline_test_$runId"
$env:POSTGRES_PASSWORD = [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(24))
$env:DATABASE_URL = "postgres://refline:$($env:POSTGRES_PASSWORD)@postgres:5432/$($env:REFLINE_TEST_DB)?sslmode=disable"
$env:REFLINE_SMOKE_FRONTEND_PORT = "$FrontendPort"
$env:REFLINE_SMOKE_API_PORT = "$ApiPort"
$env:REFLINE_TEST_DATABASE_PORT = "$DatabasePort"
$env:REFLINE_TEST_DATABASE_URL = "postgres://refline:$($env:POSTGRES_PASSWORD)@127.0.0.1:${DatabasePort}/$($env:REFLINE_TEST_DB)?sslmode=disable"
$env:APP_ORIGIN = "http://localhost:$FrontendPort"
$env:GITHUB_CLIENT_ID = "fixture-$runId"
$env:GITHUB_CLIENT_SECRET = [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(32))
$env:SESSION_SECRET = [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(32))
$env:GITHUB_CALLBACK_URL = "$env:APP_ORIGIN/api/v1/auth/github/callback"
$env:GITHUB_APP_SLUG = "fixture-$runId"
$env:GITHUB_WEBHOOK_SECRET = [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(32))
$env:TOKEN_ENCRYPTION_KEY = [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(32))
$emptyEnvFile = [IO.Path]::GetTempFileName()
$composeArgs = @('compose', '--env-file', $emptyEnvFile, '--project-directory', $repoRoot,
    '--project-name', $projectName, '-f', (Join-Path $repoRoot 'compose.yaml'),
    '-f', (Join-Path $PSScriptRoot 'compose.smoke.yaml'))
$attemptedUp = $false

try {
    Invoke-Docker @composeArgs config --quiet
    $config = (Invoke-Docker @composeArgs config --format json | ConvertFrom-Json)
    if ($config.volumes -or $config.services.postgres.volumes -or
        '/var/lib/postgresql' -notin $config.services.postgres.tmpfs) {
        throw 'Disposable Compose configuration must use tmpfs for PostgreSQL.'
    }
    Write-Host 'PASS disposable Compose configuration (tmpfs, no named volumes)'
    $attemptedUp = $true
    Invoke-Docker @composeArgs up --build --detach

    Wait-Health "$apiOrigin/api/v1/health/live" 200 'ok'
    Wait-Health "$apiOrigin/api/v1/health/ready" 200 'ok'
    Wait-Health "$frontendOrigin/api/v1/health/live" 200 'ok'
    Wait-Health "$frontendOrigin/api/v1/health/ready" 200 'ok'
    $page = Invoke-WebRequest -Uri "$frontendOrigin/" -TimeoutSec 30 -NoProxy
    if ($page.StatusCode -ne 200 -or $page.Content -notmatch 'Refline') { throw 'Foundation page is unavailable.' }
    Write-Host 'PASS frontend page (200)'
    $unknown = Invoke-WebRequest -Uri "$frontendOrigin/api/v1/health/unknown" -TimeoutSec 10 -SkipHttpErrorCheck -NoProxy
    if ($unknown.StatusCode -ne 404) { throw 'Unknown health route must return 404.' }
    Write-Host 'PASS unknown health route (404)'
    foreach ($url in @("$apiOrigin/api/v1/me", "$frontendOrigin/api/v1/me", "$frontendOrigin/api/v1/workspaces")) {
        $unauthenticated = Invoke-WebRequest -Uri $url -TimeoutSec 10 -SkipHttpErrorCheck -NoProxy
        if ($unauthenticated.StatusCode -ne 401) { throw "Unauthenticated route must return 401 ($url)." }
        Write-Host "PASS unauthenticated route $url (401)"
    }
    $handler = [Net.Http.HttpClientHandler]::new()
    $handler.AllowAutoRedirect = $false
    $handler.UseProxy = $false
    $client = [Net.Http.HttpClient]::new($handler)
    $client.Timeout = [TimeSpan]::FromSeconds(10)
    try {
        $login = $client.GetAsync("$frontendOrigin/api/v1/auth/github").GetAwaiter().GetResult()
        $location = $login.Headers.Location
        if ([int]$login.StatusCode -ne 302 -or $location.Scheme -ne 'https' -or $location.Host -ne 'github.com' -or $location.AbsolutePath -ne '/login/oauth/authorize' -or $location.Query -notmatch 'code_challenge_method=S256' -or -not $login.Headers.Contains('Set-Cookie')) {
            throw 'Same-origin OAuth start must preserve PKCE redirect and browser cookie.'
        }
        $protectedPage = $client.GetAsync("$frontendOrigin/workspaces").GetAwaiter().GetResult()
        if ([int]$protectedPage.StatusCode -ne 307 -or $protectedPage.Headers.Location.OriginalString -ne '/login') { throw 'Protected page must redirect to login.' }
    } finally { $client.Dispose() }
    Write-Host 'PASS same-origin OAuth start (302, PKCE, cookie; redirect not followed)'
    Write-Host 'PASS protected workspace page redirects to login'

    # Seed one session in the disposable database, then use it through the proxy, the Go API and PostgreSQL.
    $session = [Convert]::ToBase64String([Security.Cryptography.RandomNumberGenerator]::GetBytes(32)).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $sessionHash = [Convert]::ToHexString([Security.Cryptography.SHA256]::HashData([Text.Encoding]::ASCII.GetBytes($session)))
    $seed = "WITH u AS (INSERT INTO users(id,github_id,username) VALUES (uuidv7(),1001,'smoke') RETURNING id) INSERT INTO sessions(id,user_id,token_hash,created_at,last_seen_at,expires_at) SELECT uuidv7(),id,decode('$sessionHash','hex'),now(),now(),now()+interval '168 hours' FROM u"
    Invoke-Docker @composeArgs exec -T postgres psql -q -v ON_ERROR_STOP=1 -U refline -d $env:REFLINE_TEST_DB -c $seed
    function Invoke-Session([string]$Method, [string]$Path, [int]$Status, [string]$Csrf, [string]$Body) {
        $headers = @{ Cookie = "refline_session=$session"; Origin = $env:APP_ORIGIN }
        if ($Csrf) { $headers['X-CSRF-Token'] = $Csrf }
        $request = @{ Uri = "$frontendOrigin/api/v1/$Path"; Method = $Method; Headers = $headers; TimeoutSec = 15; SkipHttpErrorCheck = $true; NoProxy = $true }
        if ($Body) { $request.Body = $Body; $request.ContentType = 'application/json' }
        $response = Invoke-WebRequest @request
        if ($response.StatusCode -ne $Status) { throw "Session flow $Method $($Path.Split('/')[0]) returned $($response.StatusCode), expected $Status." }
        if ($response.Content) { return [Text.Encoding]::UTF8.GetString($response.RawContentStream.ToArray()) | ConvertFrom-Json }
    }
    $csrf = (Invoke-Session GET 'me' 200).csrf_token
    $null = Invoke-Session POST 'workspaces' 403 '' '{"name":"Smoke","slug":"smoke"}'
    # Creating a workspace now requires a GitHub repository, which this fixture cannot provide. The request must be rejected
    # on validation, and a workspace that predates GitHub-managed membership is seeded directly for the update step.
    $null = Invoke-Session POST 'workspaces' 400 $csrf '{"name":"Smoke","slug":"smoke"}'
    $workspaceSeed = "WITH w AS (INSERT INTO workspaces(id,name,slug) VALUES (uuidv7(),'Smoke','smoke') RETURNING id), m AS (INSERT INTO workspace_members(workspace_id,user_id,role) SELECT w.id,u.id,'owner' FROM w,users u WHERE u.github_id=1001 RETURNING workspace_id) SELECT workspace_id FROM m"
    $workspaceId = (Invoke-Docker @composeArgs exec -T postgres psql -q -t -A -v ON_ERROR_STOP=1 -U refline -d $env:REFLINE_TEST_DB -c $workspaceSeed | Out-String).Trim()
    if ($workspaceId -notmatch '^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[0-9a-f]{4}-[0-9a-f]{12}$') { throw 'Smoke workspace seed failed.' }
    $workspace = [pscustomobject]@{ id = $workspaceId }
    $updated = Invoke-Session PATCH "workspaces/$($workspace.id)" 200 $csrf '{"name":"Smoke renamed"}'
    if ($updated.name -ne 'Smoke renamed' -or $updated.role -ne 'owner') { throw 'Workspace update through the proxy failed.' }
    $null = Invoke-Session POST 'auth/logout' 204 $csrf
    $null = Invoke-Session GET 'me' 401
    Write-Host 'PASS same-origin session flow through proxy, API and PostgreSQL (CSRF, repository-required create, update, logout)'

    $fixtureDb = "refline_test_fixture_$runId"
    $authDb = "refline_test_auth_$runId"
    $githubDb = "refline_test_github_$runId"
    $taskDb = "refline_test_task_$runId"
    $managementDb = "refline_test_github_management_$runId"
    $cacheDb = "refline_test_github_cache_$runId"
    $pullRequestDb = "refline_test_github_pull_request_$runId"
    $mergeDb = "refline_test_github_merge_$runId"
    $branchTemplateDb = "refline_test_github_branch_template_$runId"
    Invoke-Docker @composeArgs exec -T postgres createdb -U refline $fixtureDb
    Invoke-Docker @composeArgs exec -T postgres createdb -U refline $authDb
    Invoke-Docker @composeArgs exec -T postgres createdb -U refline $githubDb
    Invoke-Docker @composeArgs exec -T postgres createdb -U refline $taskDb
    Invoke-Docker @composeArgs exec -T postgres createdb -U refline $managementDb
    Invoke-Docker @composeArgs exec -T postgres createdb -U refline $cacheDb
    Invoke-Docker @composeArgs exec -T postgres createdb -U refline $pullRequestDb
    Invoke-Docker @composeArgs exec -T postgres createdb -U refline $mergeDb
    Invoke-Docker @composeArgs exec -T postgres createdb -U refline $branchTemplateDb
    $env:REFLINE_TEST_DATABASE_URL = "postgres://refline:$($env:POSTGRES_PASSWORD)@127.0.0.1:${DatabasePort}/${fixtureDb}?sslmode=disable"
    $env:REFLINE_AUTH_TEST_DATABASE_URL = "postgres://refline:$($env:POSTGRES_PASSWORD)@127.0.0.1:${DatabasePort}/${authDb}?sslmode=disable"
    $env:REFLINE_GITHUB_TEST_DATABASE_URL = "postgres://refline:$($env:POSTGRES_PASSWORD)@127.0.0.1:${DatabasePort}/${githubDb}?sslmode=disable"
    $env:REFLINE_TASK_TEST_DATABASE_URL = "postgres://refline:$($env:POSTGRES_PASSWORD)@127.0.0.1:${DatabasePort}/${taskDb}?sslmode=disable"
    $env:REFLINE_GITHUB_MANAGEMENT_TEST_DATABASE_URL = "postgres://refline:$($env:POSTGRES_PASSWORD)@127.0.0.1:${DatabasePort}/${managementDb}?sslmode=disable"
    $env:REFLINE_GITHUB_CACHE_TEST_DATABASE_URL = "postgres://refline:$($env:POSTGRES_PASSWORD)@127.0.0.1:${DatabasePort}/${cacheDb}?sslmode=disable"
    $env:REFLINE_GITHUB_PULL_REQUEST_STORAGE_TEST_DATABASE_URL = "postgres://refline:$($env:POSTGRES_PASSWORD)@127.0.0.1:${DatabasePort}/${pullRequestDb}?sslmode=disable"
    $env:REFLINE_GITHUB_MERGE_TEST_DATABASE_URL = "postgres://refline:$($env:POSTGRES_PASSWORD)@127.0.0.1:${DatabasePort}/${mergeDb}?sslmode=disable"
    $env:REFLINE_GITHUB_BRANCH_TEMPLATE_TEST_DATABASE_URL = "postgres://refline:$($env:POSTGRES_PASSWORD)@127.0.0.1:${DatabasePort}/${branchTemplateDb}?sslmode=disable"
    foreach ($suite in $githubSuites) {
        $suiteDb = "refline_test_github_$($suite.ToLowerInvariant())_$runId"
        Invoke-Docker @composeArgs exec -T postgres createdb -U refline $suiteDb
        [Environment]::SetEnvironmentVariable("REFLINE_GITHUB_${suite}_TEST_DATABASE_URL", "postgres://refline:$($env:POSTGRES_PASSWORD)@127.0.0.1:${DatabasePort}/${suiteDb}?sslmode=disable")
    }

    Push-Location (Join-Path $repoRoot 'backend')
    try {
        & $GoPath test -tags=integration ./internal/database -count=1 -v
        if ($LASTEXITCODE -ne 0) { throw 'Disposable migration integration test failed.' }
    } finally { Pop-Location }

    Invoke-Docker @composeArgs stop postgres
    Wait-Health "$apiOrigin/api/v1/health/ready" 503 'unavailable'
    Wait-Health "$frontendOrigin/api/v1/health/ready" 503 'unavailable'
    Wait-Health "$apiOrigin/api/v1/health/live" 200 'ok'
    Wait-Health "$frontendOrigin/api/v1/health/live" 200 'ok'
} finally {
    try {
        if ($attemptedUp) { Invoke-Docker @composeArgs down --rmi local }
    } finally {
        Remove-Item -LiteralPath $emptyEnvFile
        # Fixture values would otherwise override .env in later Compose commands from this shell.
        $fixtureVariables | ForEach-Object { [Environment]::SetEnvironmentVariable($_, $callerEnvironment[$_]) }
    }
}
