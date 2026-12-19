; AgeDesk per-user installer (D-062). Standalone: it does not use Wails' NSIS template
; (that one defaults to admin + HKLM). Build with makensis, see docs/WINDOWS.md:
;   makensis -DVERSION=0.1.0 -DGUI_EXE=<agedesk.exe> -DCLI_EXE=<agedesk-cli.exe> \
;            -DLICENSE_FILE=<LICENSE> -DOUTFILE=<out.exe> build/windows/installer/project.nsi
; No admin rights: everything goes under %LOCALAPPDATA% and HKCU. Never touches %AppData%\AgeDesk (keys, settings).
Unicode true
RequestExecutionLevel user
ManifestDPIAware true
SetCompressor /SOLID lzma

!ifndef VERSION
  !define VERSION "0.1.0"
!endif
!ifndef OUTFILE
  !define OUTFILE "..\..\bin\agedesk-amd64-installer.exe"
!endif
!ifndef GUI_EXE
  !define GUI_EXE "..\..\bin\agedesk.exe"
!endif
!ifndef CLI_EXE
  !define CLI_EXE "..\..\bin\agedesk-cli.exe"
!endif
!ifndef LICENSE_FILE
  !define LICENSE_FILE "..\..\..\LICENSE"
!endif

!define APP "AgeDesk"
!define UNINST_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\${APP}"
!define PROGID "AgeDesk.age"
!define WV2_GUID "{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"

VIProductVersion "${VERSION}.0"
VIFileVersion    "${VERSION}.0"
VIAddVersionKey "ProductName"     "${APP}"
VIAddVersionKey "FileDescription" "${APP} installer"
VIAddVersionKey "ProductVersion"  "${VERSION}"
VIAddVersionKey "FileVersion"     "${VERSION}"
VIAddVersionKey "LegalCopyright"  "BSD-3-Clause"

!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "x64.nsh"
!include "WinVer.nsh"

Name "${APP}"
OutFile "${OUTFILE}"
InstallDir "$LOCALAPPDATA\Programs\${APP}"
InstallDirRegKey HKCU "Software\${APP}" "InstallDir"
ShowInstDetails show

!define MUI_ICON "..\icon.ico"
!define MUI_UNICON "..\icon.ico"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\agedesk.exe"
!define MUI_FINISHPAGE_RUN_TEXT "Start ${APP}"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE "${LICENSE_FILE}"
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

Function .onInit
  ${IfNot} ${AtLeastWin10}
  ${OrIfNot} ${IsNativeAMD64}
    MessageBox MB_OK|MB_ICONSTOP "${APP} needs 64-bit Windows 10 or later."
    SetErrorLevel 64
    Abort
  ${EndIf}
FunctionEnd

