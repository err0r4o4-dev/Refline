# Checks the resolved configuration of compose.vm.yaml with synthetic values. It starts no container.
param([string]$DockerPath = 'docker')

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $false
$repoRoot = Split-Path -Parent $PSScriptRoot
$composeFile = Join-Path $repoRoot 'compose.vm.yaml'
if (-not (Test-Path -LiteralPath $composeFile)) { throw "File not found: $composeFile" }

$commit = '0123456789abcdef0123456789abcdef01234567'
$hex = '01' * 32
$values = [ordered]@{
    REFLINE_COMMIT = $commit; POSTGRES_PASSWORD = 'synthetic'; DATABASE_URL = 'postgres://refline:synthetic@postgres:5432/refline?sslmode=disable'
    APP_ORIGIN = 'https://refline.example.com'; GITHUB_CLIENT_ID = 'synthetic'; GITHUB_CLIENT_SECRET = 'synthetic'
    GITHUB_CALLBACK_URL = 'https://refline.example.com/api/v1/auth/github/callback'; GITHUB_APP_SLUG = 'synthetic'; GITHUB_WEBHOOK_SECRET = $hex
    TOKEN_ENCRYPTION_KEY = $hex; SESSION_SECRET = $hex; LOGIN_PROXY_HMAC_KEY = $hex
}
# These have defaults or are optional. Values from the caller must not change the result.
$unset = 'COMPOSE_PROJECT_NAME', 'COMPOSE_FILE', 'COMPOSE_PROFILES', 'REFLINE_PROJECT', 'REFLINE_FRONTEND_PORT', 'REFLINE_API_PORT', 'REFLINE_DEPLOYMENT_MODE', 'API_INTERNAL_URL', 'DATABASE_MIGRATION_URL'
$callerEnvironment = @{}
@($values.Keys) + $unset | ForEach-Object { $callerEnvironment[$_] = [Environment]::GetEnvironmentVariable($_) }
# An empty file keeps Compose from reading the developer's .env.
$emptyEnvFile = [IO.Path]::GetTempFileName()

function Get-Config {
    $json = & $DockerPath compose --env-file $emptyEnvFile -f $composeFile --profile tools config --format json 2>$null
    $code = $LASTEXITCODE
    $global:LASTEXITCODE = 0
    if ($code -ne 0) { return $null }
    return $json | ConvertFrom-Json
}

function Assert([bool]$Condition, [string]$Message) {
    if (-not $Condition) { throw "FAIL $Message" }
    Write-Host "PASS $Message"
}

function Get-Names($Object) { if ($null -eq $Object) { return @() }; return @($Object.PSObject.Properties.Name | Sort-Object) }

