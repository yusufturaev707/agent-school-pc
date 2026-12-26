<#
.SYNOPSIS
  Serverga deploy uchun tayyor paket: Linux school-server binary + admin panel (web/dist).

.DESCRIPTION
  Windows kompyuterda ishlatiladi. Serverga Go ham, Node.js ham o'rnatish shart emas:
    1. go build (GOOS=linux, CGO_ENABLED=0)  -> statik binary, migratsiyalar ichida
    2. npm ci + npm run build                -> web/dist
    3. dist\release\school-server-<versiya>-linux-<arch>.tar.gz
       (ichida: school-server, web\, deploy\install-release.sh, deploy\*.service, nginx.conf, config namunasi)

  Serverga yuborish va o'rnatish:
    scp dist\release\school-server-1.0.0-linux-amd64.tar.gz user@SERVER:/tmp/
    ssh user@SERVER
    mkdir -p /tmp/school-release && tar -xzf /tmp/school-server-1.0.0-linux-amd64.tar.gz -C /tmp/school-release
    sudo /tmp/school-release/install-release.sh

.EXAMPLE
  .\deploy\build-release.ps1 -Version 1.0.0
  .\deploy\build-release.ps1 -Version 1.0.0 -Arch arm64
  .\deploy\build-release.ps1 -Version 1.0.0 -SkipWeb      # faqat backend
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [string] $Version,
    [ValidateSet('amd64', 'arm64')]
    [string] $Arch = 'amd64',
    [switch] $SkipWeb
)

$ErrorActionPreference = 'Stop'
$Root = Split-Path -Parent $PSScriptRoot
Set-Location $Root

$Name  = "school-server-$Version-linux-$Arch"
$Stage = Join-Path $Root "dist\release\$Name"
$Tar   = Join-Path $Root "dist\release\$Name.tar.gz"

if (Test-Path $Stage) { Remove-Item -Recurse -Force $Stage }
New-Item -ItemType Directory -Force $Stage | Out-Null

Write-Host "==> Go server (linux/$Arch, $Version)"
$env:CGO_ENABLED = '0'; $env:GOOS = 'linux'; $env:GOARCH = $Arch
try {
    go build -trimpath -ldflags "-s -w -X main.version=$Version" -o "$Stage\school-server" ./cmd/server
    if ($LASTEXITCODE -ne 0) { throw "go build xato" }
} finally {
    Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED -ErrorAction SilentlyContinue
}

if (-not $SkipWeb) {
    Write-Host "==> Admin panel (web/dist)"
    Push-Location web
    try {
        npm ci --no-audit --no-fund
        if ($LASTEXITCODE -ne 0) { throw "npm ci xato" }
        npm run build
        if ($LASTEXITCODE -ne 0) { throw "npm run build xato" }
    } finally { Pop-Location }
    Copy-Item -Recurse web\dist "$Stage\web"
}

Write-Host "==> Deploy fayllari"
Copy-Item deploy\install-release.sh, deploy\school-server.service, deploy\nginx.conf, deploy\config.example.yaml $Stage
New-Item -ItemType Directory -Force "$Stage\data" | Out-Null
Copy-Item deploy\data\uz-schools.csv "$Stage\data\"
Set-Content -Path "$Stage\VERSION" -Value $Version -NoNewline -Encoding ascii

# Windows'dagi tar (bsdtar) fayl huquqlarini saqlamaydi — install-release.sh o'zi chmod qiladi.
Write-Host "==> Arxiv: $Tar"
if (Test-Path $Tar) { Remove-Item -Force $Tar }
tar -czf $Tar -C $Stage .
if ($LASTEXITCODE -ne 0) { throw "tar xato" }

Write-Host ""
Write-Host "Tayyor: $Tar"
Write-Host "Serverga:  scp `"$Tar`" user@SERVER:/tmp/"
