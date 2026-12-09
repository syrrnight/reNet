; Inno Setup script. Built by scripts/build.ps1 (needs dist/ filled first):
;   ISCC /DVersion=1.0.1 /DFileVersion=1.0.1.0 installer\renet.iss
#ifndef Version
  #define Version "1.0.1"
#endif
#ifndef FileVersion
  #define FileVersion "1.0.1.0"
#endif

[Setup]
AppId={{7A0BCB3B-416B-4146-9D07-FB0D53D9E8E6}
AppName=reNet
AppVersion={#Version}
AppVerName=reNet {#Version}
AppPublisher=night
#ifdef RepoUrl
AppPublisherURL={#RepoUrl}
AppSupportURL={#RepoUrl}/issues
AppUpdatesURL={#RepoUrl}/releases
#endif
VersionInfoVersion={#FileVersion}
DefaultDirName={autopf}\renet
DefaultGroupName=renet
DisableProgramGroupPage=yes
; The TUN adapter and routes need admin, and so does writing to Program Files.
PrivilegesRequired=admin
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0.17763
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
LicenseFile=LICENSE
InfoBeforeFile=installer\privacy.txt
SourceDir=..
OutputDir=dist
OutputBaseFilename=renet-setup
UninstallDisplayIcon={app}\renet.ico
CloseApplications=no
; Uninstall removes %LOCALAPPDATA%\renet (status/log files) of the user who installed.
UsedUserAreasWarning=no

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "ispnames"; Description: "Show ISP names (asks ipwho.is who provides each connection)"; GroupDescription: "Privacy:"
Name: "autostart"; Description: "Start reNet when I sign in (no UAC prompt)"; GroupDescription: "Startup:"; Flags: unchecked
Name: "desktopicon"; Description: "Create a &desktop shortcut"; GroupDescription: "Shortcuts:"; Flags: unchecked

[Files]
Source: "dist\renet.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "dist\renet-tray.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "dist\wintun.dll"; DestDir: "{app}"; Flags: ignoreversion
Source: "dist\wintun-LICENSE.txt"; DestDir: "{app}"; Flags: ignoreversion
Source: "dist\renet.ico"; DestDir: "{app}"; Flags: ignoreversion
Source: "LICENSE"; DestDir: "{app}"; Flags: ignoreversion
Source: "THIRD-PARTY-NOTICES.md"; DestDir: "{app}"; Flags: ignoreversion
Source: "README.md"; DestDir: "{app}"; Flags: ignoreversion isreadme

[Icons]
Name: "{autoprograms}\reNet"; Filename: "{app}\renet-tray.exe"; IconFilename: "{app}\renet.ico"; Comment: "Use all your network adapters at once"
Name: "{autodesktop}\reNet"; Filename: "{app}\renet-tray.exe"; IconFilename: "{app}\renet.ico"; Tasks: desktopicon

[Run]
; Silent installs can pass /MERGETASKS=!ispnames. It runs twice, because the settings are per Windows
; account: once as the signed-in user, and once as the account Setup runs as. They are the same account
; unless a standard user elevated with a different admin account, and then the tray, which runs elevated,
; reads the admin account's settings and would never see the choice. The second run is harmless otherwise.
Filename: "{app}\renet.exe"; Parameters: "isp-names off"; Flags: runhidden runasoriginaluser; Check: TurnIspNamesOff
Filename: "{app}\renet.exe"; Parameters: "isp-names off"; Flags: runhidden; Check: TurnIspNamesOff
Filename: "{app}\renet.exe"; Parameters: "isp-names on"; Flags: runhidden runasoriginaluser; Check: TurnIspNamesOn
Filename: "{app}\renet.exe"; Parameters: "isp-names on"; Flags: runhidden; Check: TurnIspNamesOn
Filename: "{app}\renet.exe"; Parameters: "autostart on"; Flags: runhidden; Tasks: autostart; StatusMsg: "Enabling start at sign-in..."
; The installer is already elevated, so the tray starts without a second UAC prompt.
Filename: "{app}\renet-tray.exe"; Description: "Start reNet now"; Flags: nowait postinstall; Check: ShouldStartTray

[UninstallRun]
Filename: "{app}\renet.exe"; Parameters: "autostart off"; Flags: runhidden; RunOnceId: "AutostartOff"

[UninstallDelete]
Type: filesandordirs; Name: "{localappdata}\renet"

[Code]
// The tick box is applied when it changes from the last install, not on every upgrade: Setup
// remembers the last choice, and someone may have switched the names on or off in the tray since.
var PreviousIspNames: String;

procedure InitializeWizard;
begin
  PreviousIspNames := GetPreviousData('IspNames', 'on');
end;

procedure RegisterPreviousData(PreviousDataKey: Integer);
begin
  if WizardIsTaskSelected('ispnames') then
    SetPreviousData(PreviousDataKey, 'IspNames', 'on')
  else
    SetPreviousData(PreviousDataKey, 'IspNames', 'off');
end;

function TurnIspNamesOff: Boolean;
begin
  Result := (not WizardIsTaskSelected('ispnames')) and (PreviousIspNames <> 'off');
end;

function TurnIspNamesOn: Boolean;
begin
  Result := WizardIsTaskSelected('ispnames') and (PreviousIspNames = 'off');
end;

function ShouldStartTray: Boolean;
begin
  Result := ExpandConstant('{param:REN_NoStart|0}') <> '1';
end;

// Turn renet off and make sure no copy is running before files are replaced or removed.
// Killing it is safe: the TUN adapter and its routes disappear with the process.
procedure StopReNet;
var
  rc: Integer;
begin
  if FileExists(ExpandConstant('{app}\renet.exe')) then
    Exec(ExpandConstant('{app}\renet.exe'), 'quit', '', SW_HIDE, ewWaitUntilTerminated, rc);
  Exec(ExpandConstant('{sys}\taskkill.exe'), '/F /IM renet-tray.exe', '', SW_HIDE, ewWaitUntilTerminated, rc);
  Exec(ExpandConstant('{sys}\taskkill.exe'), '/F /IM renet.exe', '', SW_HIDE, ewWaitUntilTerminated, rc);
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  StopReNet;
  Result := '';
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usUninstall then
    StopReNet;
end;
