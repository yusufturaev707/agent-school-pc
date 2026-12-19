; =====================================================================
;  School Device Agent — Windows installer (Inno Setup 6)
;
;  Yig'ish (CI yoki qo'lda):
;    iscc /DAppVersion=1.2.0 /DApiUrl=https://api.example.uz /DEnrollToken=XXXX ^
;         /Ssigntool="signtool.exe sign /fd sha256 /tr http://timestamp.digicert.com /td sha256 /f cert.pfx /p PAROL $f" ^
;         schoolagent.iss
;
;  Ommaviy (jim) o'rnatish:
;    SchoolAgentSetup-1.2.0.exe /VERYSILENT /SCHOOLID=1205
;    (SCHOOLID berilmasa — konsol oynasida Viloyat -> Tuman -> Maktab tanlovi chiqadi)
;
;  Ko'rinmaslik (spec 3.4): yorliq yo'q, Start menyu yo'q, "Apps & features"
;  ro'yxatida yo'q (CreateUninstallRegKey=no). Uninstaller faqat o'rnatish
;  papkasida turadi va server bergan ruxsat kodini talab qiladi.
; =====================================================================

#ifndef AppVersion
  #define AppVersion "0.0.0"
#endif
#ifndef ApiUrl
  #define ApiUrl "https://api.example.uz"
#endif
#ifndef EnrollToken
  #define EnrollToken ""
#endif
#ifndef DistDir
  #define DistDir "..\..\dist\windows-amd64"
#endif

