# Packs the app built for Windows as an MSIX package, the form the
# Microsoft Store signs itself: what the build made but the installer,
# with a manifest and the logos the Store asks for, drawn from the icon.
#
#   powershell -File scripts/msix.ps1 -From build/windows-amd64 -Out build/catree.msix -Version 1.0.6.0
#
# Name, Publisher and PublisherName are what Partner Center gave the app
# when its name was reserved there, on the page of its identity.
# The first part of Version cannot be 0, and the last must be: the Store's
# rule, and so not the version of the app as it is.
param(
    [Parameter(Mandatory)] [string] $From,
    [Parameter(Mandatory)] [string] $Out,
    [Parameter(Mandatory)] [string] $Version,
    [string] $Name = "vulcanshen.Catree",
    [string] $Publisher = "CN=074070DD-14BD-49D4-AA6E-5F01281AA073",
    [string] $PublisherName = "vulcanshen"
)
$ErrorActionPreference = "Stop"
Add-Type -AssemblyName System.Drawing

$layout = Join-Path ([System.IO.Path]::GetTempPath()) ("catree-msix-" + [guid]::NewGuid())
New-Item -ItemType Directory -Path $layout, (Join-Path $layout "Assets") | Out-Null
Copy-Item -Path (Join-Path $From "*") -Destination $layout -Recurse -Exclude "*setup*.exe", "*.zip"

# The logos, each the icon at the size the manifest names.
$icon = [System.Drawing.Image]::FromFile((Resolve-Path (Join-Path $From "icon.png")))
foreach ($logo in @{ "StoreLogo" = 50; "Square44x44Logo" = 44; "Square150x150Logo" = 150 }.GetEnumerator()) {
    $bitmap = New-Object System.Drawing.Bitmap $logo.Value, $logo.Value
    $g = [System.Drawing.Graphics]::FromImage($bitmap)
    $g.InterpolationMode = [System.Drawing.Drawing2D.InterpolationMode]::HighQualityBicubic
    $g.DrawImage($icon, 0, 0, $logo.Value, $logo.Value)
    $g.Dispose()
    $bitmap.Save((Join-Path $layout "Assets\$($logo.Key).png"), [System.Drawing.Imaging.ImageFormat]::Png)
    $bitmap.Dispose()
}
$icon.Dispose()

# A desktop app as it is, with all the rights it has outside a package:
# it starts the git that ships with it, and the user's shell.
@"
<?xml version="1.0" encoding="utf-8"?>
<Package xmlns="http://schemas.microsoft.com/appx/manifest/foundation/windows10"
         xmlns:uap="http://schemas.microsoft.com/appx/manifest/uap/windows10"
         xmlns:rescap="http://schemas.microsoft.com/appx/manifest/foundation/windows10/restrictedcapabilities"
         IgnorableNamespaces="uap rescap">
  <Identity Name="$Name" Publisher="$Publisher" Version="$Version" ProcessorArchitecture="x64" />
  <Properties>
    <DisplayName>Catree</DisplayName>
    <PublisherDisplayName>$PublisherName</PublisherDisplayName>
    <Logo>Assets\StoreLogo.png</Logo>
  </Properties>
  <Dependencies>
    <TargetDeviceFamily Name="Windows.Desktop" MinVersion="10.0.17763.0" MaxVersionTested="10.0.22621.0" />
  </Dependencies>
  <Resources>
    <Resource Language="en-us" />
  </Resources>
  <Applications>
    <Application Id="Catree" Executable="Catree.exe" EntryPoint="Windows.FullTrustApplication">
      <uap:VisualElements DisplayName="Catree" Description="A git GUI with paw prints in its graph"
                          BackgroundColor="transparent"
                          Square150x150Logo="Assets\Square150x150Logo.png"
                          Square44x44Logo="Assets\Square44x44Logo.png" />
    </Application>
  </Applications>
  <Capabilities>
    <rescap:Capability Name="runFullTrust" />
  </Capabilities>
</Package>
"@ | Set-Content -Path (Join-Path $layout "AppxManifest.xml") -Encoding UTF8

# The newest makeappx of the Windows SDK there is.
$makeappx = Get-ChildItem "${env:ProgramFiles(x86)}\Windows Kits\10\bin\*\x64\makeappx.exe" |
    Sort-Object FullName | Select-Object -Last 1
if (-not $makeappx) { throw "no makeappx.exe: the Windows SDK is not installed" }
& $makeappx.FullName pack /o /d $layout /p $Out
if ($LASTEXITCODE -ne 0) { throw "makeappx failed with $LASTEXITCODE" }
Get-Item $Out | Format-List Name, Length
