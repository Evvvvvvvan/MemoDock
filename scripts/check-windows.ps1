param([switch]$BuildInstaller)

$ErrorActionPreference = "Stop"
if ($env:RUNNER_ENVIRONMENT -ne "github-hosted" -or $env:RUNNER_OS -ne "Windows") {
    throw "Installer tests require a disposable GitHub-hosted Windows runner"
}

function Assert-ArchiveDigest([string]$Path) {
    $name = Split-Path $Path -Leaf
    $digest = (Get-FileHash -LiteralPath $Path -Algorithm SHA256).Hash
    if ((Get-Content bundle/SHA256SUMS.txt) -notcontains "$digest  $name") {
        throw "Invalid SHA-256 for $name"
    }
    Write-Host "$name SHA-256 OK"
}

function Invoke-DesktopCheck([string]$Path) {
    python -B scripts/check-desktop.py $Path --launch
    if ($LASTEXITCODE) { throw "Desktop test failed for $Path" }
}

function Invoke-Setup([string]$Path) {
    $process = Start-Process -FilePath $Path -ArgumentList "/VERYSILENT /SUPPRESSMSGBOXES /NORESTART" -Wait -PassThru
    if ($process.ExitCode -ne 0) { throw "$Path exited with code $($process.ExitCode)" }
}

$files = @(Get-ChildItem bundle -File -Filter "*-windows-x64.zip")
if ($files.Count -ne 1) { throw "Expected one Windows package" }
$zip = $files[0]
if ($zip.Name -cnotmatch '^MemoDock-(\d+\.\d+\.\d+(?:-preview\.\d+)?)-windows-x64\.zip$') {
    throw "Unexpected Windows package name"
}
$version = $Matches[1]
Assert-ArchiveDigest $zip.FullName
Expand-Archive -LiteralPath $zip.FullName -DestinationPath "Preview build"
$source = (Resolve-Path "Preview build/MemoDock").Path
$exe = Get-Item -LiteralPath "$source\MemoDock.exe"
if ($exe.VersionInfo.ProductName -ne "MemoDock" -or $exe.VersionInfo.ProductVersion -ne $version) {
    throw "Windows file metadata disagrees with $version"
}
Invoke-DesktopCheck $exe.FullName

$bundle = $zip.DirectoryName
$setup = Join-Path $bundle "$($zip.BaseName)-setup.exe"
if ($BuildInstaller) {
    $iscc = Join-Path ([Environment]::GetFolderPath("ProgramFilesX86")) "Inno Setup 6\ISCC.exe"
    if (!(Test-Path $iscc)) { $iscc = (Get-Command ISCC.exe).Source }
    & $iscc "/DAppVersion=$version" "/DAppSource=$source" "/O$bundle" packages\desktop\windows.iss
    if ($LASTEXITCODE) { throw "Installer build failed" }
} else {
    Assert-ArchiveDigest $setup
}
$info = [Diagnostics.FileVersionInfo]::GetVersionInfo($setup)
Write-Host "Setup product version [$($info.ProductVersion)], binary $($info.ProductVersionRaw), expected [$version]"
if ($info.ProductVersion.TrimEnd() -cne $version -or $info.ProductVersionRaw -ne $exe.VersionInfo.ProductVersionRaw) {
    throw "Installer version does not match the portable app ($version, $($exe.VersionInfo.ProductVersionRaw))"
}

# 安装与卸载只在空白用户环境中执行，使用标记文件检查原有对话目录未被覆盖。
$install = Join-Path $env:LOCALAPPDATA "Programs\MemoDock"
$shortcut = Join-Path ([Environment]::GetFolderPath("Programs")) "MemoDock.lnk"
$registration = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\com.memodock.desktop_is1"
$profileDir = Join-Path $env:USERPROFILE ".memodock"
foreach ($item in @($install, $registration, $shortcut, $profileDir)) {
    if (Test-Path -LiteralPath $item) { throw "MemoDock profile is not empty" }
}
New-Item -ItemType Directory -Path $profileDir | Out-Null
$marker = Join-Path $profileDir "retain-me.txt"
$value = [guid]::NewGuid().ToString()
Set-Content -LiteralPath $marker -Value $value -NoNewline
foreach ($stage in @("Install", "Reinstall")) {
    Invoke-Setup $setup
    if ((Get-ItemProperty -LiteralPath $registration).DisplayVersion -ne $version -or !(Test-Path $shortcut)) {
        throw "Missing installation registration or Start menu shortcut"
    }
    foreach ($file in Get-ChildItem -LiteralPath $source -File -Recurse) {
        $dest = Join-Path $install ([IO.Path]::GetRelativePath($source, $file.FullName))
        if ((Get-FileHash -LiteralPath $dest).Hash -ne (Get-FileHash -LiteralPath $file.FullName).Hash) {
            throw "Installed content mismatch for $dest"
        }
    }
    if ((Get-Content -LiteralPath $marker -Raw) -ne $value) { throw "Installation changed user data" }
    Write-Host "$stage OK, $version matches the portable package"
}
Invoke-DesktopCheck "$install\MemoDock.exe"
$uninstallers = @(Get-ChildItem -LiteralPath $install -Filter "unins*.exe" -File)
if ($uninstallers.Count -ne 1) { throw "Expected a single uninstaller" }
Invoke-Setup $uninstallers[0].FullName
foreach ($item in @("$install\MemoDock.exe", "$install\Resources", $registration, $shortcut)) {
    if (Test-Path -LiteralPath $item) { throw "Uninstall left $item" }
}
if ((Get-Content -LiteralPath $marker -Raw) -ne $value) { throw "Uninstall changed user data" }
Write-Host "Uninstall OK, user data preserved"
