$ErrorActionPreference = "Stop"
$files = @(Get-ChildItem bundle -File -Filter "*-windows-x64.zip")
if ($files.Count -ne 1) { throw "Expected one Windows package" }
$zip = $files[0]
$digest = (Get-FileHash $zip.FullName -Algorithm SHA256).Hash
if ((Get-Content bundle/SHA256SUMS.txt) -notcontains "$digest  $($zip.Name)") { throw "Invalid SHA-256" }
Expand-Archive -LiteralPath $zip.FullName -DestinationPath "Preview build"
$apps = @(Get-ChildItem "Preview build" -Recurse -File -Filter MemoDock.exe)
if ($apps.Count -ne 1) { throw "Expected one MemoDock.exe" }
python -B scripts/check-desktop.py "$($apps[0].FullName)" --launch
