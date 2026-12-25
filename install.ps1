# Installs gokage (https://github.com/PfauLabs/gokage) on Windows.
#
#   irm https://github.com/PfauLabs/gokage/releases/latest/download/install.ps1 | iex
#
# Environment:
#   GOKAGE_VERSION         release to install, such as 0.1.0 (default: the latest)
#   GOKAGE_BIN_DIR         where the binary goes (default: %LOCALAPPDATA%\gokage\bin)
#   GOKAGE_NO_MODIFY_PATH  set to 1 to leave the PATH of the user alone
#   GOKAGE_RELEASES_URL    where the releases are, for a mirror or a test

[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

$Releases = if ($env:GOKAGE_RELEASES_URL) { $env:GOKAGE_RELEASES_URL } else { "https://github.com/PfauLabs/gokage/releases" }
$BinDir = if ($env:GOKAGE_BIN_DIR) { $env:GOKAGE_BIN_DIR } else { Join-Path $env:LOCALAPPDATA "gokage\bin" }

# The page of the latest release redirects to its tag. The API would say the same, but it
# allows only 60 requests an hour.
function Get-LatestVersion {
    $request = [Net.HttpWebRequest]::Create("$Releases/latest")
    $request.AllowAutoRedirect = $false
    $response = $request.GetResponse()
    $location = $response.Headers["Location"]
    $response.Close()
    if ($location -notmatch '/tag/v([^/\s]+)$') {
        throw "gokage: cannot tell the latest release from $Releases/latest; set GOKAGE_VERSION"
    }
    return $Matches[1]
}

function Get-Release([string]$Url, [string]$File) {
    try {
        Invoke-WebRequest -Uri $Url -OutFile $File -UseBasicParsing
    } catch {
        throw "gokage: cannot download ${Url}: $_"
    }
}

function Test-InPath([string]$Path) {
    return ($Path -split ";" | ForEach-Object { $_.Trim().TrimEnd("\") }) -contains $BinDir.TrimEnd("\")
}

# Adds $BinDir to the PATH of the user and tells whether that was needed. [Environment] would
# read the other entries with their variables filled in and write them back like that, so that
# %JAVA_HOME%\bin no longer follows JAVA_HOME.
function Add-ToUserPath {
    $key = [Microsoft.Win32.Registry]::CurrentUser.CreateSubKey("Environment")
    try {
        $kind = [Microsoft.Win32.RegistryValueKind]::ExpandString
        if ($key.GetValueNames() -contains "Path") { $kind = $key.GetValueKind("Path") }
        $raw = [string]$key.GetValue("Path", "", [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)
        if (Test-InPath ([Environment]::ExpandEnvironmentVariables($raw))) { return $false }
        $key.SetValue("Path", (@($raw, $BinDir) -ne "" -join ";"), $kind)
    } finally {
        $key.Close()
    }
    # Programs hear about a change from [Environment] alone, so make one: delete a variable
    # that does not exist. A plain $null would arrive as an empty string.
    [Environment]::SetEnvironmentVariable("GOKAGE_PATH_CHANGED", [NullString]::Value, "User")
    return $true
}

function Install-Gokage {
    # Set here and not at the top, because `iex` runs this file in the session of the user.
    $ErrorActionPreference = "Stop"
    # The progress bar of Windows PowerShell slows downloads down many times.
    $ProgressPreference = "SilentlyContinue"

    # A 32-bit PowerShell reports x86, and the real architecture in the second variable.
    $machine = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
    $arch = switch ($machine) {
        "AMD64" { "amd64" }
        "ARM64" { "arm64" }
        default { throw "gokage: there is no build for $machine" }
    }
    $version = if ($env:GOKAGE_VERSION) { $env:GOKAGE_VERSION } else { Get-LatestVersion }
    $version = $version -replace "^v", ""
    $name = "gokage-$version-windows-$arch"
    $url = "$Releases/download/v$version"
    $dest = Join-Path $BinDir "gokage.exe"

    # Every gokage binary names its module, so any other file of that name is somebody else's.
    if ((Test-Path -LiteralPath $dest) -and -not (
            (Test-Path -LiteralPath $dest -PathType Leaf) -and
            (Select-String -LiteralPath $dest -SimpleMatch "github.com/PfauLabs/gokage" -Quiet))) {
        throw "gokage: $dest is not a gokage binary, so it stays; set GOKAGE_BIN_DIR to another directory"
    }

    $tmp = Join-Path ([IO.Path]::GetTempPath()) ("gokage-" + [Guid]::NewGuid().ToString("N"))
    $new = Join-Path $BinDir ("gokage-" + [Guid]::NewGuid().ToString("N") + ".exe")
    New-Item -ItemType Directory -Path $tmp | Out-Null
    try {
        Write-Host "Installing gokage $version (windows-$arch)"
        $zip = Join-Path $tmp "$name.zip"
        $sums = Join-Path $tmp "SHA256SUMS.txt"
        Get-Release "$url/$name.zip" $zip
        Get-Release "$url/SHA256SUMS.txt" $sums
        $hash = (Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash
        if (-not (Select-String -LiteralPath $sums -SimpleMatch "$hash  $name.zip" -Quiet)) {
            throw "gokage: the checksum of $name.zip is wrong"
        }
        Expand-Archive -LiteralPath $zip -DestinationPath $tmp

        # The binary has to run before it takes the place of an older one.
        New-Item -ItemType Directory -Path $BinDir -Force | Out-Null
        Copy-Item -LiteralPath (Join-Path $tmp "$name\gokage.exe") -Destination $new
        $installed = & $new --version
        if ($LASTEXITCODE -ne 0) { throw "gokage: the downloaded binary does not run here" }
        Move-Item -LiteralPath $new -Destination $dest -Force
        Write-Host "Installed $installed to $dest"
    } finally {
        Remove-Item -LiteralPath $tmp, $new -Recurse -Force -ErrorAction SilentlyContinue
    }

    if ($env:GOKAGE_NO_MODIFY_PATH -ne "1") {
        if (Add-ToUserPath) {
            Write-Host "Added $BinDir to your PATH; other terminals see it once you reopen them."
        }
        if (-not (Test-InPath $env:Path)) { $env:Path = "$BinDir;$env:Path" }
    }
    if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
        Write-Warning "gokage needs the go command, which is not on your PATH. Get Go from https://go.dev/dl/"
    }
}

Install-Gokage