Section "Install"
  SetShellVarContext current
  SetOutPath "$INSTDIR"
  File "/oname=agedesk.exe" "${GUI_EXE}"
  File "/oname=agedesk-cli.exe" "${CLI_EXE}"
  File "/oname=LICENSE.txt" "${LICENSE_FILE}"

  CreateShortcut "$SMPROGRAMS\${APP}.lnk" "$INSTDIR\agedesk.exe"

  ; .age association. OpenWithProgids keeps the user's own default if they chose one;
  ; the default value is only claimed when nobody has one.
  WriteRegStr HKCU "Software\Classes\${PROGID}" "" "age encrypted file"
  WriteRegStr HKCU "Software\Classes\${PROGID}\DefaultIcon" "" "$INSTDIR\agedesk.exe,0"
  WriteRegStr HKCU "Software\Classes\${PROGID}\shell" "" "open"
  WriteRegStr HKCU "Software\Classes\${PROGID}\shell\open" "" "Decrypt with ${APP}"
  WriteRegStr HKCU "Software\Classes\${PROGID}\shell\open\command" "" '"$INSTDIR\agedesk.exe" "%1"'
  WriteRegStr HKCU "Software\Classes\.age\OpenWithProgids" "${PROGID}" ""
  ReadRegStr $0 HKCU "Software\Classes\.age" ""
  ${If} $0 == ""
    WriteRegStr HKCU "Software\Classes\.age" "" "${PROGID}"
  ${EndIf}
  WriteRegStr HKCU "Software\Classes\.age" "Content Type" "application/x-age"

  ; Explorer context menus: all files, folders; Decrypt only on .age.
  ; Several selected files start one process each; single-instance forwarding (app:open-paths) merges them.
  WriteRegStr HKCU "Software\Classes\*\shell\AgeDesk.Encrypt" "" "Encrypt with ${APP}"
  WriteRegStr HKCU "Software\Classes\*\shell\AgeDesk.Encrypt" "Icon" "$INSTDIR\agedesk.exe,0"
  WriteRegStr HKCU "Software\Classes\*\shell\AgeDesk.Encrypt\command" "" '"$INSTDIR\agedesk.exe" --encrypt "%1"'
  WriteRegStr HKCU "Software\Classes\Directory\shell\AgeDesk.Encrypt" "" "Encrypt with ${APP}"
  WriteRegStr HKCU "Software\Classes\Directory\shell\AgeDesk.Encrypt" "Icon" "$INSTDIR\agedesk.exe,0"
  WriteRegStr HKCU "Software\Classes\Directory\shell\AgeDesk.Encrypt\command" "" '"$INSTDIR\agedesk.exe" --encrypt "%1"'
  WriteRegStr HKCU "Software\Classes\SystemFileAssociations\.age\shell\AgeDesk.Decrypt" "" "Decrypt with ${APP}"
  WriteRegStr HKCU "Software\Classes\SystemFileAssociations\.age\shell\AgeDesk.Decrypt" "Icon" "$INSTDIR\agedesk.exe,0"
  WriteRegStr HKCU "Software\Classes\SystemFileAssociations\.age\shell\AgeDesk.Decrypt\command" "" '"$INSTDIR\agedesk.exe" --decrypt "%1"'

  WriteRegStr HKCU "Software\${APP}" "InstallDir" "$INSTDIR"
  WriteUninstaller "$INSTDIR\uninstall.exe"
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayName" "${APP}"
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINST_KEY}" "Publisher" "${APP}"
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayIcon" "$INSTDIR\agedesk.exe"
  WriteRegStr HKCU "${UNINST_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINST_KEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKCU "${UNINST_KEY}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNINST_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINST_KEY}" "NoRepair" 1
  System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)'

  ; WebView2: not bundled (the evergreen bootstrapper has no stable checksum to pin, D-062).
  ; Windows 11 and current Windows 10 have it. If missing, say so with the fix.
  ReadRegStr $0 HKLM "SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\${WV2_GUID}" "pv"
  ${If} $0 == ""
    ReadRegStr $0 HKCU "Software\Microsoft\EdgeUpdate\Clients\${WV2_GUID}" "pv"
  ${EndIf}
  ${If} $0 == ""
    DetailPrint "WebView2 Runtime not found."
    MessageBox MB_OK|MB_ICONINFORMATION "${APP} needs the Microsoft Edge WebView2 Runtime, which was not found.$\r$\n$\r$\nInstall it from https://developer.microsoft.com/microsoft-edge/webview2/ (the 'Evergreen Standalone Installer' works offline), then start ${APP}." /SD IDOK
  ${EndIf}
SectionEnd

Section "Uninstall"
  SetShellVarContext current
  ; Registry: only what Install wrote.
  DeleteRegKey HKCU "Software\Classes\*\shell\AgeDesk.Encrypt"
  DeleteRegKey HKCU "Software\Classes\Directory\shell\AgeDesk.Encrypt"
  DeleteRegKey HKCU "Software\Classes\SystemFileAssociations\.age\shell\AgeDesk.Decrypt"
  DeleteRegKey HKCU "Software\Classes\${PROGID}"
  DeleteRegValue HKCU "Software\Classes\.age\OpenWithProgids" "${PROGID}"
  ReadRegStr $0 HKCU "Software\Classes\.age" ""
  ${If} $0 == "${PROGID}"
    DeleteRegValue HKCU "Software\Classes\.age" ""
  ${EndIf}
  DeleteRegKey HKCU "${UNINST_KEY}"
  DeleteRegKey HKCU "Software\${APP}"
  Delete "$SMPROGRAMS\${APP}.lnk"
  RMDir /r "$APPDATA\agedesk.exe" ; WebView2 cache only, not %AppData%\AgeDesk
  RMDir /r "$INSTDIR"
  System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)'

  ; User data (keys, settings, history) stays. Offer to show it.
  IfFileExists "$APPDATA\${APP}\*.*" 0 done
  DetailPrint "Kept your keys and settings in $APPDATA\${APP}"
  MessageBox MB_YESNO|MB_ICONINFORMATION "${APP} was removed. Your keys and settings were NOT deleted:$\r$\n$APPDATA\${APP}$\r$\n$\r$\nBack them up before deleting that folder, you cannot decrypt files without your keys.$\r$\n$\r$\nOpen the folder now?" /SD IDNO IDNO done
  ExecShell "open" "$APPDATA\${APP}"
  done:
SectionEnd
