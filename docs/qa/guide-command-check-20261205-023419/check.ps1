$ErrorActionPreference = 'Stop'
$MedoBase = 'http://127.0.0.1:56716'
$MedoHeaders = @{}
$MedoLastResult = $null

function Run-MedoMethod {
    [CmdletBinding()]
    param(
        [Parameter(Mandatory = $true)]
        [ValidateRange(1, 57)]
        [int]$Method,

        [ValidateRange(0, 20)]
        [int]$Variant = 0,

        [ValidateRange(1, 100)]
        [int]$Trials = 1,

        [ValidateSet('auto', 'simulation', 'offline', 'local-endpoint')]
        [string]$Mode = 'auto',

        [hashtable]$Options = @{},
        [switch]$Confirmed
    )

    if ($Mode -eq 'auto') {
        if ($Method -le 23) { $Mode = 'simulation' }
        elseif ($Method -eq 42) { $Mode = 'local-endpoint' }
        else { $Mode = 'offline' }
    }
    if ($Mode -eq 'local-endpoint' -and -not $Confirmed) {
        throw 'Local endpoint traffic requires -Confirmed.'
    }

    $MedoConfig = @{
        Method = $Method
        Variant = $Variant
        Trials = $Trials
        Execution = $Mode
        Confirmed = [bool]$Confirmed
    }
    foreach ($MedoKey in $Options.Keys) {
        if (@('Method', 'Variant', 'Trials', 'Execution', 'Confirmed') -contains $MedoKey) {
            throw "Use function parameters for reserved field: $MedoKey"
        }
        $MedoConfig[$MedoKey] = $Options[$MedoKey]
    }

    $MedoSession = Invoke-RestMethod -Uri "$MedoBase/api/v1/session" -ErrorAction Stop
    $script:MedoHeaders = @{ 'X-Medo-Token' = $MedoSession.Token }
    $MedoJson = $MedoConfig | ConvertTo-Json -Depth 20
    $MedoBody = [System.Text.Encoding]::UTF8.GetBytes($MedoJson)
    $MedoRequest = @{
        Method = 'Post'
        Headers = $script:MedoHeaders
        ContentType = 'application/json; charset=utf-8'
        Body = $MedoBody
        TimeoutSec = 45
        ErrorAction = 'Stop'
    }
    $MedoCheck = Invoke-RestMethod @MedoRequest -Uri "$MedoBase/api/v1/experiments/validate"
    if (-not $MedoCheck.Available) {
        throw ('Method unavailable: ' + ($MedoCheck.Missing -join '; '))
    }
    $MedoResult = Invoke-RestMethod @MedoRequest -Uri "$MedoBase/api/v1/experiments/run"
    $script:MedoLastResult = $MedoResult
    return $MedoResult
}
$MedoDocRuns = @()
$MedoDocCommand = 'Run-MedoMethod -Method 1 -Variant 3'
$MedoDocResult = Run-MedoMethod -Method 1 -Variant 3
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 1 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 1 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 2 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 2 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 2 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 2 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 3 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 3 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 3 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 3 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 4 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 4 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 4 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 4 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 5 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 5 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 5 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 5 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 6 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 6 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 6 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 6 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 7 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 7 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 7 -Variant 5'
$MedoDocResult = Run-MedoMethod -Method 7 -Variant 5
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 8 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 8 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 9 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 9 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 10 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 10 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 11 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 11 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 3 -Variant 0 -Options @{ Profile = ''permissive'' }'
$MedoDocResult = Run-MedoMethod -Method 3 -Variant 0 -Options @{ Profile = 'permissive' }
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 12 -Variant 0 -Options @{ Profile = ''permissive'' }'
$MedoDocResult = Run-MedoMethod -Method 12 -Variant 0 -Options @{ Profile = 'permissive' }
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 13 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 13 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 14 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 14 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 15 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 15 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 15 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 15 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 16 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 16 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 16 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 16 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 17 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 17 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 18 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 18 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 18 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 18 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 19 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 19 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 20 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 20 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 21 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 21 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 21 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 21 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 22 -Variant 8 -Options @{ Profile = ''packet-budget'' }'
$MedoDocResult = Run-MedoMethod -Method 22 -Variant 8 -Options @{ Profile = 'packet-budget' }
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 22 -Variant 10 -Options @{ Profile = ''packet-budget'' }'
$MedoDocResult = Run-MedoMethod -Method 22 -Variant 10 -Options @{ Profile = 'packet-budget' }
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 23 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 23 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 24 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 24 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 24 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 24 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 24 -Variant 0 -Mode local-endpoint -Confirmed'
$MedoDocResult = Run-MedoMethod -Method 24 -Variant 0 -Mode local-endpoint -Confirmed
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 25 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 25 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 25 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 25 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 25 -Variant 0 -Mode local-endpoint -Confirmed'
$MedoDocResult = Run-MedoMethod -Method 25 -Variant 0 -Mode local-endpoint -Confirmed
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 26 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 26 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 26 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 26 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 26 -Variant 0 -Mode local-endpoint -Confirmed'
$MedoDocResult = Run-MedoMethod -Method 26 -Variant 0 -Mode local-endpoint -Confirmed
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 27 -Variant 2'
$MedoDocResult = Run-MedoMethod -Method 27 -Variant 2
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 27 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 27 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 27 -Variant 0 -Mode local-endpoint -Confirmed'
$MedoDocResult = Run-MedoMethod -Method 27 -Variant 0 -Mode local-endpoint -Confirmed
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 28 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 28 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 28 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 28 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 28 -Variant 0 -Mode local-endpoint -Confirmed'
$MedoDocResult = Run-MedoMethod -Method 28 -Variant 0 -Mode local-endpoint -Confirmed
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 29 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 29 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 29 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 29 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 29 -Variant 0 -Mode local-endpoint -Confirmed'
$MedoDocResult = Run-MedoMethod -Method 29 -Variant 0 -Mode local-endpoint -Confirmed
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 30 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 30 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 30 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 30 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 30 -Variant 0 -Mode local-endpoint -Confirmed'
$MedoDocResult = Run-MedoMethod -Method 30 -Variant 0 -Mode local-endpoint -Confirmed
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 31 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 31 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 31 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 31 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 32 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 32 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 32 -Variant 2'
$MedoDocResult = Run-MedoMethod -Method 32 -Variant 2
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 33 -Variant 2'
$MedoDocResult = Run-MedoMethod -Method 33 -Variant 2
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 33 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 33 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 34 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 34 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 34 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 34 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 35 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 35 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 35 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 35 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 36 -Variant 3'
$MedoDocResult = Run-MedoMethod -Method 36 -Variant 3
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 36 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 36 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 37 -Variant 2'
$MedoDocResult = Run-MedoMethod -Method 37 -Variant 2
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 37 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 37 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 37 -Variant 0 -Mode local-endpoint -Confirmed'
$MedoDocResult = Run-MedoMethod -Method 37 -Variant 0 -Mode local-endpoint -Confirmed
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 38 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 38 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 38 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 38 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 38 -Variant 0 -Mode local-endpoint -Confirmed'
$MedoDocResult = Run-MedoMethod -Method 38 -Variant 0 -Mode local-endpoint -Confirmed
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 39 -Variant 3'
$MedoDocResult = Run-MedoMethod -Method 39 -Variant 3
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 39 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 39 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 39 -Variant 0 -Mode local-endpoint -Confirmed'
$MedoDocResult = Run-MedoMethod -Method 39 -Variant 0 -Mode local-endpoint -Confirmed
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 40 -Variant 0 -Options @{ Padding = 256 }'
$MedoDocResult = Run-MedoMethod -Method 40 -Variant 0 -Options @{ Padding = 256 }
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 40 -Variant 0 -Options @{ Padding = 4096 }'
$MedoDocResult = Run-MedoMethod -Method 40 -Variant 0 -Options @{ Padding = 4096 }
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 40 -Variant 0 -Mode local-endpoint -Confirmed -Options @{ Padding = 4096 }'
$MedoDocResult = Run-MedoMethod -Method 40 -Variant 0 -Mode local-endpoint -Confirmed -Options @{ Padding = 4096 }
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 41 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 41 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 41 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 41 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 42 -Variant 0 -Mode local-endpoint -Confirmed'
$MedoDocResult = Run-MedoMethod -Method 42 -Variant 0 -Mode local-endpoint -Confirmed
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 43 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 43 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 43 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 43 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 43 -Variant 0 -Mode local-endpoint -Confirmed'
$MedoDocResult = Run-MedoMethod -Method 43 -Variant 0 -Mode local-endpoint -Confirmed
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 44 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 44 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 44 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 44 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 44 -Variant 0 -Mode local-endpoint -Confirmed'
$MedoDocResult = Run-MedoMethod -Method 44 -Variant 0 -Mode local-endpoint -Confirmed
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 45 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 45 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 45 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 45 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 46 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 46 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 46 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 46 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 47 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 47 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 47 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 47 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 48 -Variant 0 -Options @{ Protocol = ''ipv4'' }'
$MedoDocResult = Run-MedoMethod -Method 48 -Variant 0 -Options @{ Protocol = 'ipv4' }
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 48 -Variant 1 -Options @{ Protocol = ''ipv4'' }'
$MedoDocResult = Run-MedoMethod -Method 48 -Variant 1 -Options @{ Protocol = 'ipv4' }
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 49 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 49 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 49 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 49 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 50 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 50 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 50 -Variant 2'
$MedoDocResult = Run-MedoMethod -Method 50 -Variant 2
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 51 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 51 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 51 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 51 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 51 -Variant 1 -Mode local-endpoint -Confirmed'
$MedoDocResult = Run-MedoMethod -Method 51 -Variant 1 -Mode local-endpoint -Confirmed
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 52 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 52 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 52 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 52 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 52 -Variant 1 -Mode local-endpoint -Confirmed'
$MedoDocResult = Run-MedoMethod -Method 52 -Variant 1 -Mode local-endpoint -Confirmed
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 53 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 53 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 53 -Variant 5'
$MedoDocResult = Run-MedoMethod -Method 53 -Variant 5
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 53 -Variant 5 -Mode local-endpoint -Confirmed'
$MedoDocResult = Run-MedoMethod -Method 53 -Variant 5 -Mode local-endpoint -Confirmed
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 54 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 54 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 54 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 54 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 54 -Variant 1 -Mode local-endpoint -Confirmed'
$MedoDocResult = Run-MedoMethod -Method 54 -Variant 1 -Mode local-endpoint -Confirmed
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 55 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 55 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 55 -Variant 2'
$MedoDocResult = Run-MedoMethod -Method 55 -Variant 2
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 56 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 56 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 56 -Variant 1'
$MedoDocResult = Run-MedoMethod -Method 56 -Variant 1
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 57 -Variant 0'
$MedoDocResult = Run-MedoMethod -Method 57 -Variant 0
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoDocCommand = 'Run-MedoMethod -Method 57 -Variant 7'
$MedoDocResult = Run-MedoMethod -Method 57 -Variant 7
if (-not $MedoDocResult.ID) { throw ('No run ID: ' + $MedoDocCommand) }
$MedoDocRuns += [pscustomobject]@{
    Command = $MedoDocCommand; ID = $MedoDocResult.ID; Method = $MedoDocResult.Method
    Outcome = $MedoDocResult.Outcome; Execution = $MedoDocResult.Execution
}
$MedoRequest = "GET /lab HTTP/1.1`r`nHost: example.test`r`n`r`n"
Run-MedoMethod -Method 54 -Variant 1 -Options @{
    Input = $MedoRequest
    SegmentSize = 8
} | Out-Null
# Urgent pointer/application delivery are separately labeled hypotheses.
Run-MedoMethod -Method 55 -Variant 2 -Options @{
    TCPResearch = @{ UrgentPointer = 4; ApplicationMode = 'inline-hypothesis'; IPVersion = 4 }
}
Run-MedoMethod -Method 55 -Variant 15 -Options @{
    TCPResearch = @{ ApplicationMode = 'oob-hypothesis' }
}

