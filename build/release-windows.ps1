#Requires -Version 5.1
[CmdletBinding()]
param()

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
$root = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..'))
$bin = Join-Path $PSScriptRoot 'bin'
$release = Join-Path $bin 'release'
$installer = Join-Path $PSScriptRoot 'windows\installer'
$prefix = 'vrcft-go2-windows-x64'

function Get-ReleaseCompiler {
    $tool = Get-Command makensis.exe -CommandType Application -ErrorAction SilentlyContinue
    if ($tool) { return $tool.Source }
    foreach ($parent in @(${env:ProgramFiles(x86)}, $env:ProgramFiles)) {
        if ($parent) {
            $path = Join-Path $parent 'NSIS\makensis.exe'
            if (Test-Path -LiteralPath $path -PathType Leaf) { return $path }
        }
    }

    # Pin the portable distribution. Never run binaries left in a previous staging directory.
    $archive = Join-Path $root '.tmp\nsis-3.13.zip'
    $expected = 'BA63DFFC4410EE89193E1CB5A41989991BD77C61068DA17E3156D136B7B0B3D8'
    if (!(Test-Path -LiteralPath $archive) -or (Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash -ne $expected) {
        Write-Host 'Downloading portable NSIS 3.13...'
        New-Item -ItemType Directory -Force -Path (Split-Path $archive) | Out-Null
        & curl.exe --fail --location --proto '=https' --retry 2 --max-time 120 --output $archive 'https://downloads.sourceforge.net/project/nsis/NSIS%203/3.13/nsis-3.13.zip'
        if ($LASTEXITCODE -ne 0) { throw 'Download failed. Install NSIS 3 or put makensis.exe on PATH.' }
    }
    if ((Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash -ne $expected) { throw 'NSIS checksum mismatch' }
    Expand-Archive -LiteralPath $archive -DestinationPath $stage
    $env:NSISDIR = Join-Path $stage 'nsis-3.13'
    return Join-Path $env:NSISDIR 'Bin\makensis.exe'
}

function Assert-X64Executable([string]$Path) {
    $reader = [IO.BinaryReader]::new([IO.File]::OpenRead($Path))
    try {
        if ($reader.ReadUInt16() -ne 0x5A4D) { throw "Invalid executable: $Path" }
        $reader.BaseStream.Position = 0x3C
        $reader.BaseStream.Position = $reader.ReadUInt32()
        if ($reader.ReadUInt32() -ne 0x4550 -or $reader.ReadUInt16() -ne 0x8664) {
            throw "Expected an x64 PE file: $Path"
        }
    } finally { $reader.Dispose() }
}

$previous = @{}
foreach ($key in 'PATH','GOOS','GOARCH','GOAMD64','GOCACHE','NSISDIR','GIT_CONFIG_COUNT') {
    $previous[$key] = [Environment]::GetEnvironmentVariable($key)
}
# The two plugin build scripts append two safe.directory entries each.
$count = [int]$previous['GIT_CONFIG_COUNT']
foreach ($index in $count..($count + 3)) {
    foreach ($key in "GIT_CONFIG_KEY_$index","GIT_CONFIG_VALUE_$index") {
        $previous[$key] = [Environment]::GetEnvironmentVariable($key)
    }
}
# Wails resolves the checked-in installer template and writes a WebView2 bootstrapper.
# Preserve the checkout's original files even if compilation fails.
$tools = Join-Path $installer 'wails_tools.nsh'
$bootstrap = Join-Path $installer 'tmp\MicrosoftEdgeWebview2Setup.exe'
$originalTools = [IO.File]::ReadAllBytes($tools)
$originalBootstrap = if (Test-Path -LiteralPath $bootstrap) { ,([IO.File]::ReadAllBytes($bootstrap)) }
$stage = Join-Path $bin ('.release-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $stage | Out-Null
Push-Location $root
try {
    $env:GOCACHE = Join-Path $root '.go-gocache'
    New-Item -ItemType Directory -Force -Path $env:GOCACHE | Out-Null
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    $env:GOAMD64 = 'v1'
    $compiler = Get-ReleaseCompiler
    $compilerDir = Split-Path $compiler
    $env:PATH = "$compilerDir;$env:PATH"

    $pluginRoot = Join-Path $bin 'plugins'
    $files = @('vrcft-go2.exe')
    foreach ($id in 'steamlink','pico-connect') {
        & (Join-Path $PSScriptRoot "build-$id.ps1") -PluginRoot $pluginRoot
        if ($LASTEXITCODE -ne 0) { throw "Building $id failed" }
        $files += "plugins/$id/manifest.json", "plugins/$id/$id-plugin.exe"
    }

    $app = Join-Path $bin 'vrcft-go2.exe'
    $full = Join-Path $bin 'vrcft-go2-amd64-installer.exe'
    $core = Join-Path $bin 'vrcft-go2-amd64-core-installer.exe'
    $started = [DateTime]::UtcNow
    & wails build -platform windows/amd64 -o vrcft-go2.exe -nsis
    if ($LASTEXITCODE -ne 0) { throw 'Wails build or full installer failed' }
    Push-Location $installer
    try {
        & $compiler -V2 "-DARG_WAILS_AMD64_BINARY=$app" -DVRCFT_CORE_ONLY project.nsi
        if ($LASTEXITCODE -ne 0) { throw 'Core installer failed' }
    } finally { Pop-Location }
    foreach ($file in $app,$full,$core) {
        $item = Get-Item -LiteralPath $file
        if (!$item.Length -or $item.LastWriteTimeUtc -lt $started) { throw "Missing or stale output: $file" }
    }

    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $zipPath = Join-Path $stage "$prefix-bundle.zip"
    $zip = [IO.Compression.ZipFile]::Open($zipPath, 'Create')
    try {
        foreach ($name in $files) {
            $path = Join-Path $bin $name
            if ($name.EndsWith('.exe')) { Assert-X64Executable $path }
            [IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zip, $path, $name) | Out-Null
        }
    } finally { $zip.Dispose() }

    New-Item -ItemType Directory -Force -Path $release | Out-Null
    Copy-Item -LiteralPath $app -Destination (Join-Path $release "$prefix.exe") -Force
    Copy-Item -LiteralPath $core -Destination (Join-Path $release "$prefix-core-setup.exe") -Force
    Copy-Item -LiteralPath $full -Destination (Join-Path $release "$prefix-bundle-setup.exe") -Force
    Copy-Item -LiteralPath $zipPath -Destination $release -Force
    Write-Host "Windows x64 release: $release"
    Get-ChildItem -LiteralPath $release -File | Select-Object Name, Length
} finally {
    Pop-Location
    foreach ($key in $previous.Keys) { [Environment]::SetEnvironmentVariable($key, $previous[$key]) }
    [IO.File]::WriteAllBytes($tools, $originalTools)
    if ($null -ne $originalBootstrap) { [IO.File]::WriteAllBytes($bootstrap, $originalBootstrap) }
    elseif (Test-Path -LiteralPath $bootstrap) { Remove-Item -LiteralPath $bootstrap }
    $temp = Get-Item -LiteralPath $stage
    if ($temp.Parent.FullName -eq $bin -and $temp.Name -match '^\.release-[a-f0-9]{32}$' -and !($temp.Attributes -band [IO.FileAttributes]::ReparsePoint)) {
        Remove-Item -LiteralPath $temp.FullName -Recurse -Force
    }
}
