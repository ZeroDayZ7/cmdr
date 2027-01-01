$ErrorActionPreference = "Stop"

function Assert-True([bool]$Condition, [string]$Message) {
    if (-not $Condition) { throw $Message }
}

function Invoke-BuildAll([string]$ScriptPath, [string[]]$Arguments, [string]$LogPath, [string]$FailWindows, [string]$FailLinux) {
    $hostPath = (Get-Process -Id $PID).Path
    $allArguments = @("-NoProfile", "-ExecutionPolicy", "Bypass", "-File", $ScriptPath) + $Arguments
        $quotedArguments = $allArguments | ForEach-Object { '"' + $_ + '"' }
    $processInfo = [System.Diagnostics.ProcessStartInfo]::new()
    $processInfo.FileName = $hostPath
    $processInfo.Arguments = $quotedArguments -join " "
    $processInfo.UseShellExecute = $false
    $processInfo.RedirectStandardOutput = $true
    $processInfo.RedirectStandardError = $true
    $processInfo.EnvironmentVariables["BUILD_ALL_TEST_LOG"] = $LogPath
    $processInfo.EnvironmentVariables["BUILD_ALL_TEST_FAIL_WINDOWS"] = $FailWindows
    $processInfo.EnvironmentVariables["BUILD_ALL_TEST_FAIL_LINUX"] = $FailLinux
    $process = [System.Diagnostics.Process]::new()
    $process.StartInfo = $processInfo
    if (-not $process.Start()) { throw "Could not start PowerShell test process." }
    $stdoutTask = $process.StandardOutput.ReadToEndAsync()
    $stderrTask = $process.StandardError.ReadToEndAsync()
    $process.WaitForExit()
    return [pscustomobject]@{
        ExitCode = $process.ExitCode
        Output = $stdoutTask.Result + $stderrTask.Result
    }
}

$testRoot = Join-Path ([System.IO.Path]::GetTempPath()) ("cmdr-build-all-test-" + [guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $testRoot | Out-Null
try {
    Copy-Item (Join-Path $PSScriptRoot "build-all.ps1") (Join-Path $testRoot "build-all.ps1")
    $windowsStub = @'
param([string]$Arch, [string]$Version)
if ($Arch -ne "amd64") { exit 41 }
Add-Content -Path $env:BUILD_ALL_TEST_LOG -Value "windows:$Arch"
if ($env:BUILD_ALL_TEST_FAIL_WINDOWS -eq "1") { $global:LASTEXITCODE = 23; return }
$global:LASTEXITCODE = 0
'@
    [System.IO.File]::WriteAllText((Join-Path $testRoot "build-windows.ps1"), $windowsStub)

    $linuxStub = @'
#!/usr/bin/env bash
set -eu
[[ "$1" == "amd64" ]] || exit 42
printf 'linux:%s\n' "$1" >> "$BUILD_ALL_TEST_LOG"
exit "${BUILD_ALL_TEST_FAIL_LINUX:-0}"
'@
    [System.IO.File]::WriteAllText((Join-Path $testRoot "build-linux.sh"), $linuxStub)

    $log = Join-Path $testRoot "calls.log"
    $result = Invoke-BuildAll (Join-Path $testRoot "build-all.ps1") @() $log "0" "0"
    Assert-True ($result.ExitCode -eq 0) "Windows build-all failed unexpectedly: $($result.Output)"
    $calls = @(Get-Content $log)
    Assert-True ($calls.Count -eq 1 -and $calls[0] -eq "windows:amd64") "Windows build arguments were unexpected: $($calls -join '|')"

    Remove-Item $log
    $result = Invoke-BuildAll (Join-Path $testRoot "build-all.ps1") @() $log "1" "0"
    Assert-True ($result.ExitCode -ne 0) "A failed Windows child build was reported as success."

    if (Get-Command bash -ErrorAction SilentlyContinue) {
        Remove-Item $log -ErrorAction SilentlyContinue
        $result = Invoke-BuildAll (Join-Path $testRoot "build-all.ps1") @("-Linux") $log "0" "0"
        Assert-True ($result.ExitCode -eq 0) "Linux build-all failed unexpectedly: $($result.Output)"
        $calls = @(Get-Content $log)
        Assert-True ($calls.Count -eq 2 -and $calls[0] -eq "windows:amd64" -and $calls[1] -eq "linux:amd64") "Build-all did not pass amd64 to both supported platform scripts."

        Remove-Item $log
        $result = Invoke-BuildAll (Join-Path $testRoot "build-all.ps1") @("-Linux") $log "0" "29"
        Assert-True ($result.ExitCode -ne 0) "A failed Linux child build was reported as success."
    } else {
        Write-Warning "Skipping Linux child-process checks because bash is unavailable."
    }

    Write-Host "build-all tests passed."
} finally {
    Remove-Item -Recurse -Force $testRoot -ErrorAction SilentlyContinue
}