[Setup]
AppId={{6C7E2A51-3B0F-4E8C-9B5D-5A1F0C9D2E47}
AppName=School Device Agent
AppVersion={#AppVersion}
AppPublisher=School Device Agent
DefaultDirName={autopf}\SchoolAgent
DisableDirPage=yes
DisableProgramGroupPage=yes
DisableReadyPage=no
PrivilegesRequired=admin
; --- Apps ro'yxatida ko'rinmasin, lekin uninstaller mavjud bo'lsin ---
Uninstallable=yes
CreateUninstallRegKey=no
UninstallFilesDir={app}\uninstall
; ---
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
; Go 1.21+ Windows 7/8 ni qo'llamaydi — eng kami Windows 10
MinVersion=10.0
OutputDir=..\..\dist\installer
OutputBaseFilename=SchoolAgentSetup-{#AppVersion}
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
CloseApplications=no
SetupLogging=yes
#ifdef SIGN
SignTool=signtool
SignedUninstaller=yes
#endif

[Languages]
Name: "en"; MessagesFile: "compiler:Default.isl"

[Files]
; Guardian — barqaror yo'lda; agent — A/B update uchun versiya papkasida
Source: "{#DistDir}\guardian.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#DistDir}\agent.exe"; DestDir: "{app}\versions\{#AppVersion}"; Flags: ignoreversion
; Enrollment o'rnatishdan OLDIN ishlashi uchun vaqtinchalik nusxa
Source: "{#DistDir}\agent.exe"; DestDir: "{tmp}"; Flags: dontcopy

[Icons]
; Ataylab bo'sh: ish stolida ham, Start menyuda ham yorliq yaratilmaydi.

[UninstallDelete]
Type: filesandordirs; Name: "{app}\versions"
Type: files;          Name: "{app}\state.json"
Type: filesandordirs; Name: "{commonappdata}\SchoolAgent"

[Code]
var
  ServerPage: TInputQueryWizardPage;

function InitializeSetup(): Boolean;
begin
  Result := True;
  if not IsAdmin then
  begin
    MsgBox('O''rnatish uchun administrator huquqi kerak.' + #13#10 +
           'Faylni o''ng tugma bilan bosib "Run as administrator" ni tanlang.', mbCriticalError, MB_OK);
    Result := False;
  end;
end;

procedure InitializeWizard();
begin
  ServerPage := CreateInputQueryPage(wpWelcome,
    'Server sozlamalari', 'Markaziy server manzili va o''rnatish tokeni',
    'Qiymatlar odatda installer ichiga oldindan yozilgan bo''ladi.');
  ServerPage.Add('API manzili:', False);
  ServerPage.Add('Enrollment token:', True);
  ServerPage.Values[0] := ExpandConstant('{param:SERVER|{#ApiUrl}}');
  ServerPage.Values[1] := ExpandConstant('{param:TOKEN|{#EnrollToken}}');
end;

// 1-qadam (fayllar ko'chirilishidan OLDIN): kompyuterni maktabga biriktirish.
// Muvaffaqiyatsiz bo'lsa — o'rnatish to'xtaydi, tizimda hech narsa qolmaydi.
function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  ResultCode: Integer;
  Params, SchoolID: String;
begin
  Result := '';
  ExtractTemporaryFile('agent.exe');
  Params := 'enroll --server "' + ServerPage.Values[0] + '" --token "' + ServerPage.Values[1] + '"';
  SchoolID := ExpandConstant('{param:SCHOOLID|0}');
  if SchoolID <> '0' then
    Params := Params + ' --school-id ' + SchoolID;

  // Konsol oynasi ko'rinadi: texnik xodim Viloyat -> Tuman -> Maktabni tanlaydi
  if not Exec(ExpandConstant('{tmp}\agent.exe'), Params, '', SW_SHOW, ewWaitUntilTerminated, ResultCode)
     or (ResultCode <> 0) then
    Result := 'Kompyuterni ro''yxatdan o''tkazib bo''lmadi (kod ' + IntToStr(ResultCode) + ').' + #13#10 +
              'Internet aloqasi, server manzili va tokenni tekshiring.';
end;

// 2-qadam (fayllar ko'chirilgandan keyin): xizmatlar, himoya, auto-restart.
procedure CurStepChanged(CurStep: TSetupStep);
var
  ResultCode: Integer;
begin
  if CurStep = ssPostInstall then
  begin
    if not Exec(ExpandConstant('{app}\guardian.exe'), 'install --version {#AppVersion}', '',
                SW_HIDE, ewWaitUntilTerminated, ResultCode) or (ResultCode <> 0) then
      MsgBox('Xizmatlarni o''rnatishda xato (kod ' + IntToStr(ResultCode) + ').' + #13#10 +
             'Jurnal: C:\ProgramData\SchoolAgent\logs', mbError, MB_OK);
  end;
end;

// Joriy agent versiyasi — Guardian holat faylidan ({app}\state.json: "current": "1.2.0")
function CurrentAgentExe(): String;
var
  State: AnsiString;
  P, Q: Integer;
  Version: String;
begin
  Result := '';
  if not LoadStringFromFile(ExpandConstant('{app}\state.json'), State) then Exit;
  P := Pos('"current": "', State);
  if P = 0 then Exit;
  Version := Copy(State, P + 12, 20);
  Q := Pos('"', Version);
  if Q > 0 then
    Version := Copy(Version, 1, Q - 1);
  Result := ExpandConstant('{app}\versions\') + Version + '\agent.exe';
end;

// Boshqariladigan o'chirish: server ruxsat kodi bo'lmasa — o'chirmaydi.
function InitializeUninstall(): Boolean;
var
  ResultCode: Integer;
  Exe: String;
begin
  Result := False;
  Exe := CurrentAgentExe();
  if (Exe = '') or not FileExists(Exe) then
  begin
    MsgBox('Agent fayllari topilmadi.', mbError, MB_OK);
    Exit;
  end;
  if Exec(Exe, 'uninstall', '', SW_SHOW, ewWaitUntilTerminated, ResultCode) and (ResultCode = 0) then
    Result := True
  else
    MsgBox('O''chirish rad etildi: ruxsat kodi noto''g''ri yoki muddati o''tgan.', mbError, MB_OK);
end;
