param(
    [Parameter(Mandatory=$true)][long]$Handle,
    [Parameter(Mandatory=$true)][int]$ProcessId,
    [Parameter(Mandatory=$true)][string]$Directory,
    [Parameter(Mandatory=$true)][string]$SettingsLabel,
    [Parameter(Mandatory=$true)][string]$StorageLabel,
    [Parameter(Mandatory=$true)][string]$ChangelogLabel,
    [Parameter(Mandatory=$true)][string]$DoneLabel,
    [Parameter(Mandatory=$true)][string]$OpenLabel
)

$ErrorActionPreference = "Stop"
if ($env:RUNNER_ENVIRONMENT -ne "github-hosted" -or $env:RUNNER_OS -ne "Windows") {
    throw "This test only runs in a disposable Windows desktop"
}
Add-Type -AssemblyName UIAutomationClient
Add-Type -AssemblyName UIAutomationTypes
$window = [System.Windows.Automation.AutomationElement]::FromHandle([IntPtr]$Handle)
if ($window.Current.ProcessId -ne $ProcessId) { throw "The window does not belong to the test instance" }

function Invoke-MemoDockButton([string[]]$Labels) {
    $deadline = [DateTime]::UtcNow.AddSeconds(12)
    do {
        foreach ($label in $Labels) {
            $condition = [System.Windows.Automation.PropertyCondition]::new(
                [System.Windows.Automation.AutomationElement]::NameProperty, $label)
            $control = $window.FindFirst([System.Windows.Automation.TreeScope]::Descendants, $condition)
            if ($null -eq $control -or !$control.Current.IsEnabled) { continue }
            $selection = $null
            if ($control.TryGetCurrentPattern([System.Windows.Automation.SelectionItemPattern]::Pattern, [ref]$selection)) {
                $selection.Select()
                return
            }
            $invoke = $null
            if ($control.TryGetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern, [ref]$invoke)) {
                $invoke.Invoke()
                Write-Host "Activated $label in the installed app"
                return
            }
        }
        Start-Sleep -Milliseconds 200
    } while ([DateTime]::UtcNow -lt $deadline)
    throw "No actionable control for $($Labels[0])"
}

Invoke-MemoDockButton @("Settings & data", $SettingsLabel)
Invoke-MemoDockButton @("Changelog", $ChangelogLabel)
$previous = Select-String -Path "$PSScriptRoot/../CHANGELOG.md" -Pattern '^## MemoDock ([0-9.]+)$' | Select-Object -Skip 1 -First 1
Invoke-MemoDockButton @($previous.Matches[0].Groups[1].Value)
Invoke-MemoDockButton @("Done", $DoneLabel)
Invoke-MemoDockButton @("Data & backup", $StorageLabel)
Invoke-MemoDockButton @("Open folder", $OpenLabel)
$shell = New-Object -ComObject Shell.Application
$deadline = [DateTime]::UtcNow.AddSeconds(15)
do {
    foreach ($folder in $shell.Windows()) {
        if ($folder.Document.Folder.Self.Path -eq $Directory) {
            Write-Host "Explorer opened the exact test data folder"
            $folder.Quit()
            return
        }
    }
    Start-Sleep -Milliseconds 250
} while ([DateTime]::UtcNow -lt $deadline)
throw "Explorer did not show the test data folder"
