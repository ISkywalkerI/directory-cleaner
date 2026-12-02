; Directory Cleaner - Windows per-user installer
; Build: ISCC.exe /DAppVersion=1.0.0 /DSourceDir=dist packaging\windows\DirectoryCleaner.iss

#define AppName "Directory Cleaner"
#define AppPublisher "BaoSight"
#define AppURL "https://github.com/ISkywalkerI/directory-cleaner"

#ifndef AppVersion
  #define AppVersion "0.0.0"
#endif
#ifndef SourceDir
  #define SourceDir "..\..\dist"
#endif

[Setup]
AppId={{8F3C2B71-6D4A-4F0B-9C1E-2A7D5E9B4C60}
AppName={#AppName}
AppVersion={#AppVersion}
AppVerName={#AppName} {#AppVersion}
AppPublisher={#AppPublisher}
AppPublisherURL={#AppURL}
AppSupportURL={#AppURL}/issues
AppUpdatesURL={#AppURL}/releases
DefaultDirName={localappdata}\Programs\Directory Cleaner
DefaultGroupName={#AppName}
DisableProgramGroupPage=yes
DisableDirPage=auto
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0
OutputDir=..\..\artifacts\packages
OutputBaseFilename=DirectoryCleaner-{#AppVersion}-Setup
SetupIconFile=..\..\build\windows\icon.ico
UninstallDisplayIcon={app}\dircleaner-gui.exe
UninstallDisplayName={#AppName}
Compression=lzma2/ultra64
SolidCompression=yes
WizardStyle=modern
CloseApplications=yes
CloseApplicationsFilter=dircleaner-gui.exe,dircleaner-cli.exe
RestartApplications=no
SetupLogging=yes
AllowNoIcons=yes
UsePreviousAppDir=yes

[Languages]
; Inno Setup 官方包不含简体中文语言文件；界面使用英文，程序本身为中文。
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked

[Files]
Source: "{#SourceDir}\dircleaner-gui.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\dircleaner-cli.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\deploy\*"; DestDir: "{app}\deploy"; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "{#SourceDir}\tools\nssm.exe"; DestDir: "{app}\tools"; Flags: ignoreversion
Source: "{#SourceDir}\licenses\*"; DestDir: "{app}\licenses"; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "{#SourceDir}\LICENSE"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\VERSION.json"; DestDir: "{app}"; Flags: ignoreversion
; 用户配置：首次安装生成，升级不覆盖，卸载不删除
Source: "{#SourceDir}\directory-cleaner.yaml"; DestDir: "{app}"; Flags: onlyifdoesntexist uninsneveruninstall
Source: "{#SourceDir}\directory-cleaner.yaml.example"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\{#AppName}"; Filename: "{app}\dircleaner-gui.exe"; WorkingDir: "{app}"
Name: "{autodesktop}\{#AppName}"; Filename: "{app}\dircleaner-gui.exe"; WorkingDir: "{app}"; Tasks: desktopicon

[Run]
Filename: "{app}\dircleaner-gui.exe"; Description: "{cm:LaunchProgram,{#StringChange(AppName, '&', '&&')}}"; Flags: nowait postinstall skipifsilent

[Code]
const
  WebView2Key = 'Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}';

function WebView2Present(): Boolean;
begin
  Result :=
    RegValueExists(HKCU, WebView2Key, 'pv') or
    RegValueExists(HKLM64, WebView2Key, 'pv') or
    RegValueExists(HKLM32, WebView2Key, 'pv');
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if (CurStep = ssPostInstall) and (not WebView2Present()) then
    MsgBox('未检测到 WebView2 运行时，桌面界面将无法启动。' + #13#10 +
           '请安装 https://go.microsoft.com/fwlink/p/?LinkId=2124703 后重新打开。' + #13#10 +
           '命令行程序 dircleaner-cli.exe 不受影响。', mbInformation, MB_OK);
end;

function RemoveLegacyService(): Boolean;
var
  ResultCode: Integer;
begin
  Result := True;
  if Exec(ExpandConstant('{sys}\sc.exe'), 'query directory-cleaner', '',
          SW_HIDE, ewWaitUntilTerminated, ResultCode) and (ResultCode = 0) then
  begin
    if MsgBox('检测到 Windows 服务 "directory-cleaner"。' + #13#10 +
              '卸载前需要管理员权限停止并移除该服务，是否继续？',
              mbConfirmation, MB_YESNO) = IDYES then
    begin
      if (not ShellExec('runas', ExpandConstant('{app}\tools\nssm.exe'),
                        'remove directory-cleaner confirm', '', SW_HIDE,
                        ewWaitUntilTerminated, ResultCode)) or (ResultCode <> 0) then
      begin
        MsgBox('服务移除失败或被取消。请先在应用内卸载服务，再卸载程序。',
               mbError, MB_OK);
        Result := False;
      end;
    end
    else
      Result := False;
  end;
end;

function InitializeUninstall(): Boolean;
begin
  Result := RemoveLegacyService();
end;
