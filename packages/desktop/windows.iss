#define BinaryVersion GetVersionNumbersString(AddBackslash(AppSource) + "MemoDock.exe")

[Setup]
AppId=com.memodock.desktop
AppName=MemoDock
AppVersion={#AppVersion}
AppPublisher=MemoDock
VersionInfoVersion={#BinaryVersion}
VersionInfoTextVersion={#AppVersion}
VersionInfoProductVersion={#BinaryVersion}
VersionInfoProductTextVersion={#AppVersion}
DefaultDirName={localappdata}\Programs\MemoDock
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
DisableProgramGroupPage=yes
UsePreviousAppDir=yes
UninstallDisplayIcon={app}\MemoDock.exe
SetupIconFile={#AppSource}\Resources\icon.ico
OutputBaseFilename=MemoDock-{#AppVersion}-windows-x64-setup
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
RestartApplications=no
ChangesEnvironment=yes

[Files]
; 私有程序和资源必须来自同一包，历史预览版的数字版本高于 0.x。
Source: "{#AppSource}\MemoDock.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#AppSource}\bin\memodock.exe"; DestDir: "{app}\bin"; Flags: ignoreversion
Source: "{#AppSource}\Resources\*"; DestDir: "{app}\Resources"; Flags: ignoreversion recursesubdirs

[Icons]
Name: "{userprograms}\MemoDock"; Filename: "{app}\MemoDock.exe"; WorkingDir: "{app}"

[UninstallRun]
Filename: "{app}\MemoDock.exe"; Parameters: "--remove-agent-cli"; Flags: runhidden waituntilterminated; RunOnceId: "RemoveAgentCLI"

[Run]
Filename: "{app}\MemoDock.exe"; Description: "{cm:LaunchProgram,MemoDock}"; Flags: nowait postinstall skipifsilent unchecked