try {
    $unset | ForEach-Object { [Environment]::SetEnvironmentVariable($_, $null) }
    $values.GetEnumerator() | ForEach-Object { [Environment]::SetEnvironmentVariable($_.Key, $_.Value) }

    $config = Get-Config
    Assert ($null -ne $config) 'configuration is valid with every required value'
    $services = $config.services
    Assert ($config.name -ceq 'refline-prod') 'project is refline-prod by default'
    Assert (((Get-Names $services) -join ',') -ceq 'api,frontend,migrate,postgres') 'only the four known services exist'

    foreach ($name in 'postgres', 'migrate') { Assert (@($services.$name.ports | Where-Object { $_ }).Count -eq 0) "$name publishes no port" }
    foreach ($entry in @(@('frontend', '3200'), @('api', '8200'))) {
        $ports = @($services.($entry[0]).ports)
        Assert ($ports.Count -eq 1 -and $ports[0].host_ip -ceq '127.0.0.1' -and "$($ports[0].published)" -ceq $entry[1]) "$($entry[0]) publishes only 127.0.0.1:$($entry[1])"
    }

    foreach ($entry in @(@('postgres', 'data'), @('migrate', 'data'), @('frontend', 'web'), @('api', 'data,web'))) {
        Assert (((Get-Names $services.($entry[0]).networks) -join ',') -ceq $entry[1]) "$($entry[0]) uses network $($entry[1])"
    }
    Assert ($config.networks.data.internal -eq $true -and -not $config.networks.web.internal) 'network data is internal and web is not'

    $images = @{ postgres = 'postgres:18.7'; api = "ghcr.io/err0r4o4-dev/refline-api:$commit"; migrate = "ghcr.io/err0r4o4-dev/refline-api:$commit"; frontend = "ghcr.io/err0r4o4-dev/refline-frontend:$commit" }
    $memory = @{ postgres = 1GB; migrate = 256MB; api = 512MB; frontend = 1GB }
    foreach ($name in 'postgres', 'migrate', 'api', 'frontend') {
        $service = $services.$name
        Assert ($service.image -ceq $images[$name] -and -not $service.build) "$name uses the released image and no build"
        $limit = $service.mem_limit ?? $service.deploy.resources.limits.memory
        Assert ([long]$limit -eq $memory[$name]) "$name memory limit"
        $restart = if ($name -eq 'migrate') { 'no' } else { 'unless-stopped' }
        Assert ($service.restart -ceq $restart) "$name restart policy is $restart"
        if ($name -ne 'migrate') {
            Assert ($service.logging.driver -ceq 'json-file' -and $service.logging.options.'max-size' -ceq '10m' -and $service.logging.options.'max-file' -ceq '3') "$name rotates its logs"
            Assert (-not $service.profiles -and 'migrate' -notin (Get-Names $service.depends_on)) "$name starts by default and does not depend on migrate"
        }
    }
    Assert ((@($services.migrate.profiles) -join ',') -ceq 'tools' -and (@($services.migrate.command) -join ' ') -ceq 'migrate up') 'migrate runs only on request'
    Assert ($services.api.depends_on.postgres.condition -ceq 'service_healthy') 'api waits for a healthy postgres'

    $volumes = @($services.postgres.volumes)
    Assert ($volumes.Count -eq 1 -and $volumes[0].type -ceq 'volume' -and $volumes[0].target -ceq '/var/lib/postgresql' -and $config.volumes.($volumes[0].source).name -ceq 'refline-prod_postgres-data') 'postgres stores its data in the volume of this project'

    foreach ($name in 'api', 'frontend') {
        Assert ($services.$name.environment.LOGIN_PROXY_HMAC_KEY -ceq $hex -and $services.$name.environment.REFLINE_DEPLOYMENT_MODE -ceq 'self-hosted') "$name receives the login key in self-hosted mode"
    }
    Assert ($services.frontend.environment.API_INTERNAL_URL -ceq 'http://api:8080') 'frontend reaches the API inside the stack'
    $frontendNames = Get-Names $services.frontend.environment
    foreach ($secret in 'DATABASE_URL', 'POSTGRES_PASSWORD', 'TOKEN_ENCRYPTION_KEY', 'SESSION_SECRET', 'GITHUB_CLIENT_SECRET', 'GITHUB_APP_PRIVATE_KEY', 'GITHUB_WEBHOOK_SECRET', 'AI_API_KEY') {
        Assert ($secret -notin $frontendNames) "frontend does not receive $secret"
    }

    # The fixed values must win over the environment of the caller.
    $env:REFLINE_DEPLOYMENT_MODE = 'local'; $env:API_INTERNAL_URL = 'http://other.invalid'; $env:REFLINE_PROJECT = 'refline-rehearsal'; $env:REFLINE_FRONTEND_PORT = '3201'; $env:REFLINE_API_PORT = '8201'
    $rehearsal = Get-Config
    Assert ($rehearsal.name -ceq 'refline-rehearsal' -and $rehearsal.volumes.'postgres-data'.name -ceq 'refline-rehearsal_postgres-data') 'REFLINE_PROJECT separates the project and its volume'
    Assert ("$($rehearsal.services.frontend.ports[0].published)" -ceq '3201' -and "$($rehearsal.services.api.ports[0].published)" -ceq '8201') 'the rehearsal ports are variables'
    Assert ($rehearsal.services.frontend.environment.REFLINE_DEPLOYMENT_MODE -ceq 'self-hosted' -and $rehearsal.services.frontend.environment.API_INTERNAL_URL -ceq 'http://api:8080') 'mode and internal URL are fixed'

    foreach ($name in 'LOGIN_PROXY_HMAC_KEY', 'REFLINE_COMMIT', 'POSTGRES_PASSWORD', 'TOKEN_ENCRYPTION_KEY') {
        [Environment]::SetEnvironmentVariable($name, $null)
        Assert ($null -eq (Get-Config)) "configuration fails without $name"
        [Environment]::SetEnvironmentVariable($name, $values[$name])
    }

    # Every variable of the stack appears in the sample, and the sample holds no real value.
    $sample = Get-Content -LiteralPath (Join-Path $repoRoot 'tools/vm/env.sample')
    $sampleNames = @($sample | Where-Object { $_ -match '^#?\s?([A-Z][A-Z0-9_]*)=' } | ForEach-Object { $Matches[1] })
    $placeholders = @{}
    $sample | Where-Object { $_ -match "^([A-Z][A-Z0-9_]*)='(.*)'$" } | ForEach-Object { $placeholders[$Matches[1]] = $Matches[2] }
    foreach ($name in 'SESSION_SECRET', 'GITHUB_WEBHOOK_SECRET') { Assert ($placeholders[$name].Length -lt 32) "the API refuses the placeholder of $name" }
    foreach ($name in 'TOKEN_ENCRYPTION_KEY', 'LOGIN_PROXY_HMAC_KEY') { Assert ($placeholders[$name] -notmatch '^[0-9a-fA-F]{64}$') "the API refuses the placeholder of $name" }
    $used = @([regex]::Matches((Get-Content -Raw -LiteralPath $composeFile), '(?<!\$)\$\{([A-Z][A-Z0-9_]*)') | ForEach-Object { $_.Groups[1].Value } | Where-Object { $_ -ne 'REFLINE_COMMIT' } | Sort-Object -Unique)
    $missing = @($used | Where-Object { $_ -notin $sampleNames })
    Assert ($missing.Count -eq 0) "env.sample lists every variable $($missing -join ',')"
} finally {
    Remove-Item -LiteralPath $emptyEnvFile
    $callerEnvironment.GetEnumerator() | ForEach-Object { [Environment]::SetEnvironmentVariable($_.Key, $_.Value) }
}
exit 0
