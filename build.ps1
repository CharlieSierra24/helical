#Requires -Version 7
<#
 Builds helical for windows/linux/darwin x amd64/arm64 into dist/ and writes dist/SHA256SUMS.
 Usage: pwsh ./build.ps1 [-Version 1.0.0] [-SkipTests]
#>
param([string]$Version = 'dev', [switch]$SkipTests)
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot

function Invoke-Go {
    & go @args
    if ($LASTEXITCODE -ne 0) { throw "go $($args -join ' ') failed" }
}

$saved = @{}
foreach ($n in 'GOOS', 'GOARCH', 'CGO_ENABLED') { $saved[$n] = [Environment]::GetEnvironmentVariable($n) }
try {
    $env:CGO_ENABLED = '0'
    Invoke-Go vet ./...
    if (-not $SkipTests) { Invoke-Go test ./... }

    if (Test-Path dist) { Remove-Item dist -Recurse -Force }
    New-Item -ItemType Directory dist | Out-Null
    foreach ($os in 'windows', 'linux', 'darwin') {
        foreach ($arch in 'amd64', 'arm64') {
            $out = "dist/helical-$os-$arch"
            if ($os -eq 'windows') { $out += '.exe' }
            Write-Host "== $os/$arch"
            $env:GOOS = $os; $env:GOARCH = $arch
            Invoke-Go vet ./...
            Invoke-Go build -trimpath -ldflags "-s -w -X main.version=$Version" -o $out .
        }
    }
    $lines = Get-ChildItem dist -File | Where-Object Name -ne 'SHA256SUMS' | Sort-Object Name | ForEach-Object {
        '{0}  {1}' -f (Get-FileHash $_.FullName -Algorithm SHA256).Hash.ToLower(), $_.Name
    }
    [IO.File]::WriteAllText((Join-Path $PWD 'dist/SHA256SUMS'), (($lines -join "`n") + "`n"), [Text.UTF8Encoding]::new($false))
    $lines
}
finally {
    foreach ($n in $saved.Keys) { [Environment]::SetEnvironmentVariable($n, $saved[$n]) }
}
