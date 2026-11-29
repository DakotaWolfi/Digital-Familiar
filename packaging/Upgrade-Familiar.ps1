[CmdletBinding()]
param([string]$StateDir = (Join-Path $env:LOCALAPPDATA 'DigitalFamiliar'), [switch]$NoGui)
$ErrorActionPreference = 'Stop'
$client = Join-Path $PSScriptRoot 'familiar-cli.exe'
$gui = Join-Path $PSScriptRoot 'Familiar.exe'
function Request-Host([string[]]$Arguments) {
    $answer = & $client --dir $StateDir @Arguments
    if ($LASTEXITCODE -ne 0) { throw "Host command failed. Inspect the existing runtime before continuing." }
    return ($answer | Out-String | ConvertFrom-Json)
}
function Authority-List($state) {
    return @(foreach ($resident in $state.Residents) { "$($resident.ID):$($resident.Epoch)" }) | Sort-Object
}
if (!(Test-Path -LiteralPath $client) -or !(Test-Path -LiteralPath $gui)) {
    throw 'Extract the full Windows ZIP to a new directory before running the upgrade.'
}
$before = $null
$controlFile = Join-Path $StateDir 'control.json'
if (Test-Path -LiteralPath $controlFile) {
    # The private endpoint also contains a credential. Read its URL only.
    $port = ([uri]((Get-Content -LiteralPath $controlFile -Raw | ConvertFrom-Json).URL)).Port
    $listener = Get-NetTCPConnection -State Listen -LocalPort $port -ErrorAction SilentlyContinue | Where-Object LocalAddress -EQ '127.0.0.1' | Select-Object -First 1
    if ($listener) {
        $before = Request-Host @('status')
        if (!$before.ReturnPath) {
            $process = Get-Process -Id $listener.OwningProcess
            if ($process.ProcessName -notin @('Familiar','familiar-cli')) { throw 'The loopback listener belongs to a different executable. Upgrade stopped.' }
            $safe = Request-Host @('evacuate','--value','persist')
            if (!$safe.SafeShutdown) { throw 'Ownership is still settling. Keep the host running and retry after its transfers complete.' }
            $before = Request-Host @('status')
            Write-Host "Persisted $($before.Current) local residents. Restarting the verified host process."
            $process.Kill()
            if (!$process.WaitForExit(6000)) { throw 'The old host is still running.' }
        }
    }
}
& $client --dir $StateDir start
if ($LASTEXITCODE -ne 0) { throw 'The new host could not open its private state directory.' }
$after = Request-Host @('status')
if (!$after.ReturnPath) { throw 'A v0.1 runtime is still serving this directory.' }
if ($before) {
    if ($before.Host.ID -ne $after.Host.ID -or ((Authority-List $before) -join ',') -ne ((Authority-List $after) -join ',')) {
        throw 'The host identity or resident epochs differ. Keep the private state and inspect the verification report before migrating.'
    }
}
Write-Host "Living host is running with $($after.Current) local residents."
if (!$NoGui) { Start-Process -FilePath $gui -ArgumentList @('--dir', ('"'+$StateDir+'"'), 'gui') }
