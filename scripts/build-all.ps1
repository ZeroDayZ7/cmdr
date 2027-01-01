param(
    [switch]$Linux
)

$ErrorActionPreference = "Stop"
$architectures = @("amd64")

foreach ($arch in $architectures) {
    & (Join-Path $PSScriptRoot "build-windows.ps1") -Arch $arch
    if ($LASTEXITCODE -ne 0) { throw "Windows build failed for $arch (exit code $LASTEXITCODE)." }

    if ($Linux) {
        if (-not (Get-Command bash -ErrorAction SilentlyContinue)) {
            throw "bash is required to run the Linux build script."
        }
        & bash (Join-Path $PSScriptRoot "build-linux.sh") $arch
        if ($LASTEXITCODE -ne 0) { throw "Linux build failed for $arch (exit code $LASTEXITCODE)." }
    }
}
