; =====================================================================
;  School Device Agent — Windows installer (Inno Setup 6)
;
;  Yig'ish (CI yoki qo'lda):
;    iscc /DAppVersion=1.2.0 /DApiUrl=https://api.example.uz /DEnrollToken=XXXX ^
;         /Ssigntool="signtool.exe sign /fd sha256 /tr http://timestamp.digicert.com /td sha256 /f cert.pfx /p PAROL $f" ^
;         schoolagent.iss
;
;  Oddiy o'rnatish: oynada Viloyat -> Tuman -> Maktab ro'yxatlardan tanlanadi. Server manzili va
;  token installer ichida (ApiUrl, EnrollToken) va hech bir oynada ko'rsatilmaydi.
;
;  Ommaviy (jim) o'rnatish — maktab ID'si beriladi:
;    SchoolAgentSetup-1.2.0.exe /VERYSILENT /SUPPRESSMSGBOXES /SCHOOLID=1205
;  (/SUPPRESSMSGBOXES bo'lmasa, xato paytida ko'rinmas xabar oynasi "OK" ni kutib osilib qoladi)
;  Boshqa server uchun (sinov): /SERVER=https://... /TOKEN=...
;
;  Yangilash (ustidan o'rnatish): agent allaqachon o'rnatilgan kompyuterda shu installerni
;  ishga tushirish kifoya (jim: /VERYSILENT /SUPPRESSMSGBOXES). Kompyuter QAYTA ro'yxatdan o'tkazilmaydi
;  (device ID, tarix saqlanadi), xizmatlar to'xtatilib fayllar almashtiriladi, agent avtomatik
;  yangilanib installerdagidan yangiroq versiyaga o'tgan bo'lsa — o'sha versiya qoladi.
;  Guardian (guardian.exe) faqat shu yo'l bilan yangilanadi.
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
AppVerName=School Device Agent {#AppVersion}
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
; --- Belgi: maktab kompyuteri va nazorat qalqoni (manbasi assets\icon.svg, 16-40 px uchun icon-small.svg) ---
SetupIconFile=assets\setup.ico
#if Ver >= EncodeVer(6,7,0)
WizardStyle=modern dynamic windows11
; Oynaning yuqori o'ng burchagi va yakuniy sahifa. Fon shaffof - yorug' va qorong'i rejimga bir xil mos
WizardSmallImageFile=assets\wizard-small.png
WizardSmallImageBackColor=none
WizardImageFile=assets\wizard-side.png
; Bular bo'lmasa, qorong'i rejimda Inno'ning o'z rasmi chiqadi
WizardSmallImageFileDynamicDark=assets\wizard-small.png
WizardImageFileDynamicDark=assets\wizard-side.png
#else
WizardStyle=modern
#endif
CloseApplications=no
SetupLogging=yes
#ifdef SIGN
SignTool=signtool
SignedUninstaller=yes
#endif

[Languages]
Name: "en"; MessagesFile: "compiler:Default.isl"

; O'rnatish oynalaridagi matnlar o'zbekcha (Inno Setup'da tayyor o'zbekcha tarjima yo'q)
[Messages]
SetupAppTitle=O'rnatish
SetupWindowTitle=%1 - o'rnatish
InformationTitle=Ma'lumot
ConfirmTitle=Tasdiqlash
ErrorTitle=Xato
ButtonBack=< &Orqaga
ButtonNext=&Keyingi >
ButtonInstall=O'&rnatish
ButtonCancel=Bekor qilish
ButtonYes=&Ha
ButtonNo=&Yo'q
ButtonFinish=&Tayyor
ExitSetupTitle=O'rnatishni to'xtatish
ExitSetupMessage=O'rnatish hali tugamadi. Hozir chiqsangiz, dastur o'rnatilmaydi.%n%nKeyinroq shu faylni qayta ishga tushirib o'rnatishingiz mumkin.%n%nO'rnatish to'xtatilsinmi?
SetupAlreadyRunning=O'rnatish dasturi allaqachon ishlab turibdi.
WizardReady=O'rnatishga tayyor
ReadyLabel1=Ma'lumotlarni tekshirib, o'rnatishni boshlang.
ReadyLabel2a=Hammasi to'g'ri bo'lsa, "O'rnatish" tugmasini bosing.
ReadyLabel2b=Davom etish uchun "O'rnatish" tugmasini bosing.
WizardPreparing=Tayyorgarlik
PreparingDesc=[name] o'rnatishga tayyorlanmoqda.
CannotContinue=O'rnatishni davom ettirib bo'lmaydi. Chiqish uchun "Bekor qilish" tugmasini bosing.
WizardInstalling=O'rnatilmoqda
InstallingLabel=Kuting, [name] o'rnatilmoqda.
StatusCreateDirs=Papkalar yaratilmoqda...
StatusExtractFiles=Fayllar ko'chirilmoqda...
StatusSavingUninstall=O'chirish ma'lumotlari saqlanmoqda...
StatusRunProgram=Xizmatlar ishga tushirilmoqda...
StatusRollback=O'zgarishlar bekor qilinmoqda...
FinishedHeadingLabel=O'rnatish tugadi
FinishedLabelNoIcons=[name] o'rnatildi va ishlayapti. Kompyuter bir necha soniyada admin panelda ko'rinadi.
FinishedLabel=[name] o'rnatildi va ishlayapti. Kompyuter bir necha soniyada admin panelda ko'rinadi.
ClickFinish=Oynani yopish uchun "Tayyor" tugmasini bosing.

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
type
  TIDs = array of Integer;

const
  // Tanlov bosqichlari
  RegionLevel = 0;
  DistrictLevel = 1;
  SchoolLevel = 2;

var
  Upgrade: Boolean;   // agent allaqachon o'rnatilgan va ro'yxatdan o'tgan
  Enrolled: Boolean;  // kompyuter shu ishga tushirishda ro'yxatga olindi
  ServicesFailed: Boolean;  // fayllar ko'chirildi, lekin xizmatlar ishga tushmadi
  ServerURL, EnrollToken: String;
  FixedSchool: Integer;  // /SCHOOLID= (0 - oynada tanlanadi)

  SchoolPage: TWizardPage;
  Combos: array [0..2] of TNewComboBox;
  PlaceIDs: array [0..2] of TIDs;  // ro'yxat qatori -> ID (0-qator - "tanlang" yozuvi)
  Status: TNewStaticText;
  RetryButton: TNewButton;
  FailedLevel: Integer;
  LoadTimer: Longword;
  ProgressPage: TOutputMarqueeProgressWizardPage;

// Token buyruq qatorida emas, muhit o'zgaruvchisida beriladi: jarayonlar ro'yxatida ko'rinmaydi
function SetEnvironmentVariable(Name, Value: String): Boolean;
  external 'SetEnvironmentVariableW@kernel32.dll stdcall';
function SetTimer(Wnd, ID, Elapse, Func: Longword): Longword;
  external 'SetTimer@user32.dll stdcall';
function KillTimer(Wnd, ID: Longword): Boolean;
  external 'KillTimer@user32.dll stdcall';

function InitializeSetup(): Boolean;
begin
  Result := True;
  if not IsAdmin then
  begin
    MsgBox('O''rnatish uchun administrator huquqi kerak.' + #13#10 +
           'Faylni o''ng tugma bilan bosib "Run as administrator" ni tanlang.', mbCriticalError, MB_OK);
    Result := False;
    Exit;
  end;
  Upgrade := FileExists(ExpandConstant('{commonappdata}\SchoolAgent\config.yaml')) and
             FileExists(ExpandConstant('{autopf}\SchoolAgent\guardian.exe'));
  if Upgrade then
  begin
    Log('Agent allaqachon o''rnatilgan - yangilash rejimi (qayta ro''yxatdan o''tkazilmaydi)');
    Exit;
  end;
  ServerURL := ExpandConstant('{param:SERVER|{#ApiUrl}}');
  EnrollToken := ExpandConstant('{param:TOKEN|{#EnrollToken}}');
  FixedSchool := StrToIntDef(ExpandConstant('{param:SCHOOLID|0}'), 0);
  if EnrollToken = '' then
  begin
    Log('Installer tokensiz yig''ilgan va /TOKEN= berilmagan');
    SuppressibleMsgBox('Bu o''rnatish fayli to''liq tayyorlanmagan.' + #13#10 +
           'Administratordan yangi o''rnatish faylini oling.', mbCriticalError, MB_OK, IDOK);
    Result := False;
  end;
end;

// ------------------------------------------------------------ agent.exe bilan ishlash

// Tarmoq bilan agent.exe gaplashadi - ko'rinmas holda. Javobi faylga yoziladi (internal/agent/enroll/wizard.go):
//   OK / "ID<TAB>nomi" qatorlari     yoki     XATO / foydalanuvchiga matn / jurnalga tafsilot
function RunAgent(Params: String; var Lines: TArrayOfString; var ErrorText: String): Boolean;
var
  Exe, ResultFile: String;
  Code: Integer;
begin
  Result := False;
  ErrorText := 'O''rnatish faylining bir qismi ishga tushmadi. Antivirus uni to''sgan bo''lishi mumkin.';
  Exe := ExpandConstant('{tmp}\agent.exe');
  if not FileExists(Exe) then
    ExtractTemporaryFile('agent.exe');
  ResultFile := ExpandConstant('{tmp}\result.txt');
  DeleteFile(ResultFile);

  SetEnvironmentVariable('SCHOOL_AGENT_ENROLL_TOKEN', EnrollToken);
  if not Exec(Exe, Params + ' --server "' + ServerURL + '" --result "' + ResultFile + '"', '',
              SW_HIDE, ewWaitUntilTerminated, Code) then
  begin
    Log('agent.exe ishga tushmadi: ' + SysErrorMessage(Code));
    Exit;
  end;
  if not LoadStringsFromFile(ResultFile, Lines) or (GetArrayLength(Lines) = 0) then
  begin
    Log('agent.exe javob bermadi, kod ' + IntToStr(Code));
    Exit;
  end;
  Result := (Code = 0) and (Lines[0] = 'OK');
  if not Result and (GetArrayLength(Lines) >= 3) then
  begin
    ErrorText := Lines[1];
    Log('agent.exe xatosi: ' + Lines[2]);
  end;
end;

// ------------------------------------------------------------ "Maktabni tanlang" sahifasi

function SelectedID(Level: Integer): Integer;
begin
  Result := 0;
  if Combos[Level].ItemIndex > 0 then
    Result := PlaceIDs[Level][Combos[Level].ItemIndex];
end;

function ChosenSchool(): Integer;
begin
  if FixedSchool <> 0 then
    Result := FixedSchool
  else if SchoolPage <> nil then
    Result := SelectedID(SchoolLevel)
  else
    Result := 0;
end;

procedure UpdateNextButton();
begin
  if WizardForm.CurPageID = SchoolPage.ID then
    WizardForm.NextButton.Enabled := SelectedID(SchoolLevel) <> 0;
end;

procedure ShowStatus(Text: String; CanRetry: Boolean);
begin
  Status.Caption := Text;
  Status.AdjustHeight;
  RetryButton.Visible := CanRetry;
  RetryButton.Top := Status.Top + Status.Height + ScaleY(8);
end;

// Ro'yxatni bitta izohli qatorga tushiradi va o'chirib qo'yadi
procedure ClearCombo(Level: Integer; Hint: String);
begin
  Combos[Level].Items.Clear;
  Combos[Level].Items.Add(Hint);
  Combos[Level].ItemIndex := 0;
  Combos[Level].Enabled := False;
  SetArrayLength(PlaceIDs[Level], 1);
end;

function ChooseHint(Level: Integer): String;
begin
  case Level of
    RegionLevel:   Result := 'Viloyatni tanlang';
    DistrictLevel: Result := 'Tumanni tanlang';
  else
    Result := 'Maktabni tanlang';
  end;
end;

procedure LoadPlaces(Level: Integer); forward;

// Yuqori bosqich o'zgardi: undan pastdagi ro'yxatlar yangilanadi
procedure SelectionChanged(Level: Integer);
begin
  ShowStatus('', False);
  if Level = RegionLevel then
  begin
    ClearCombo(DistrictLevel, 'Avval viloyatni tanlang');
    ClearCombo(SchoolLevel, 'Avval tumanni tanlang');
  end
  else if Level = DistrictLevel then
    ClearCombo(SchoolLevel, 'Avval tumanni tanlang');
  UpdateNextButton;
  if (Level < SchoolLevel) and (SelectedID(Level) <> 0) then
    LoadPlaces(Level + 1);
end;

procedure LoadPlaces(Level: Integer);
var
  Params, ErrorText: String;
  Lines: TArrayOfString;
  I, N, P: Integer;
begin
  Params := 'enroll-list';
  if Level = DistrictLevel then
    Params := Params + ' --region ' + IntToStr(SelectedID(RegionLevel))
  else if Level = SchoolLevel then
    Params := Params + ' --district ' + IntToStr(SelectedID(DistrictLevel));

  ClearCombo(Level, 'Yuklanmoqda...');
  ShowStatus('', False);
  if not RunAgent(Params, Lines, ErrorText) then
  begin
    ClearCombo(Level, 'Ro''yxat yuklanmadi');
    FailedLevel := Level;
    ShowStatus(ErrorText, True);
    Exit;
  end;

  N := GetArrayLength(Lines) - 1;  // 0-qator - "OK"
  if N = 0 then
  begin
    ClearCombo(Level, 'Ro''yxat bo''sh');
    FailedLevel := Level;
    if Level = SchoolLevel then
      ShowStatus('Bu tumanda hali maktab kiritilmagan. Admin panelda maktabni qo''shib, "Qayta urinish" ni bosing.', True)
    else
      ShowStatus('Ro''yxat bo''sh. Admin panelda viloyat va tumanlarni kiritib, "Qayta urinish" ni bosing.', True);
    Exit;
  end;
  ClearCombo(Level, ChooseHint(Level));
  SetArrayLength(PlaceIDs[Level], N + 1);
  for I := 1 to N do
  begin
    P := Pos(#9, Lines[I]);
    PlaceIDs[Level][I] := StrToIntDef(Copy(Lines[I], 1, P - 1), 0);
    Combos[Level].Items.Add(Copy(Lines[I], P + 1, Length(Lines[I])));
  end;
  Combos[Level].ItemIndex := 0;
  Combos[Level].Enabled := True;
  if N = 1 then  // tanlaydigan narsa yo'q
  begin
    Combos[Level].ItemIndex := 1;
    SelectionChanged(Level);
  end
  else if WizardForm.CurPageID = SchoolPage.ID then
    WizardForm.ActiveControl := Combos[Level];
end;

procedure RegionChange(Sender: TObject);
begin
  SelectionChanged(RegionLevel);
end;

procedure DistrictChange(Sender: TObject);
begin
  SelectionChanged(DistrictLevel);
end;

procedure SchoolChange(Sender: TObject);
begin
  SelectionChanged(SchoolLevel);
end;

procedure RetryClick(Sender: TObject);
begin
  LoadPlaces(FailedLevel);
end;

// Oyna ekranga chiqqandan keyin yuklaymiz: internet sekin bo'lsa ham texnik xodim oynani darhol ko'radi
procedure LoadTimerProc(Wnd, Msg, ID, Time: Longword);
begin
  KillTimer(0, LoadTimer);
  LoadTimer := 0;
  LoadPlaces(RegionLevel);
end;

procedure InitializeWizard();
var
  Names: array [0..2] of String;
  I, Top: Integer;
  Caption: TNewStaticText;
begin
  WizardForm.ReadyMemo.ScrollBars := ssNone;
  ProgressPage := CreateOutputMarqueeProgressPage('Kompyuter ro''yxatga olinmoqda',
    'Iltimos, kuting. Bu odatda bir necha soniya oladi.');

  SchoolPage := CreateCustomPage(wpWelcome, 'Maktabni tanlang',
    'Bu kompyuter qaysi maktabga o''rnatilyapti?');
  Names[0] := '1. Viloyat';
  Names[1] := '2. Tuman yoki shahar';
  Names[2] := '3. Maktab';
  Top := 0;
  for I := 0 to 2 do
  begin
    Caption := TNewStaticText.Create(SchoolPage);
    Caption.Parent := SchoolPage.Surface;
    Caption.Top := Top;
    Caption.Caption := Names[I];
    Caption.Font.Style := [fsBold];

    Combos[I] := TNewComboBox.Create(SchoolPage);
    Combos[I].Parent := SchoolPage.Surface;
    Combos[I].Top := Caption.Top + Caption.Height + ScaleY(5);
    Combos[I].Width := SchoolPage.SurfaceWidth;
    Combos[I].Anchors := [akLeft, akTop, akRight];
    Combos[I].Style := csDropDownList;
    Combos[I].DropDownCount := 14;
    Caption.FocusControl := Combos[I];
    Top := Combos[I].Top + Combos[I].Height + ScaleY(16);
  end;
  Combos[RegionLevel].OnChange := @RegionChange;
  Combos[DistrictLevel].OnChange := @DistrictChange;
  Combos[SchoolLevel].OnChange := @SchoolChange;

  Status := TNewStaticText.Create(SchoolPage);
  Status.Parent := SchoolPage.Surface;
  Status.Top := Top;
  Status.AutoSize := False;
  Status.WordWrap := True;
  Status.Width := SchoolPage.SurfaceWidth;
  Status.Anchors := [akLeft, akTop, akRight];

  RetryButton := TNewButton.Create(SchoolPage);
  RetryButton.Parent := SchoolPage.Surface;
  RetryButton.Width := WizardForm.CalculateButtonWidth(['Qayta urinish']);
  RetryButton.Height := WizardForm.NextButton.Height;
  RetryButton.Caption := 'Qayta urinish';
  RetryButton.OnClick := @RetryClick;

  ClearCombo(RegionLevel, 'Yuklanmoqda...');
  ClearCombo(DistrictLevel, 'Avval viloyatni tanlang');
  ClearCombo(SchoolLevel, 'Avval tumanni tanlang');
  ShowStatus('', False);
end;

// Yangilashda, /SCHOOLID= berilganda va jim rejimda tanlov sahifasi kerak emas
function ShouldSkipPage(PageID: Integer): Boolean;
begin
  Result := (PageID = SchoolPage.ID) and (Upgrade or (FixedSchool <> 0) or WizardSilent);
end;

procedure CurPageChanged(CurPageID: Integer);
begin
  if (CurPageID = wpFinished) and ServicesFailed then
  begin
    WizardForm.FinishedHeadingLabel.Caption := 'O''rnatish to''liq tugamadi';
    WizardForm.FinishedLabel.Caption := 'Fayllar ko''chirildi, lekin agent xizmatlari ishga tushmadi.' + #13#10#13#10 +
      'Kompyuterni qayta yoqib, shu o''rnatish faylini yana bir marta ishga tushiring.';
  end;
  if CurPageID <> SchoolPage.ID then Exit;
  UpdateNextButton;
  if (GetArrayLength(PlaceIDs[RegionLevel]) = 1) and (LoadTimer = 0) and not RetryButton.Visible then
    LoadTimer := SetTimer(0, 0, 100, CreateCallback(@LoadTimerProc));
end;

// "O'rnatishga tayyor" sahifasi: nima tanlangani yaqqol ko'rinsin
function UpdateReadyMemo(Space, NewLine, MemoUserInfoInfo, MemoDirInfo, MemoTypeInfo,
  MemoComponentsInfo, MemoGroupInfo, MemoTasksInfo: String): String;
begin
  Result := 'Kompyuter:  ' + GetComputerNameString + NewLine;
  if Upgrade then
    Result := Result + NewLine + 'Agent allaqachon o''rnatilgan, {#AppVersion} versiyaga yangilanadi.' + NewLine +
              'Kompyuterda bundan yangirog''i bo''lsa, o''sha qoladi.' + NewLine +
              'Maktab va ma''lumotlar tarixi o''zgarmaydi.'
  else if FixedSchool <> 0 then
    Result := Result + 'Maktab ID:  ' + IntToStr(FixedSchool)
  else
    Result := Result + 'Viloyat:  ' + Combos[RegionLevel].Text + NewLine +
              'Tuman:  ' + Combos[DistrictLevel].Text + NewLine +
              'Maktab:  ' + Combos[SchoolLevel].Text;
end;

// Kompyuterni maktabga biriktirish. Bo'sh satr - muvaffaqiyatli, aks holda sababi.
function EnrollComputer(): String;
var
  Lines: TArrayOfString;
begin
  Result := '';
  if RunAgent('enroll --school-id ' + IntToStr(ChosenSchool), Lines, Result) then
  begin
    Enrolled := True;
    Result := '';
  end;
end;

// "O'rnatish" bosildi: avval ro'yxatga olamiz. Xato bo'lsa texnik xodim shu yerning o'zida
// qayta urinadi yoki orqaga qaytib boshqa maktab tanlaydi - installerni qayta ochish shart emas.
function NextButtonClick(CurPageID: Integer): Boolean;
var
  ErrorText: String;
begin
  Result := True;
  if CurPageID = SchoolPage.ID then
    Result := WizardSilent or (ChosenSchool <> 0)
  else if (CurPageID = wpReady) and not (Upgrade or Enrolled or WizardSilent) then
  begin
    ProgressPage.SetText('Qurilmalar ro''yxati yig''ilib, serverga yuborilmoqda...', '');
    ProgressPage.Show;
    try
      ErrorText := EnrollComputer;
    finally
      ProgressPage.Hide;
    end;
    if ErrorText <> '' then
    begin
      MsgBox(ErrorText, mbError, MB_OK);
      Result := False;
    end;
  end;
end;

// 1-qadam (fayllar ko'chirilishidan OLDIN).
// Yangilash: xizmatlar va Helper'lar to'xtatiladi (fayllar band bo'lmasin), enroll YO'Q.
// Jim o'rnatish: kompyuter shu yerda ro'yxatga olinadi (oynali rejimda - NextButtonClick'da).
// Muvaffaqiyatsiz bo'lsa - o'rnatish to'xtaydi, tizimda hech narsa qolmaydi.
function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  ResultCode: Integer;
begin
  Result := '';
  if Upgrade then
  begin
    ExtractTemporaryFile('agent.exe');
    if not Exec(ExpandConstant('{tmp}\agent.exe'), 'prepare-upgrade', '', SW_HIDE, ewWaitUntilTerminated, ResultCode)
       or (ResultCode <> 0) then
      Log('prepare-upgrade kodi ' + IntToStr(ResultCode) + ' - fayl band bo''lsa installer qayta urinishni so''raydi');
  end
  else if not Enrolled then
  begin
    if ChosenSchool = 0 then
      Result := 'Jim o''rnatishda maktab ID''si kerak: /SCHOOLID=1205'
    else
      Result := EnrollComputer;
  end;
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
    begin
      ServicesFailed := True;
      Log('guardian install xatosi, kod ' + IntToStr(ResultCode));
      // Jim rejimda (GPO/SCCM) oynani yopadigan odam yo'q: o'rnatish osilib qoladi. U yerda - chiqish kodi.
      if not WizardSilent then
        MsgBox('Xizmatlarni o''rnatishda xato (kod ' + IntToStr(ResultCode) + ').' + #13#10 +
               'Jurnal: C:\ProgramData\SchoolAgent\logs', mbError, MB_OK);
    end;
  end;
end;

// Fayllar ko'chirildi, lekin xizmatlar ishga tushmadi: 0 qaytarsak, GPO/SCCM buni "o'rnatildi" deb hisoblaydi
function GetCustomSetupExitCode(): Integer;
begin
  Result := 0;
  if ServicesFailed then
    Result := 20;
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
    MsgBox('Agent o''chirilmadi. Sababi konsol oynasida "XATO:" qatorida ko''rsatildi' + #13#10 +
           '(ruxsat kodi, uning muddati yoki server bilan aloqa).', mbError, MB_OK);
end;