# A TFO option/cookie is visible evidence, not proof that the cookie is valid.
Run-MedoMethod -Method 56 -Variant 1 -Options @{
    TCPResearch = @{ CookieState = 'present-unverified'; IPVersion = 4 }
}

# MSS/MTU values are explicit fixture assumptions, not path measurements.
Run-MedoMethod -Method 57 -Variant 6 -Options @{
    TCPResearch = @{
        ClientMSS = 1200
        ServerMSS = 536
        IPVersion = 4
        PathMTU = 1500
        CaptureOffload = 'disabled'
    }
} | Out-Null
$MedoPcapFixture = Run-MedoMethod -Method 55 -Variant 2
$MedoPcapArtifact = $MedoPcapFixture.Artifacts | Where-Object Name -eq 'experiment.pcap'
if (-not $MedoPcapArtifact) { throw 'No generated PCAP available for import check.' }
$MedoTestData = 'D:\my appppppppppppsssssss\a new anti dpi mine\codex app\docs\qa\guide-command-check-20261205-023419\data'
$MedoPcapPath = Join-Path $MedoTestData ('experiments\method55\' + $MedoPcapFixture.ID + '\experiment.pcap')
$MedoPcapBytes = [System.IO.File]::ReadAllBytes($MedoPcapPath)
$MedoImported = Run-MedoMethod -Method 55 -Options @{ InputBase64 = [Convert]::ToBase64String($MedoPcapBytes) }
if (-not $MedoImported.ID) { throw 'Imported PCAP recipe failed.' }
if (-not $MedoLastResult) { throw 'Run a method first.' }
$MedoRunId = $MedoLastResult.ID
$MedoExportDir = Join-Path (Get-Location) ('exports\' + $MedoRunId + '-' + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $MedoExportDir -ErrorAction Stop | Out-Null
$MedoEncoding = New-Object System.Text.UTF8Encoding($false)
$MedoSavedJson = $MedoLastResult | ConvertTo-Json -Depth 100
[System.IO.File]::WriteAllText((Join-Path $MedoExportDir 'result.json'), $MedoSavedJson, $MedoEncoding)

$MedoArtifacts = Invoke-RestMethod `
    "$MedoBase/api/v1/experiments/runs/$MedoRunId/artifacts" -Headers $MedoHeaders
$MedoArtifacts | Format-Table Name, Bytes, SHA256, Coverage -AutoSize

# Select an artifact actually returned by the server.
$MedoArtifact = $MedoArtifacts | Select-Object -First 1
if ($MedoArtifact) {
    $MedoArtifactName = [Uri]::EscapeDataString($MedoArtifact.Name)
    $MedoOutput = Join-Path $MedoExportDir $MedoArtifact.Name
    Invoke-WebRequest -UseBasicParsing `
        -Uri "$MedoBase/api/v1/experiments/runs/$MedoRunId/artifacts/$MedoArtifactName" `
        -Headers $MedoHeaders -OutFile $MedoOutput
    $MedoDownloadedHash = (Get-FileHash -LiteralPath $MedoOutput -Algorithm SHA256).Hash
    if ($MedoDownloadedHash -ne $MedoArtifact.SHA256) { throw 'Artifact hash mismatch.' }
    Write-Output "Saved and hash-checked: $MedoOutput"
}
$MedoParseChecks = 0
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('U2V0LUxvY2F0aW9uIC1MaXRlcmFsUGF0aCAnRDpcbXkgYXBwcHBwcHBwcHBwcHNzc3Nzc3NcYSBuZXcgYW50aSBkcGkgbWluZVxjb2RleCBhcHAnCi5cc3RhcnQuY21k'))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('U2V0LUxvY2F0aW9uIC1MaXRlcmFsUGF0aCAnRDpcbXkgYXBwcHBwcHBwcHBwcHNzc3Nzc3NcYSBuZXcgYW50aSBkcGkgbWluZVxjb2RleCBhcHAnCi5cYmluXG1lZG9kcGkuZXhlIC0tb3Blbj1mYWxzZSAtLWxpc3Rlbj0xMjcuMC4wLjE6ODc4NyAtLWRhdGE9LlxkYXRh'))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('SW52b2tlLVJlc3RNZXRob2QgJ2h0dHA6Ly8xMjcuMC4wLjE6ODc4Ny9hcGkvdjEvaGVhbHRoJw=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('LlxiaW5cbWVkb2RwaS5leGUgLS1vcGVuPWZhbHNlIC0tbGlzdGVuPTEyNy4wLjAuMTo4Nzg4IC0tZGF0YT0uXGRhdGEtcHJhY3RpY2U='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('JE1lZG9CYXNlID0gJ2h0dHA6Ly8xMjcuMC4wLjE6ODc4NycKJE1lZG9IZWFkZXJzID0gQHt9CiRNZWRvTGFzdFJlc3VsdCA9ICRudWxsCgpmdW5jdGlvbiBSdW4tTWVkb01ldGhvZCB7CiAgICBbQ21kbGV0QmluZGluZygpXQogICAgcGFyYW0oCiAgICAgICAgW1BhcmFtZXRlcihNYW5kYXRvcnkgPSAkdHJ1ZSldCiAgICAgICAgW1ZhbGlkYXRlUmFuZ2UoMSwgNTcpXQogICAgICAgIFtpbnRdJE1ldGhvZCwKCiAgICAgICAgW1ZhbGlkYXRlUmFuZ2UoMCwgMjApXQogICAgICAgIFtpbnRdJFZhcmlhbnQgPSAwLAoKICAgICAgICBbVmFsaWRhdGVSYW5nZSgxLCAxMDApXQogICAgICAgIFtpbnRdJFRyaWFscyA9IDEsCgogICAgICAgIFtWYWxpZGF0ZVNldCgnYXV0bycsICdzaW11bGF0aW9uJywgJ29mZmxpbmUnLCAnbG9jYWwtZW5kcG9pbnQnKV0KICAgICAgICBbc3RyaW5nXSRNb2RlID0gJ2F1dG8nLAoKICAgICAgICBbaGFzaHRhYmxlXSRPcHRpb25zID0gQHt9LAogICAgICAgIFtzd2l0Y2hdJENvbmZpcm1lZAogICAgKQoKICAgIGlmICgkTW9kZSAtZXEgJ2F1dG8nKSB7CiAgICAgICAgaWYgKCRNZXRob2QgLWxlIDIzKSB7ICRNb2RlID0gJ3NpbXVsYXRpb24nIH0KICAgICAgICBlbHNlaWYgKCRNZXRob2QgLWVxIDQyKSB7ICRNb2RlID0gJ2xvY2FsLWVuZHBvaW50JyB9CiAgICAgICAgZWxzZSB7ICRNb2RlID0gJ29mZmxpbmUnIH0KICAgIH0KICAgIGlmICgkTW9kZSAtZXEgJ2xvY2FsLWVuZHBvaW50JyAtYW5kIC1ub3QgJENvbmZpcm1lZCkgewogICAgICAgIHRocm93ICdMb2NhbCBlbmRwb2ludCB0cmFmZmljIHJlcXVpcmVzIC1Db25maXJtZWQuJwogICAgfQoKICAgICRNZWRvQ29uZmlnID0gQHsKICAgICAgICBNZXRob2QgPSAkTWV0aG9kCiAgICAgICAgVmFyaWFudCA9ICRWYXJpYW50CiAgICAgICAgVHJpYWxzID0gJFRyaWFscwogICAgICAgIEV4ZWN1dGlvbiA9ICRNb2RlCiAgICAgICAgQ29uZmlybWVkID0gW2Jvb2xdJENvbmZpcm1lZAogICAgfQogICAgZm9yZWFjaCAoJE1lZG9LZXkgaW4gJE9wdGlvbnMuS2V5cykgewogICAgICAgIGlmIChAKCdNZXRob2QnLCAnVmFyaWFudCcsICdUcmlhbHMnLCAnRXhlY3V0aW9uJywgJ0NvbmZpcm1lZCcpIC1jb250YWlucyAkTWVkb0tleSkgewogICAgICAgICAgICB0aHJvdyAiVXNlIGZ1bmN0aW9uIHBhcmFtZXRlcnMgZm9yIHJlc2VydmVkIGZpZWxkOiAkTWVkb0tleSIKICAgICAgICB9CiAgICAgICAgJE1lZG9Db25maWdbJE1lZG9LZXldID0gJE9wdGlvbnNbJE1lZG9LZXldCiAgICB9CgogICAgJE1lZG9TZXNzaW9uID0gSW52b2tlLVJlc3RNZXRob2QgLVVyaSAiJE1lZG9CYXNlL2FwaS92MS9zZXNzaW9uIiAtRXJyb3JBY3Rpb24gU3RvcAogICAgJHNjcmlwdDpNZWRvSGVhZGVycyA9IEB7ICdYLU1lZG8tVG9rZW4nID0gJE1lZG9TZXNzaW9uLlRva2VuIH0KICAgICRNZWRvSnNvbiA9ICRNZWRvQ29uZmlnIHwgQ29udmVydFRvLUpzb24gLURlcHRoIDIwCiAgICAkTWVkb0JvZHkgPSBbU3lzdGVtLlRleHQuRW5jb2RpbmddOjpVVEY4LkdldEJ5dGVzKCRNZWRvSnNvbikKICAgICRNZWRvUmVxdWVzdCA9IEB7CiAgICAgICAgTWV0aG9kID0gJ1Bvc3QnCiAgICAgICAgSGVhZGVycyA9ICRzY3JpcHQ6TWVkb0hlYWRlcnMKICAgICAgICBDb250ZW50VHlwZSA9ICdhcHBsaWNhdGlvbi9qc29uOyBjaGFyc2V0PXV0Zi04JwogICAgICAgIEJvZHkgPSAkTWVkb0JvZHkKICAgICAgICBUaW1lb3V0U2VjID0gNDUKICAgICAgICBFcnJvckFjdGlvbiA9ICdTdG9wJwogICAgfQogICAgJE1lZG9DaGVjayA9IEludm9rZS1SZXN0TWV0aG9kIEBNZWRvUmVxdWVzdCAtVXJpICIkTWVkb0Jhc2UvYXBpL3YxL2V4cGVyaW1lbnRzL3ZhbGlkYXRlIgogICAgaWYgKC1ub3QgJE1lZG9DaGVjay5BdmFpbGFibGUpIHsKICAgICAgICB0aHJvdyAoJ01ldGhvZCB1bmF2YWlsYWJsZTogJyArICgkTWVkb0NoZWNrLk1pc3NpbmcgLWpvaW4gJzsgJykpCiAgICB9CiAgICAkTWVkb1Jlc3VsdCA9IEludm9rZS1SZXN0TWV0aG9kIEBNZWRvUmVxdWVzdCAtVXJpICIkTWVkb0Jhc2UvYXBpL3YxL2V4cGVyaW1lbnRzL3J1biIKICAgICRzY3JpcHQ6TWVkb0xhc3RSZXN1bHQgPSAkTWVkb1Jlc3VsdAogICAgcmV0dXJuICRNZWRvUmVzdWx0Cn0='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('IyBDb3JydXB0ZWQgY2hlY2tzdW0gc3BlY2ltZW4sIHRoZW4gYSB2YWxpZCBjb250cm9sOiBzaW11bGF0aW9uIG9ubHkuClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgMyAtVmFyaWFudCAwClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgMyAtVmFyaWFudCAxCgojIE9mZmxpbmUgcGFyc2VyIGNvbXBhcmlzb24uClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgMjQgLVZhcmlhbnQgMAoKIyBSZWFsLCBwcml2YXRlIGxvY2FsIGVuZHBvaW50IHRlc3Qgd2l0aCBleHBsaWNpdCBjb25maXJtYXRpb24uClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgMjQgLVZhcmlhbnQgMSAtTW9kZSBsb2NhbC1lbmRwb2ludCAtQ29uZmlybWVkCgojIEF1dGhlbnRpY2F0ZWQgcHJpdmF0ZSBRVUlDIG1pZ3JhdGlvbi4KUnVuLU1lZG9NZXRob2QgLU1ldGhvZCA0MiAtQ29uZmlybWVk'))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('JE1lZG9MYXN0UmVzdWx0IHwgU2VsZWN0LU9iamVjdCBJRCwgTWV0aG9kLCBOYW1lLCBFeGVjdXRpb24sIE91dGNvbWUsIENsYXNzaWZpY2F0aW9uCiRNZWRvTGFzdFJlc3VsdC5Bc3Nlc3NtZW50IHwgRm9ybWF0LUxpc3QgKg=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('JE1lZG9TZXNzaW9uID0gSW52b2tlLVJlc3RNZXRob2QgIiRNZWRvQmFzZS9hcGkvdjEvc2Vzc2lvbiIKJE1lZG9IZWFkZXJzID0gQHsgJ1gtTWVkby1Ub2tlbicgPSAkTWVkb1Nlc3Npb24uVG9rZW4gfQokTWVkb0NvbmZpZyA9IEB7IE1ldGhvZCA9IDM7IFRyaWFscyA9IDE7IFZhcmlhbnQgPSAwOyBFeGVjdXRpb24gPSAnc2ltdWxhdGlvbicgfQokTWVkb0JvZHkgPSBbU3lzdGVtLlRleHQuRW5jb2RpbmddOjpVVEY4LkdldEJ5dGVzKCgkTWVkb0NvbmZpZyB8IENvbnZlcnRUby1Kc29uIC1EZXB0aCAyMCkpCkludm9rZS1SZXN0TWV0aG9kIC1NZXRob2QgUG9zdCAtVXJpICIkTWVkb0Jhc2UvYXBpL3YxL2V4cGVyaW1lbnRzL3ZhbGlkYXRlIiBgCiAgICAtSGVhZGVycyAkTWVkb0hlYWRlcnMgLUNvbnRlbnRUeXBlICdhcHBsaWNhdGlvbi9qc29uJyAtQm9keSAkTWVkb0JvZHkKSW52b2tlLVJlc3RNZXRob2QgLU1ldGhvZCBQb3N0IC1VcmkgIiRNZWRvQmFzZS9hcGkvdjEvZXhwZXJpbWVudHMvcnVuIiBgCiAgICAtSGVhZGVycyAkTWVkb0hlYWRlcnMgLUNvbnRlbnRUeXBlICdhcHBsaWNhdGlvbi9qc29uJyAtQm9keSAkTWVkb0JvZHk='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('JE1lZG9CYXNlID0gJ2h0dHA6Ly8xMjcuMC4wLjE6ODc4NycKJE1lZG9TZXNzaW9uID0gSW52b2tlLVJlc3RNZXRob2QgIiRNZWRvQmFzZS9hcGkvdjEvc2Vzc2lvbiIKJE1lZG9IZWFkZXJzID0gQHsgJ1gtTWVkby1Ub2tlbicgPSAkTWVkb1Nlc3Npb24uVG9rZW4gfQpJbnZva2UtUmVzdE1ldGhvZCAiJE1lZG9CYXNlL2FwaS92MS9leHBlcmltZW50cy9zdGF0dXMiIC1IZWFkZXJzICRNZWRvSGVhZGVycwpJbnZva2UtUmVzdE1ldGhvZCAtTWV0aG9kIFBvc3QgLVVyaSAiJE1lZG9CYXNlL2FwaS92MS9leHBlcmltZW50cy9jYW5jZWwiIGAKICAgIC1IZWFkZXJzICRNZWRvSGVhZGVycw=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('ICAgJE1lZG9Db250cm9sID0gUnVuLU1lZG9NZXRob2QgLU1ldGhvZCAzIC1WYXJpYW50IDEgLU9wdGlvbnMgQHsgUHJvZmlsZSA9ICdwZXJtaXNzaXZlJyB9CiAgIGBgYAoKMy4gQ2hhbmdlIG9ubHkgdGhlIHZhcmlhbnQgYW5kIHJ1biB0aGUgY29ycnVwdGVkLWNoZWNrc3VtIHNwZWNpbWVuOgoKICAgYGBgcG93ZXJzaGVsbAogICAkTWVkb0NhbmRpZGF0ZSA9IFJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgMyAtVmFyaWFudCAwIC1PcHRpb25zIEB7IFByb2ZpbGUgPSAncGVybWlzc2l2ZScgfQogICBgYGAKCjQuIEluICoqRXhwZXJpbWVudCBoaXN0b3J5KiosIHJlZnJlc2ggYW5kIG9wZW4gYm90aCBydW5zLiBDb21wYXJlIHBlci1wYWNrZXQKICAgY2hlY2tzdW0gZGVjaXNpb25zLCBpbnNwZWN0b3IgYWNjZXB0ZWQgY291bnQsIGVuZHBvaW50IG1vZGVsIGFjY2VwdGVkIGNvdW50LAogICBhbmQgZGl2ZXJnZW5jZS4gVXNlICoqSW5zcGVjdCBmaXh0dXJlKiogdG8gdmlldyB0aGUgZ2VuZXJhdGVkIHBhY2tldCBieXRlcy4KNS4gU2F2ZSBib3RoIEpTT04gcmVzdWx0cyBhbmQgbm90ZSBib3RoIElEcy4gQSBtb2RlbCBkaXNhZ3JlZW1lbnQgaXMgdGhlIG1lYXN1cmVkCiAgIHJlc3VsdCBvZiB0aGlzIGV4cGVyaW1lbnQ7IGFjdHVhbCBlbmRwb2ludCByZWNlaXB0IHdhcyBub3QgbWVhc3VyZWQuCgojIyMgRXhhbXBsZSBCOiBwYXJzZXIgcG9saWN5IGRpc2FncmVlbWVudCDigJQgTWV0aG9kIDI0Cg=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAyNCAtVmFyaWFudCAwIC1Nb2RlIGxvY2FsLWVuZHBvaW50IC1Db25maXJtZWQ='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA0MiAtVHJpYWxzIDEgLUNvbmZpcm1lZA=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('JE1lZG9SZXF1ZXN0ID0gIkdFVCAvbGFiIEhUVFAvMS4xYHJgbkhvc3Q6IGV4YW1wbGUudGVzdGByYG5gcmBuIgpSdW4tTWVkb01ldGhvZCAtTWV0aG9kIDU0IC1WYXJpYW50IDEgLU9wdGlvbnMgQHsKICAgIElucHV0ID0gJE1lZG9SZXF1ZXN0CiAgICBTZWdtZW50U2l6ZSA9IDgKfQ=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('JE1lZG9QY2FwUGF0aCA9IChSZXNvbHZlLVBhdGggLUxpdGVyYWxQYXRoICcuXG15LWNhcHR1cmUucGNhcCcpLlBhdGgKJE1lZG9QY2FwQnl0ZXMgPSBbU3lzdGVtLklPLkZpbGVdOjpSZWFkQWxsQnl0ZXMoJE1lZG9QY2FwUGF0aCkKUnVuLU1lZG9NZXRob2QgLU1ldGhvZCA1NSAtT3B0aW9ucyBAewogICAgSW5wdXRCYXNlNjQgPSBbQ29udmVydF06OlRvQmFzZTY0U3RyaW5nKCRNZWRvUGNhcEJ5dGVzKQp9'))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('IyBVcmdlbnQgcG9pbnRlci9hcHBsaWNhdGlvbiBkZWxpdmVyeSBhcmUgc2VwYXJhdGVseSBsYWJlbGVkIGh5cG90aGVzZXMuClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgNTUgLVZhcmlhbnQgMiAtT3B0aW9ucyBAewogICAgVENQUmVzZWFyY2ggPSBAeyBVcmdlbnRQb2ludGVyID0gNDsgQXBwbGljYXRpb25Nb2RlID0gJ2lubGluZS1oeXBvdGhlc2lzJzsgSVBWZXJzaW9uID0gNCB9Cn0KUnVuLU1lZG9NZXRob2QgLU1ldGhvZCA1NSAtVmFyaWFudCAxNSAtT3B0aW9ucyBAewogICAgVENQUmVzZWFyY2ggPSBAeyBBcHBsaWNhdGlvbk1vZGUgPSAnb29iLWh5cG90aGVzaXMnIH0KfQoKIyBBIFRGTyBvcHRpb24vY29va2llIGlzIHZpc2libGUgZXZpZGVuY2UsIG5vdCBwcm9vZiB0aGF0IHRoZSBjb29raWUgaXMgdmFsaWQuClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgNTYgLVZhcmlhbnQgMSAtT3B0aW9ucyBAewogICAgVENQUmVzZWFyY2ggPSBAeyBDb29raWVTdGF0ZSA9ICdwcmVzZW50LXVudmVyaWZpZWQnOyBJUFZlcnNpb24gPSA0IH0KfQoKIyBNU1MvTVRVIHZhbHVlcyBhcmUgZXhwbGljaXQgZml4dHVyZSBhc3N1bXB0aW9ucywgbm90IHBhdGggbWVhc3VyZW1lbnRzLgpSdW4tTWVkb01ldGhvZCAtTWV0aG9kIDU3IC1WYXJpYW50IDYgLU9wdGlvbnMgQHsKICAgIFRDUFJlc2VhcmNoID0gQHsKICAgICAgICBDbGllbnRNU1MgPSAxMjAwCiAgICAgICAgU2VydmVyTVNTID0gNTM2CiAgICAgICAgSVBWZXJzaW9uID0gNAogICAgICAgIFBhdGhNVFUgPSAxNTAwCiAgICAgICAgQ2FwdHVyZU9mZmxvYWQgPSAnZGlzYWJsZWQnCiAgICB9Cn0='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('IyBUaGUgaGVscGVyIHJlZnJlc2hlcyBNZWRvSGVhZGVycyBvbiBlYWNoIHJ1bi4KSW52b2tlLVJlc3RNZXRob2QgIiRNZWRvQmFzZS9hcGkvdjEvcGFyc2VycyIgLUhlYWRlcnMgJE1lZG9IZWFkZXJzClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgMjQgLU9wdGlvbnMgQHsKICAgIFBhcnNlclByb2ZpbGVzID0gQCgnc3RyaWN0JywgJ2V4cGVyaW1lbnRhbC1jbCcsICdleHBlcmltZW50YWwtdGUnKQp9'))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('aWYgKC1ub3QgJE1lZG9MYXN0UmVzdWx0KSB7IHRocm93ICdSdW4gYSBtZXRob2QgZmlyc3QuJyB9CiRNZWRvUnVuSWQgPSAkTWVkb0xhc3RSZXN1bHQuSUQKJE1lZG9FeHBvcnREaXIgPSBKb2luLVBhdGggKEdldC1Mb2NhdGlvbikgKCdleHBvcnRzXCcgKyAkTWVkb1J1bklkICsgJy0nICsgW0d1aWRdOjpOZXdHdWlkKCkuVG9TdHJpbmcoJ04nKSkKTmV3LUl0ZW0gLUl0ZW1UeXBlIERpcmVjdG9yeSAtUGF0aCAkTWVkb0V4cG9ydERpciAtRXJyb3JBY3Rpb24gU3RvcCB8IE91dC1OdWxsCiRNZWRvRW5jb2RpbmcgPSBOZXctT2JqZWN0IFN5c3RlbS5UZXh0LlVURjhFbmNvZGluZygkZmFsc2UpCiRNZWRvU2F2ZWRKc29uID0gJE1lZG9MYXN0UmVzdWx0IHwgQ29udmVydFRvLUpzb24gLURlcHRoIDEwMApbU3lzdGVtLklPLkZpbGVdOjpXcml0ZUFsbFRleHQoKEpvaW4tUGF0aCAkTWVkb0V4cG9ydERpciAncmVzdWx0Lmpzb24nKSwgJE1lZG9TYXZlZEpzb24sICRNZWRvRW5jb2RpbmcpCgokTWVkb0FydGlmYWN0cyA9IEludm9rZS1SZXN0TWV0aG9kIGAKICAgICIkTWVkb0Jhc2UvYXBpL3YxL2V4cGVyaW1lbnRzL3J1bnMvJE1lZG9SdW5JZC9hcnRpZmFjdHMiIC1IZWFkZXJzICRNZWRvSGVhZGVycwokTWVkb0FydGlmYWN0cyB8IEZvcm1hdC1UYWJsZSBOYW1lLCBCeXRlcywgU0hBMjU2LCBDb3ZlcmFnZSAtQXV0b1NpemUKCiMgU2VsZWN0IGFuIGFydGlmYWN0IGFjdHVhbGx5IHJldHVybmVkIGJ5IHRoZSBzZXJ2ZXIuCiRNZWRvQXJ0aWZhY3QgPSAkTWVkb0FydGlmYWN0cyB8IFNlbGVjdC1PYmplY3QgLUZpcnN0IDEKaWYgKCRNZWRvQXJ0aWZhY3QpIHsKICAgICRNZWRvQXJ0aWZhY3ROYW1lID0gW1VyaV06OkVzY2FwZURhdGFTdHJpbmcoJE1lZG9BcnRpZmFjdC5OYW1lKQogICAgJE1lZG9PdXRwdXQgPSBKb2luLVBhdGggJE1lZG9FeHBvcnREaXIgJE1lZG9BcnRpZmFjdC5OYW1lCiAgICBJbnZva2UtV2ViUmVxdWVzdCAtVXNlQmFzaWNQYXJzaW5nIGAKICAgICAgICAtVXJpICIkTWVkb0Jhc2UvYXBpL3YxL2V4cGVyaW1lbnRzL3J1bnMvJE1lZG9SdW5JZC9hcnRpZmFjdHMvJE1lZG9BcnRpZmFjdE5hbWUiIGAKICAgICAgICAtSGVhZGVycyAkTWVkb0hlYWRlcnMgLU91dEZpbGUgJE1lZG9PdXRwdXQKICAgICRNZWRvRG93bmxvYWRlZEhhc2ggPSAoR2V0LUZpbGVIYXNoIC1MaXRlcmFsUGF0aCAkTWVkb091dHB1dCAtQWxnb3JpdGhtIFNIQTI1NikuSGFzaAogICAgaWYgKCRNZWRvRG93bmxvYWRlZEhhc2ggLW5lICRNZWRvQXJ0aWZhY3QuU0hBMjU2KSB7IHRocm93ICdBcnRpZmFjdCBoYXNoIG1pc21hdGNoLicgfQogICAgV3JpdGUtT3V0cHV0ICJTYXZlZCBhbmQgaGFzaC1jaGVja2VkOiAkTWVkb091dHB1dCIKfQ=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('U2V0LUxvY2F0aW9uIC1MaXRlcmFsUGF0aCAnRDpcbXkgYXBwcHBwcHBwcHBwcHNzc3Nzc3NcYSBuZXcgYW50aSBkcGkgbWluZVxjb2RleCBhcHAnCnB5dGhvbiAtbSBodHRwLnNlcnZlciAxODA4MCAtLWJpbmQgMTI3LjAuMC4xIC0tZGlyZWN0b3J5IC5cZnJvbnRlbmQ='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('SW52b2tlLVdlYlJlcXVlc3QgLVVzZUJhc2ljUGFyc2luZyAnaHR0cDovLzEyNy4wLjAuMToxODA4MC8nIHwgU2VsZWN0LU9iamVjdCBTdGF0dXNDb2Rl'))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('LlxzY3JpcHRzXGJ1aWxkLmNtZA=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('JGVudjpHT0NBQ0hFID0gSm9pbi1QYXRoIChHZXQtTG9jYXRpb24pICcuZ29jYWNoZS1kZWJ1ZycKJGVudjpHT01PRENBQ0hFID0gSm9pbi1QYXRoIChHZXQtTG9jYXRpb24pICcuZ29tb2RjYWNoZS1kZWJ1ZycKZ28gdGVzdCAuLy4uLgpnbyB2ZXQgLi8uLi4KZ28gYnVpbGQgLi8uLi4='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UHVzaC1Mb2NhdGlvbiAuXGZyb250ZW5kCm5wbS5jbWQgcnVuIGxpbnQKbnBtLmNtZCBydW4gdGVzdApucG0uY21kIHJ1biBidWlsZApQb3AtTG9jYXRpb24KCiMgRW1iZWQgdGhlIHJlYnVpbHQgZnJvbnRlbmQgaW4gYSByZWZyZXNoZWQgZXhlY3V0YWJsZS4KZ28gYnVpbGQgLXRyaW1wYXRoIC1vIC5cYmluXG1lZG9kcGkuZXhlIC4vY21kL21lZG9kcGk='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UHVzaC1Mb2NhdGlvbiAuXGZyb250ZW5kCm5wbS5jbWQgcnVuIHRlc3Q6YnJvd3NlcgpQb3AtTG9jYXRpb24='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('JGVudjpHT0NBQ0hFID0gSm9pbi1QYXRoIChHZXQtTG9jYXRpb24pICcuZ29jYWNoZS1kZWJ1ZycKJGVudjpHT01PRENBQ0hFID0gSm9pbi1QYXRoIChHZXQtTG9jYXRpb24pICcuZ29tb2RjYWNoZS1kZWJ1ZycKZ28gcnVuIC4vY21kL21lZG9kcGkgLS1vcGVuPWZhbHNlIC0tZGV2LW9yaWdpbj1odHRwOi8vMTI3LjAuMC4xOjUxNzMgLS1kYXRhPS5cZGF0YS1kZXY='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('U2V0LUxvY2F0aW9uIC5cZnJvbnRlbmQKbnBtLmNtZCBydW4gZGV2IC0tIC0tcG9ydCA1MTczIC0tc3RyaWN0UG9ydA=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAxIC1WYXJpYW50IDMKUnVuLU1lZG9NZXRob2QgLU1ldGhvZCAxIC1WYXJpYW50IDA='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAyIC1WYXJpYW50IDEKUnVuLU1lZG9NZXRob2QgLU1ldGhvZCAyIC1WYXJpYW50IDA='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAzIC1WYXJpYW50IDEKUnVuLU1lZG9NZXRob2QgLU1ldGhvZCAzIC1WYXJpYW50IDA='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA0IC1WYXJpYW50IDEKUnVuLU1lZG9NZXRob2QgLU1ldGhvZCA0IC1WYXJpYW50IDA='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA1IC1WYXJpYW50IDEKUnVuLU1lZG9NZXRob2QgLU1ldGhvZCA1IC1WYXJpYW50IDA='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA2IC1WYXJpYW50IDEKUnVuLU1lZG9NZXRob2QgLU1ldGhvZCA2IC1WYXJpYW50IDA='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA3IC1WYXJpYW50IDEKUnVuLU1lZG9NZXRob2QgLU1ldGhvZCA3IC1WYXJpYW50IDU='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA4IC1WYXJpYW50IDA='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA5IC1WYXJpYW50IDA='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAxMCAtVmFyaWFudCAw'))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAxMSAtVmFyaWFudCAw'))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('IyBTZWVkIG1hdGNoaW5nIGNvbXBsZXRlZCBoaXN0b3J5LCB0aGVuIHNlbGVjdCB3aXRoaW4gb25lIGhvdXIuClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgMyAtVmFyaWFudCAwIC1PcHRpb25zIEB7IFByb2ZpbGUgPSAncGVybWlzc2l2ZScgfQpSdW4tTWVkb01ldGhvZCAtTWV0aG9kIDEyIC1WYXJpYW50IDAgLU9wdGlvbnMgQHsgUHJvZmlsZSA9ICdwZXJtaXNzaXZlJyB9'))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAxMyAtVmFyaWFudCAw'))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAxNCAtVmFyaWFudCAw'))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAxNSAtVmFyaWFudCAxClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgMTUgLVZhcmlhbnQgMA=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAxNiAtVmFyaWFudCAxClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgMTYgLVZhcmlhbnQgMA=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAxNyAtVmFyaWFudCAw'))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAxOCAtVmFyaWFudCAxClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgMTggLVZhcmlhbnQgMA=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAxOSAtVmFyaWFudCAw'))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAyMCAtVmFyaWFudCAw'))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAyMSAtVmFyaWFudCAxClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgMjEgLVZhcmlhbnQgMA=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAyMiAtVmFyaWFudCA4IC1PcHRpb25zIEB7IFByb2ZpbGUgPSAncGFja2V0LWJ1ZGdldCcgfQpSdW4tTWVkb01ldGhvZCAtTWV0aG9kIDIyIC1WYXJpYW50IDEwIC1PcHRpb25zIEB7IFByb2ZpbGUgPSAncGFja2V0LWJ1ZGdldCcgfQ=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAyMyAtVmFyaWFudCAw'))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAyNCAtVmFyaWFudCAxClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgMjQgLVZhcmlhbnQgMA=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAyNCAtVmFyaWFudCAwIC1Nb2RlIGxvY2FsLWVuZHBvaW50IC1Db25maXJtZWQ='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAyNSAtVmFyaWFudCAxClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgMjUgLVZhcmlhbnQgMA=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAyNSAtVmFyaWFudCAwIC1Nb2RlIGxvY2FsLWVuZHBvaW50IC1Db25maXJtZWQ='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAyNiAtVmFyaWFudCAxClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgMjYgLVZhcmlhbnQgMA=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAyNiAtVmFyaWFudCAwIC1Nb2RlIGxvY2FsLWVuZHBvaW50IC1Db25maXJtZWQ='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAyNyAtVmFyaWFudCAyClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgMjcgLVZhcmlhbnQgMA=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAyNyAtVmFyaWFudCAwIC1Nb2RlIGxvY2FsLWVuZHBvaW50IC1Db25maXJtZWQ='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAyOCAtVmFyaWFudCAxClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgMjggLVZhcmlhbnQgMA=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAyOCAtVmFyaWFudCAwIC1Nb2RlIGxvY2FsLWVuZHBvaW50IC1Db25maXJtZWQ='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAyOSAtVmFyaWFudCAxClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgMjkgLVZhcmlhbnQgMA=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAyOSAtVmFyaWFudCAwIC1Nb2RlIGxvY2FsLWVuZHBvaW50IC1Db25maXJtZWQ='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAzMCAtVmFyaWFudCAxClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgMzAgLVZhcmlhbnQgMA=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAzMCAtVmFyaWFudCAwIC1Nb2RlIGxvY2FsLWVuZHBvaW50IC1Db25maXJtZWQ='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAzMSAtVmFyaWFudCAxClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgMzEgLVZhcmlhbnQgMA=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAzMiAtVmFyaWFudCAwClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgMzIgLVZhcmlhbnQgMg=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAzMyAtVmFyaWFudCAyClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgMzMgLVZhcmlhbnQgMA=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAzNCAtVmFyaWFudCAwClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgMzQgLVZhcmlhbnQgMQ=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAzNSAtVmFyaWFudCAxClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgMzUgLVZhcmlhbnQgMA=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAzNiAtVmFyaWFudCAzClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgMzYgLVZhcmlhbnQgMA=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAzNyAtVmFyaWFudCAyClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgMzcgLVZhcmlhbnQgMA=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAzNyAtVmFyaWFudCAwIC1Nb2RlIGxvY2FsLWVuZHBvaW50IC1Db25maXJtZWQ='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAzOCAtVmFyaWFudCAxClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgMzggLVZhcmlhbnQgMA=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAzOCAtVmFyaWFudCAwIC1Nb2RlIGxvY2FsLWVuZHBvaW50IC1Db25maXJtZWQ='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAzOSAtVmFyaWFudCAzClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgMzkgLVZhcmlhbnQgMA=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCAzOSAtVmFyaWFudCAwIC1Nb2RlIGxvY2FsLWVuZHBvaW50IC1Db25maXJtZWQ='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA0MCAtVmFyaWFudCAwIC1PcHRpb25zIEB7IFBhZGRpbmcgPSAyNTYgfQpSdW4tTWVkb01ldGhvZCAtTWV0aG9kIDQwIC1WYXJpYW50IDAgLU9wdGlvbnMgQHsgUGFkZGluZyA9IDQwOTYgfQ=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA0MCAtVmFyaWFudCAwIC1Nb2RlIGxvY2FsLWVuZHBvaW50IC1Db25maXJtZWQgLU9wdGlvbnMgQHsgUGFkZGluZyA9IDQwOTYgfQ=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA0MSAtVmFyaWFudCAxClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgNDEgLVZhcmlhbnQgMA=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA0MiAtVmFyaWFudCAwIC1Nb2RlIGxvY2FsLWVuZHBvaW50IC1Db25maXJtZWQ='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA0MyAtVmFyaWFudCAxClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgNDMgLVZhcmlhbnQgMA=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA0MyAtVmFyaWFudCAwIC1Nb2RlIGxvY2FsLWVuZHBvaW50IC1Db25maXJtZWQ='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA0NCAtVmFyaWFudCAxClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgNDQgLVZhcmlhbnQgMA=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA0NCAtVmFyaWFudCAwIC1Nb2RlIGxvY2FsLWVuZHBvaW50IC1Db25maXJtZWQ='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA0NSAtVmFyaWFudCAxClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgNDUgLVZhcmlhbnQgMA=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA0NiAtVmFyaWFudCAxClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgNDYgLVZhcmlhbnQgMA=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA0NyAtVmFyaWFudCAwClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgNDcgLVZhcmlhbnQgMQ=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA0OCAtVmFyaWFudCAwIC1PcHRpb25zIEB7IFByb3RvY29sID0gJ2lwdjQnIH0KUnVuLU1lZG9NZXRob2QgLU1ldGhvZCA0OCAtVmFyaWFudCAxIC1PcHRpb25zIEB7IFByb3RvY29sID0gJ2lwdjQnIH0='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA0OSAtVmFyaWFudCAwClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgNDkgLVZhcmlhbnQgMQ=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA1MCAtVmFyaWFudCAwClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgNTAgLVZhcmlhbnQgMg=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA1MSAtVmFyaWFudCAwClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgNTEgLVZhcmlhbnQgMQ=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA1MSAtVmFyaWFudCAxIC1Nb2RlIGxvY2FsLWVuZHBvaW50IC1Db25maXJtZWQ='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA1MiAtVmFyaWFudCAwClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgNTIgLVZhcmlhbnQgMQ=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA1MiAtVmFyaWFudCAxIC1Nb2RlIGxvY2FsLWVuZHBvaW50IC1Db25maXJtZWQ='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA1MyAtVmFyaWFudCAwClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgNTMgLVZhcmlhbnQgNQ=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA1MyAtVmFyaWFudCA1IC1Nb2RlIGxvY2FsLWVuZHBvaW50IC1Db25maXJtZWQ='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA1NCAtVmFyaWFudCAwClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgNTQgLVZhcmlhbnQgMQ=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA1NCAtVmFyaWFudCAxIC1Nb2RlIGxvY2FsLWVuZHBvaW50IC1Db25maXJtZWQ='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA1NSAtVmFyaWFudCAwClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgNTUgLVZhcmlhbnQgMg=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA1NiAtVmFyaWFudCAwClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgNTYgLVZhcmlhbnQgMQ=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoBlock = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('UnVuLU1lZG9NZXRob2QgLU1ldGhvZCA1NyAtVmFyaWFudCAwClJ1bi1NZWRvTWV0aG9kIC1NZXRob2QgNTcgLVZhcmlhbnQgNw=='))
$MedoParseErrors = $null
$MedoTokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseInput($MedoBlock, [ref]$MedoTokens, [ref]$MedoParseErrors)
if ($MedoParseErrors.Count) { throw ($MedoParseErrors | Out-String) }
$MedoParseChecks++
$MedoDocRuns | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath 'D:\my appppppppppppsssssss\a new anti dpi mine\codex app\docs\qa\guide-command-check-20261205-023419\runs.json' -Encoding UTF8
[pscustomobject]@{ RecipeRuns = $MedoDocRuns.Count; Methods = ($MedoDocRuns.Method | Sort-Object -Unique).Count; ParsedBlocks = $MedoParseChecks; ExtraConfigurationBlocks = 2; ImportedPCAP = [bool]$MedoImported.ID; ExportDirectory = $MedoExportDir } | ConvertTo-Json | Set-Content -LiteralPath 'D:\my appppppppppppsssssss\a new anti dpi mine\codex app\docs\qa\guide-command-check-20261205-023419\summary.json' -Encoding UTF8
