param(
    [Parameter(Position = 0)]
    [string]$Action = '',

    [string]$BaseUrl = '',
    [int]$Users = 0,
    [string]$RunId = '',
    [string]$SeedId = '',
    [int]$Vus = 0,
    [string]$Duration = '',
    [switch]$NoMetrics,
    [string]$PrometheusUrl = '',
    [string[]]$ExtraArgs = @(),
    [string]$K6 = '',

    [Alias('h')]
    [switch]$Help
)

$ErrorActionPreference = 'Stop'

$HelpText = @'
Usage:
  .\load\run.ps1 <seed|smoke|average|stress> [options]

Actions:
  seed      Create users, posts, chats and the seed pool for scenarios
  smoke     Quick smoke scenario
  average   Typical load scenario
  stress    Maximum load scenario

Options:
  -BaseUrl URL          Target stand root (default: $env:BASE_URL or
                        http://localhost:30080, local K8s NodePort)
  -Users N              Number of users for seed (default: $env:SEED_USERS or 300)
  -RunId ID             Seed run id (default: random)
  -SeedId ID            Seed pool id for scenarios (default: latest.json)
  -Vus N                VUs for smoke/average
  -Duration D           Duration for smoke/average (e.g. 5m, 30s)
  -NoMetrics            Disable k6 Prometheus remote write (average/stress)
  -PrometheusUrl URL    Prometheus remote-write URL (default:
                        $env:K6_PROMETHEUS_RW_SERVER_URL or
                        http://localhost:30090/api/v1/write, K8s NodePort)
  -ExtraArgs "ARGS"     Additional k6 flags, e.g. "-e WS_PAIRS=0 -e THINK_MEAN=0.5"
  -K6 PATH              k6 binary (default: $env:K6 or k6)
  -Help                  Show this help

Examples:
  .\load\run.ps1 seed -BaseUrl http://192.168.1.10:30080 -Users 30 -RunId test01
  .\load\run.ps1 smoke -BaseUrl http://192.168.1.10:30080 -SeedId test01
  .\load\run.ps1 average -BaseUrl http://192.168.1.10:30080 -SeedId test01 `
      -NoMetrics -Vus 10 -Duration 5m
  .\load\run.ps1 average -NoMetrics -ExtraArgs "-e WS_PAIRS=0 -e THINK_MEAN=0.5"
'@

function Fail {
    param(
        [string]$Message,
        [int]$Code = 2
    )
    [Console]::Error.WriteLine("error: $Message")
    exit $Code
}

if ($Help -or $Action -eq 'help' -or $Action -eq '') {
    if ($Help -or $Action -eq 'help') {
        Write-Output $HelpText
        exit 0
    }
    [Console]::Error.WriteLine($HelpText)
    exit 2
}

if (@('seed', 'smoke', 'average', 'stress') -notcontains $Action) {
    Fail "unknown action '$Action' (expected: seed, smoke, average or stress)"
}

if (-not $BaseUrl) {
    if ($env:BASE_URL) {
        $BaseUrl = $env:BASE_URL
    } else {
        $BaseUrl = 'http://localhost:30080'
    }
}
if (-not $BaseUrl.Trim()) {
    Fail '-BaseUrl must not be empty'
}

if ($Action -eq 'seed') {
    if ($PSBoundParameters.ContainsKey('SeedId')) {
        Fail '-SeedId is only valid for scenario actions'
    }
    if ($PSBoundParameters.ContainsKey('Vus')) {
        Fail '-Vus is only valid for smoke/average'
    }
    if ($PSBoundParameters.ContainsKey('Duration')) {
        Fail '-Duration is only valid for smoke/average'
    }
} else {
    if ($PSBoundParameters.ContainsKey('RunId')) {
        Fail '-RunId is only valid for seed'
    }
    if ($PSBoundParameters.ContainsKey('Users')) {
        Fail '-Users is only valid for seed'
    }
    if ($Action -eq 'stress') {
        if ($PSBoundParameters.ContainsKey('Vus')) {
            Fail '-Vus is not used by stress (use -ExtraArgs "-e MAX_VUS=...")'
        }
        if ($PSBoundParameters.ContainsKey('Duration')) {
            Fail '-Duration is not used by stress (use -ExtraArgs "-e RAMP1=...")'
        }
    }
    if ($PSBoundParameters.ContainsKey('Vus') -and $Vus -lt 1) {
        Fail "-Vus must be a positive integer, got: $Vus"
    }
    if ($PSBoundParameters.ContainsKey('Duration') -and -not $Duration.Trim()) {
        Fail '-Duration must not be empty'
    }
}

$usersCount = 300
if ($Action -eq 'seed') {
    if ($PSBoundParameters.ContainsKey('Users')) {
        if ($Users -lt 1) {
            Fail "-Users must be a positive integer, got: $Users"
        }
        $usersCount = $Users
    } elseif ($env:SEED_USERS) {
        $parsedUsers = 0
        if (-not [int]::TryParse($env:SEED_USERS, [ref]$parsedUsers) -or $parsedUsers -lt 1) {
            Fail "SEED_USERS must be a positive integer, got: $($env:SEED_USERS)"
        }
        $usersCount = $parsedUsers
    }
}

if (-not $PrometheusUrl) {
    if ($env:K6_PROMETHEUS_RW_SERVER_URL) {
        $PrometheusUrl = $env:K6_PROMETHEUS_RW_SERVER_URL
    } else {
        $PrometheusUrl = 'http://localhost:30090/api/v1/write'
    }
}

if (-not $K6) {
    if ($env:K6) {
        $K6 = $env:K6
    } else {
        $K6 = 'k6'
    }
}

$k6Command = Get-Command $K6 -ErrorAction SilentlyContinue
if ($null -eq $k6Command) {
    Fail "k6 not found: $K6 (install k6 v2.x or set K6=/path/to/k6)" 127
}
$k6Exe = $K6
if ($k6Command.CommandType -eq 'Application') {
    $k6Exe = $k6Command.Source
}

$extra = @()
foreach ($part in $ExtraArgs) {
    if ($null -eq $part) {
        continue
    }
    foreach ($token in ($part -split '\s+')) {
        if ($token) {
            $extra += $token
        }
    }
}

$runArgs = @('run', '-e', "BASE_URL=$BaseUrl")
if ($Action -eq 'seed') {
    $runArgs += @('-e', "USERS=$usersCount")
    if ($RunId) {
        $runArgs += @('-e', "RUN_ID=$RunId")
    }
    $scriptPath = 'load/seed.js'
} else {
    if ($SeedId) {
        $runArgs += @('-e', "SEED_ID=$SeedId")
    }
    if ($Vus -gt 0) {
        $runArgs += @('-e', "VUS=$Vus")
    }
    if ($Duration) {
        $runArgs += @('-e', "DURATION=$Duration")
    }
    if (($Action -eq 'average' -or $Action -eq 'stress') -and -not $NoMetrics) {
        $runArgs += @('-o', 'experimental-prometheus-rw')
    }
    $scriptPath = "load/scenarios/$Action.js"
}

if ($extra.Count -gt 0) {
    $runArgs += $extra
}
$runArgs += $scriptPath

$repoRoot = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$oldTrendStats = $env:K6_PROMETHEUS_RW_TREND_STATS
$oldServerUrl = $env:K6_PROMETHEUS_RW_SERVER_URL
$exitCode = 0

Push-Location $repoRoot
try {
    if (-not $env:K6_PROMETHEUS_RW_TREND_STATS) {
        $env:K6_PROMETHEUS_RW_TREND_STATS = 'avg,min,med,max,p(95),p(99)'
    }
    $env:K6_PROMETHEUS_RW_SERVER_URL = $PrometheusUrl

    & $k6Exe @runArgs
    $exitCode = $LASTEXITCODE
} finally {
    if ($null -eq $oldTrendStats) {
        Remove-Item Env:K6_PROMETHEUS_RW_TREND_STATS -ErrorAction SilentlyContinue
    } else {
        $env:K6_PROMETHEUS_RW_TREND_STATS = $oldTrendStats
    }
    if ($null -eq $oldServerUrl) {
        Remove-Item Env:K6_PROMETHEUS_RW_SERVER_URL -ErrorAction SilentlyContinue
    } else {
        $env:K6_PROMETHEUS_RW_SERVER_URL = $oldServerUrl
    }
    Pop-Location
}

exit $exitCode
