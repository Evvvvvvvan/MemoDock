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

function Invoke-DesktopCheck([string]$Path, [switch]$Standalone, [switch]$OpenFolder) {
    $options = @("--launch")
    if ($Standalone) { $options += "--standalone" }
    if ($OpenFolder) { $options += "--open-folder" }
    python -B scripts/check-desktop.py $Path @options
    if ($LASTEXITCODE) { throw "Desktop test failed for $Path" }
}

function Invoke-Setup([string]$Path, [switch]$Legacy, [string]$Directory) {
    $arguments = if ($Legacy) { "/VERYSILENT /SUPPRESSMSGBOXES /NORESTART" } else { "/S" }
    if ($Directory) {
        if (!$Legacy) { throw "Directory override is only used by the Inno migration test" }
        $arguments += " /DIR=`"$Directory`""
    }
    $process = Start-Process -FilePath $Path -ArgumentList $arguments -Wait -PassThru -WindowStyle Hidden
    if ($process.ExitCode -ne 0) { throw "$Path exited with code $($process.ExitCode)" }
}

$files = @(Get-ChildItem bundle -File -Filter "*-windows-x64.zip")
if ($files.Count -ne 1) { throw "Expected one Windows package" }
$zip = $files[0]
if ($zip.Name -cnotmatch '^MemoDock-(\d+\.\d+\.\d+)-windows-x64\.zip$') {
    throw "Unexpected Windows package name"
}
$version = $Matches[1]
Assert-ArchiveDigest $zip.FullName
Expand-Archive -LiteralPath $zip.FullName -DestinationPath "Preview build"
$source = (Resolve-Path "Preview build/MemoDock").Path
$exe = Get-Item -LiteralPath "$source\MemoDock.exe"
if ($exe.VersionInfo.ProductName -ne "MemoDock" -or $exe.VersionInfo.ProductVersion -ne $version -or
    $exe.VersionInfo.ProductVersionRaw -ne [version]"$version.0") {
    throw "Windows file metadata disagrees with $version"
}
Invoke-DesktopCheck $exe.FullName

$bundle = $zip.DirectoryName
$single = Join-Path $bundle "$($zip.BaseName).exe"
Assert-ArchiveDigest $single
# 保留下载文件名，在没有配套资源目录的路径中验证单文件启动。
$empty = New-Item -ItemType Directory -Path (Join-Path $env:RUNNER_TEMP "MemoDock standalone")
$standalone = Copy-Item -LiteralPath $single -Destination $empty.FullName -PassThru
if ((Get-FileHash -LiteralPath $standalone.FullName).Hash -ne (Get-FileHash -LiteralPath $exe.FullName).Hash) {
    throw "Standalone executable does not match the portable package"
}
Invoke-DesktopCheck $standalone.FullName -Standalone
Write-Host "Standalone OK, $version matches the portable package"

$setup = Join-Path $bundle "$($zip.BaseName)-setup.exe"
if ($BuildInstaller) {
    python -B packages/desktop/build-windows.py installer --source $source --out $setup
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
$registration = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\com.memodock.desktop"
$legacyRegistration = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\com.memodock.desktop_is1"
$profileDir = Join-Path $env:USERPROFILE ".memodock"
foreach ($item in @($install, $registration, $legacyRegistration, $shortcut, $profileDir)) {
    if (Test-Path -LiteralPath $item) { throw "MemoDock profile is not empty" }
}
New-Item -ItemType Directory -Path $profileDir | Out-Null
$marker = Join-Path $profileDir "retain-me.txt"
$value = [guid]::NewGuid().ToString()
Set-Content -LiteralPath $marker -Value $value -NoNewline

function Test-Install([string]$Stage) {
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
    Write-Host "$Stage OK, $version matches the portable package"
}

function Test-LaunchAndUninstall {
    Invoke-DesktopCheck "$install\MemoDock.exe" -OpenFolder
    $uninstallers = @(Get-ChildItem -LiteralPath $install -Filter "Uninstall.exe" -File)
    if ($uninstallers.Count -ne 1) { throw "Expected a single uninstaller" }
    Invoke-Setup $uninstallers[0].FullName
    foreach ($item in @("$install\MemoDock.exe", "$install\Resources", "$install\bin", $registration, $shortcut)) {
        if (Test-Path -LiteralPath $item) { throw "Uninstall left $item" }
    }
    if ((Get-Content -LiteralPath $marker -Raw) -ne $value) { throw "Uninstall changed user data" }
    Write-Host "Uninstall OK, user data preserved"
}

Test-Install "Install"
Test-Install "Reinstall"
Test-LaunchAndUninstall

if ($BuildInstaller -and $env:MEMODOCK_BASELINE_SETUP) {
    # 固定旧发布包摘要，确保验收覆盖高版本号的真实旧程序。
    $previous = $env:MEMODOCK_BASELINE_SETUP
    if ((Get-FileHash -LiteralPath $previous -Algorithm SHA256).Hash -ne '63514f377db47e305d0048614e2eaf3e7cddffaa87f7eba283b972f0a39f318d') {
        throw "Unexpected 0.0.1 installer"
    }
    $install = Join-Path $env:LOCALAPPDATA "Programs\MemoDock legacy QA"
    Invoke-Setup $previous -Legacy -Directory $install
    if ((Get-Item -LiteralPath "$install\MemoDock.exe").VersionInfo.ProductVersion -ne "0.0.1" -or
        (Get-ItemProperty -LiteralPath $legacyRegistration).DisplayVersion -ne "0.0.1") {
        throw "0.0.1 was not installed"
    }
    Test-Install "Upgrade from 0.0.1"
    if (Test-Path -LiteralPath $legacyRegistration) { throw "Upgrade left the Inno uninstall registration" }
    if (Get-ChildItem -LiteralPath $install -Filter 'unins*.exe') { throw "Upgrade left the Inno uninstaller" }
    Test-LaunchAndUninstall
}
