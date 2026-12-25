# Runs install.ps1 against a local stand-in for GitHub Releases:
#
#   test-install.ps1 gokage-<version>-windows-<arch>.zip    (an archive for this machine)
#
# For some of the tests it changes the PATH of the user in the registry, and restores it.

param([Parameter(Mandatory = $true)][string]$Archive)

$ErrorActionPreference = "Stop"
$root = (Resolve-Path (Join-Path $PSScriptRoot "../..")).Path
$installer = Join-Path $root "install.ps1"
$file = Split-Path -Leaf $Archive
if ($file -notmatch '^gokage-(.+)-windows-[a-z0-9]+\.zip$') { throw "unexpected archive name: $file" }
$version = $Matches[1]

$work = Join-Path ([IO.Path]::GetTempPath()) ("gokage-test-" + [Guid]::NewGuid().ToString("N"))
$port = Join-Path $work "port"
$bin = Join-Path $work "bin"
$exe = Join-Path $bin "gokage.exe"
$server = $null

function Publish-Release([string]$As, [string]$Hash) {
    $dir = Join-Path $work "releases/download/v$As"
    $name = $file.Replace($version, $As)
    New-Item -ItemType Directory -Path $dir | Out-Null
    Copy-Item -LiteralPath $Archive -Destination (Join-Path $dir $name)
    Set-Content -LiteralPath (Join-Path $dir "SHA256SUMS.txt") -Value "$Hash  $name" -Encoding ASCII
}

function Assert-Installed([string]$What) {
    & $installer
    $actual = & $exe --version
    if ($actual -ne "gokage $version") { throw "FAIL - ${What}: --version printed '$actual'" }
    Write-Host "ok   - $What"
}

function Assert-Refused([string]$What, [string]$Message) {
    $refusal = $null
    try { & $installer } catch { $refusal = "$_" }
    if ($refusal -notlike "*$Message*") { throw "FAIL - ${What}: got '$refusal'" }
    if (@(Get-ChildItem -LiteralPath $env:GOKAGE_BIN_DIR).Count -ne 1) { throw "FAIL - ${What}: files were left behind" }
    Write-Host "ok   - $What"
}

$environment = [Microsoft.Win32.Registry]::CurrentUser.CreateSubKey("Environment")
$raw = [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames
$hadPath = $environment.GetValueNames() -contains "Path"
if ($hadPath) {
    $oldPath = $environment.GetValue("Path", "", $raw)
    $oldKind = $environment.GetValueKind("Path")
}

function Assert-UserPath([string]$What, [string]$Before, [string]$Kind, [string]$After) {
    $environment.SetValue("Path", $Before, $Kind)
    & $installer
    $path = $environment.GetValue("Path", "", $raw)
    $actual = $environment.GetValueKind("Path")
    if ($path -cne $After -or "$actual" -ne $Kind) { throw "FAIL - ${What}: the PATH is now $actual '$path'" }
    Write-Host "ok   - $What"
}

try {
    $hash = (Get-FileHash -LiteralPath $Archive -Algorithm SHA256).Hash.ToLowerInvariant()
    Publish-Release $version $hash
    Publish-Release "9.9.8" ("0" * 64)

    $python = if (Get-Command python -ErrorAction SilentlyContinue) { "python" } else { "python3" }
    $script = Join-Path $PSScriptRoot "fake-release-server.py"
    $server = Start-Process $python -PassThru -NoNewWindow -ArgumentList @(
        "-I", "`"$script`"", "`"$(Join-Path $work "releases")`"", "v$version", "`"$port`"")
    for ($i = 0; $i -lt 300 -and -not (Test-Path -LiteralPath $port); $i++) { Start-Sleep -Milliseconds 100 }

    $env:GOKAGE_RELEASES_URL = "http://127.0.0.1:$(Get-Content -LiteralPath $port)"
    $env:GOKAGE_BIN_DIR = $bin
    $env:GOKAGE_NO_MODIFY_PATH = "1"
    $env:GOKAGE_VERSION = ""
    Assert-Installed "installs the latest release"
    $env:GOKAGE_VERSION = "v$version"
    Assert-Installed "replaces an earlier gokage"

    $env:GOKAGE_NO_MODIFY_PATH = ""
    $entries = "%USERPROFILE%\bin;C:\tools"
    Assert-UserPath "keeps variables in the PATH" $entries "ExpandString" "$entries;$bin"
    Assert-UserPath "keeps the type of the PATH" "C:\tools" "String" "C:\tools;$bin"
    Assert-UserPath "adds itself once" "$entries;$bin" "ExpandString" "$entries;$bin"
    Assert-UserPath "finds itself behind a variable" "%GOKAGE_BIN_DIR%;C:\tools" "ExpandString" "%GOKAGE_BIN_DIR%;C:\tools"
    $environment.DeleteValue("Path")
    & $installer
    if ($environment.GetValue("Path", "", $raw) -cne $bin) { throw "FAIL - a user without a PATH gets a wrong one" }
    Write-Host "ok   - makes a PATH for a user without one"
    $env:GOKAGE_NO_MODIFY_PATH = "1"

    $env:GOKAGE_VERSION = "9.9.8"
    Assert-Refused "refuses a wrong checksum" "the checksum of"
    $env:GOKAGE_VERSION = "0.0.1"
    Assert-Refused "names the file it cannot download" "cannot download"

    $env:GOKAGE_VERSION = $version
    $env:GOKAGE_BIN_DIR = Join-Path $work "foreign"
    $foreign = Join-Path $env:GOKAGE_BIN_DIR "gokage.exe"
    New-Item -ItemType Directory -Path $env:GOKAGE_BIN_DIR | Out-Null
    Set-Content -LiteralPath $foreign -Value "mine"
    Assert-Refused "refuses to replace a foreign file" "is not a gokage binary"
    if ((Get-Content -LiteralPath $foreign) -ne "mine") { throw "FAIL - the foreign file has changed" }
} finally {
    if ($hadPath) { $environment.SetValue("Path", $oldPath, $oldKind) } else { $environment.DeleteValue("Path", $false) }
    $environment.Close()
    if ($server) { Stop-Process -Id $server.Id -ErrorAction SilentlyContinue }
    Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue
}
