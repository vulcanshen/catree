# Tries an MSIX package of the app on this computer, as the Store would
# have it installed: signs it with a certificate made for the trial, which
# the computer is told to trust, installs it, runs the git that ships with
# it from inside the package, opens the app, and says what it found.
#
#   powershell -File scripts/msix-try.ps1 -Package build/catree.msix
#
# For a computer that is thrown away after, as a runner is: it trusts a
# certificate of its own making. Needs an administrator.
param(
    [Parameter(Mandatory)] [string] $Package,
    [string] $Name = "vulcanshen.Catree",
    [string] $Publisher = "CN=074070DD-14BD-49D4-AA6E-5F01281AA073"
)
$ErrorActionPreference = "Stop"
$failed = @()

$cert = New-SelfSignedCertificate -Type Custom -Subject $Publisher -KeyUsage DigitalSignature `
    -FriendlyName "catree-msix-trial" -CertStoreLocation "Cert:\CurrentUser\My" `
    -TextExtension @("2.5.29.37={text}1.3.6.1.5.5.7.3.3", "2.5.29.19={text}")
$cer = Join-Path $env:TEMP "catree-msix-trial.cer"
Export-Certificate -Cert $cert -FilePath $cer | Out-Null
Import-Certificate -FilePath $cer -CertStoreLocation "Cert:\LocalMachine\TrustedPeople" | Out-Null

$signtool = Get-ChildItem "${env:ProgramFiles(x86)}\Windows Kits\10\bin\*\x64\signtool.exe" |
    Sort-Object FullName | Select-Object -Last 1
& $signtool.FullName sign /fd SHA256 /sha1 $cert.Thumbprint $Package
if ($LASTEXITCODE -ne 0) { throw "signtool failed with $LASTEXITCODE" }

Add-AppxPackage -Path $Package
$installed = Get-AppxPackage -Name $Name
if (-not $installed) { throw "the package is not installed" }
"installed: $($installed.PackageFullName)"
"at: $($installed.InstallLocation)"

# The git that ships, started from inside the package as the app starts it.
$said = Join-Path $env:TEMP "catree-msix-git.txt"
Remove-Item $said -ErrorAction SilentlyContinue
try {
    $git = Join-Path $installed.InstallLocation "git\cmd\git.exe"
    Invoke-CommandInDesktopPackage -PackageFamilyName $installed.PackageFamilyName -AppId "Catree" `
        -Command "cmd.exe" -Args "/c `"`"$git`" --version > `"$said`" 2>&1`""
    Start-Sleep -Seconds 10
    if (Test-Path $said) { "git in the package: $(Get-Content $said -Raw)" }
    else { $failed += "git in the package said nothing" }
} catch {
    $failed += "git in the package: $_"
}

# The app itself, opened as from the Start menu.
Start-Process "shell:AppsFolder\$($installed.PackageFamilyName)!Catree"
Start-Sleep -Seconds 20
$running = Get-Process -Name "Catree" -ErrorAction SilentlyContinue
if ($running) {
    "the app runs: pid $($running.Id -join ', '), from $($running[0].Path)"
    "what it started: " + ((Get-CimInstance Win32_Process | Where-Object { $running.Id -contains $_.ParentProcessId } |
        ForEach-Object { $_.Name }) -join ", ")
} else {
    $failed += "the app is not running 20 seconds after it was opened"
}

# What it wrote, and where: a package's files under AppData are kept apart.
$kept = Join-Path $env:LOCALAPPDATA "Packages\$($installed.PackageFamilyName)"
"kept under ${kept}:"
Get-ChildItem $kept -Recurse -File -ErrorAction SilentlyContinue | Select-Object -First 40 |
    ForEach-Object { "  " + $_.FullName.Substring($kept.Length) }
"under AppData outside the package:"
Get-ChildItem $env:APPDATA, $env:LOCALAPPDATA -Directory -Filter "*atree*" -ErrorAction SilentlyContinue |
    ForEach-Object { "  " + $_.FullName }

$running | Stop-Process -Force -ErrorAction SilentlyContinue
Remove-AppxPackage -Package $installed.PackageFullName

if ($failed) {
    "FAILED:"
    $failed | ForEach-Object { "  $_" }
    exit 1
}
"all of it went through"
