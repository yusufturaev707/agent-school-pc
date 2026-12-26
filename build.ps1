<#
.SYNOPSIS
  Agentni Windows kompyuterda build qilish (make o'rniga). Batafsil: docs/build-client.md

.DESCRIPTION
  Tartib (o'zgartirmang):
    1. go build             -> dist\<os>-<arch>\agent(.exe), guardian(.exe)
    2. Authenticode imzo    -> faqat -CertPfx berilsa
    3. Ed25519 manifest     -> faqat -Manifest berilsa (imzodan KEYIN: aks holda SHA-256 mos kelmaydi)
    4. Inno Setup installer -> faqat -Installer berilsa

.EXAMPLE
  # Faqat build (Windows 64-bit)
  .\build.ps1 -Version 1.0.0

  # Build + installer
  .\build.ps1 -Version 1.0.0 -Installer -ApiUrl https://monitoring.example.uz -EnrollToken XXXX

  # Yangi versiya: build + manifest (serverga yuklash uchun)
  .\build.ps1 -Version 1.0.1 -Manifest -DownloadBase https://monitoring.example.uz/downloads/agent

  # Hamma platformalar
  .\build.ps1 -Version 1.0.0 -Targets windows/amd64,linux/amd64,linux/arm64,darwin/amd64,darwin/arm64
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [ValidatePattern('^\d+\.\d+\.\d+$')]
    [string]   $Version,

    [string[]] $Targets = @('windows/amd64'),

    # Update imzosi kalitlari (go run ./cmd/signtool keygen --out release)
    [string]   $PubKeyFile = 'release.pub',
    [string]   $SigningKeyFile = 'release.key',
    # Kalitsiz build: agent hech qachon avtomatik yangilanmaydi. Faqat sinov uchun.
    [switch]   $NoUpdateKey,

    [switch]   $Manifest,
    [string]   $DownloadBase = '',

    [switch]   $Installer,
    [string]   $ApiUrl = '',
    [string]   $EnrollToken = '',

    # Authenticode (ixtiyoriy): .pfx sertifikat va paroli
    [string]   $CertPfx = '',
    [string]   $CertPassword = ''
)

$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot

# Tashqi dasturni ishga tushiradi; xato bilan tugasa skript to'xtaydi.
function Invoke-Native {
    param([string] $Exe, [string[]] $ArgList)
    & $Exe @ArgList
    if ($LASTEXITCODE -ne 0) { throw "$Exe xato bilan tugadi (kod $LASTEXITCODE)" }
}

function Find-SignTool {
    $cmd = Get-Command signtool.exe -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    $found = Get-ChildItem "${env:ProgramFiles(x86)}\Windows Kits\10\bin\*\x64\signtool.exe" -ErrorAction SilentlyContinue |
        Sort-Object FullName | Select-Object -Last 1
    if ($found) { return $found.FullName }
    throw "signtool.exe topilmadi. Windows SDK kerak: https://developer.microsoft.com/windows/downloads/windows-sdk/"
}

function Find-ISCC {
    $cmd = Get-Command iscc.exe -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    $candidates = @(
        "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe",
        "$env:ProgramFiles\Inno Setup 6\ISCC.exe",
        "$env:LOCALAPPDATA\Programs\Inno Setup 6\ISCC.exe"
    )
    foreach ($p in $candidates) { if (Test-Path $p) { return $p } }
    throw "Inno Setup 6 topilmadi. O'rnatish: winget install JRSoftware.InnoSetup"
}

function Invoke-CodeSign {
    param([string] $File)
    $tool = Find-SignTool
    Invoke-Native $tool @('sign', '/fd', 'sha256', '/tr', 'http://timestamp.digicert.com', '/td', 'sha256',
        '/f', $CertPfx, '/p', $CertPassword, $File)
}

function Get-Ext { param([string] $os) if ($os -eq 'windows') { return '.exe' } else { return '' } }

# --- 0. Tekshiruvlar (hech narsa build qilinmasdan oldin) ---
$pub = ''
if (Test-Path $PubKeyFile) {
    $pub = (Get-Content $PubKeyFile -Raw).Trim()
} elseif (-not $NoUpdateKey) {
    throw ("$PubKeyFile topilmadi. Bu kalitsiz build qilingan agent HECH QACHON avtomatik yangilanmaydi.`n" +
           "Kalit yaratish (bir marta): go run ./cmd/signtool keygen --out release`n" +
           "Faqat sinov uchun kalitsiz build: -NoUpdateKey")
} else {
    Write-Warning "Kalitsiz build: bu agent avtomatik yangilanmaydi (faqat sinov uchun)."
}
if ($Manifest) {
    if (-not $DownloadBase) { throw "-Manifest uchun -DownloadBase kerak (masalan https://monitoring.example.uz/downloads/agent)" }
    if (-not $pub) { throw "-Manifest uchun release kalitlari kerak" }
    if (-not (Test-Path $SigningKeyFile) -and -not $env:RELEASE_SIGNING_KEY) { throw "$SigningKeyFile topilmadi" }
}
if ($Installer) {
    if ($Targets -notcontains 'windows/amd64') { throw "-Installer uchun windows/amd64 build kerak" }
    if (-not $ApiUrl) { throw "-Installer uchun -ApiUrl kerak (masalan https://monitoring.example.uz)" }
    # Installer oynasida manzil ham, token ham so'ralmaydi (ko'rsatilmaydi) - ikkalasi shu yerda yoziladi
    if (-not $EnrollToken) { throw "-Installer uchun -EnrollToken kerak (serverdagi config.yaml: enroll_token)" }
    $iscc = Find-ISCC
}
if ($CertPfx -and -not (Test-Path $CertPfx)) { throw "$CertPfx topilmadi" }

# --- 1. go build ---
$verPkg = 'github.com/yusufturaev707/agent-school-pc/internal/agent/version'
$ldflags = "-s -w -X $verPkg.Version=$Version -X $verPkg.ReleasePublicKey=$pub"
$saved = @{ GOOS = $env:GOOS; GOARCH = $env:GOARCH; CGO_ENABLED = $env:CGO_ENABLED }
try {
    foreach ($t in $Targets) {
        $os, $arch = $t.Split('/')
        $env:GOOS = $os; $env:GOARCH = $arch; $env:CGO_ENABLED = '0'
        $ext = Get-Ext $os
        foreach ($name in @('agent', 'guardian')) {
            Invoke-Native 'go' @('build', '-trimpath', '-ldflags', $ldflags, '-o', "dist\$os-$arch\$name$ext", "./cmd/$name")
        }
        Write-Host "[build]    $t -> dist\$os-$arch" -ForegroundColor Green
    }
} finally {
    # GOOS/GOARCH ni qaytaramiz: aks holda keyingi "go run" boshqa OS uchun build qiladi
    foreach ($k in $saved.Keys) {
        if ($null -eq $saved[$k]) { Remove-Item "Env:$k" -ErrorAction SilentlyContinue }
        else { Set-Item "Env:$k" $saved[$k] }
    }
}

# --- 2. Authenticode (faqat Windows binary'lari) ---
if ($CertPfx -and $Targets -contains 'windows/amd64') {
    foreach ($name in @('agent', 'guardian')) { Invoke-CodeSign "dist\windows-amd64\$name.exe" }
    Write-Host "[imzo]     agent.exe, guardian.exe Authenticode bilan imzolandi" -ForegroundColor Green
}

# --- 3. Ed25519 update manifestlari ---
if ($Manifest) {
    foreach ($t in $Targets) {
        $os, $arch = $t.Split('/')
        $plat = "$os-$arch"
        $ext = Get-Ext $os
        $url = "$($DownloadBase.TrimEnd('/'))/$Version/$plat/agent$ext"
        $json = & go run ./cmd/signtool sign --key $SigningKeyFile --version $Version --platform $plat `
            --file "dist\$plat\agent$ext" --url $url
        if ($LASTEXITCODE -ne 0) { throw "signtool sign xato bilan tugadi ($plat)" }
        # BOM'siz UTF-8: server JSON'ni to'g'ri o'qishi uchun
        [IO.File]::WriteAllText((Join-Path $PSScriptRoot "dist\manifest-$plat.json"), ($json -join "`n"))
        Write-Host "[manifest] dist\manifest-$plat.json  (fayl manzili: $url)" -ForegroundColor Green
    }
}

# --- 4. Inno Setup installer ---
if ($Installer) {
    Invoke-Native $iscc @('/Qp', "/DAppVersion=$Version", "/DApiUrl=$ApiUrl", "/DEnrollToken=$EnrollToken",
        'installer\windows\schoolagent.iss')
    $setup = "dist\installer\SchoolAgentSetup-$Version.exe"
    if ($CertPfx) { Invoke-CodeSign $setup }
    Write-Host "[installer] $setup" -ForegroundColor Green
}
