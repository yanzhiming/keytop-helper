Unicode true
!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "FileFunc.nsh"
!include "x64.nsh"
!include "StrFunc.nsh"
${UnStrStr}

!define APP_NAME "科拓酒店停车台账助手"
!define APP_KEY "Software\KeytopHelper"
!define UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\KeytopParkingLedger"
Name "${APP_NAME} ${APP_VERSION}"
OutFile "${OUTPUT_FILE}"
InstallDir "$LOCALAPPDATA\Programs\KeytopHelper"
InstallDirRegKey HKCU "${APP_KEY}" "InstallDir"
RequestExecutionLevel user
SetCompressor /SOLID lzma
ShowInstDetails show
ShowUninstDetails show
VIProductVersion "${APP_VERSION_QUAD}"
VIAddVersionKey /LANG=2052 "ProductName" "${APP_NAME}"
VIAddVersionKey /LANG=2052 "FileDescription" "${APP_NAME}安装程序"
VIAddVersionKey /LANG=2052 "FileVersion" "${APP_VERSION}"
VIAddVersionKey /LANG=2052 "LegalCopyright" "Siem <yan@zhiming.xyz>"

Var IsUpdate
Var DataRoot
!define MUI_ABORTWARNING
!define MUI_ICON "../../branding/app.ico"
!define MUI_UNICON "../../branding/app.ico"
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN
!define MUI_FINISHPAGE_RUN_FUNCTION LaunchApp
!define MUI_FINISHPAGE_RUN_TEXT "运行${APP_NAME}"
!define MUI_FINISHPAGE_TEXT "安装完成。配置和台账独立保存在用户数据目录，升级及卸载均保留这些数据。"
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"

Function .onInit
 SetShellVarContext current
 SetRegView 64
 !if "${ARCH}" == "arm64"
  ${IfNot} ${IsNativeARM64}
   MessageBox MB_OK|MB_ICONSTOP "此安装包适用于 Windows ARM64，请下载匹配架构的版本。" /SD IDOK
   SetErrorLevel 2
   Abort
  ${EndIf}
 !else
  ${IfNot} ${RunningX64}
   MessageBox MB_OK|MB_ICONSTOP "此安装包需要 64 位 Windows。" /SD IDOK
   SetErrorLevel 2
   Abort
  ${EndIf}
 !endif
 StrCpy $IsUpdate "0"
 ${GetParameters} $0
 ClearErrors
 ${GetOptions} $0 "/KEYTOP-UPDATE" $1
 ${IfNot} ${Errors}
  StrCpy $IsUpdate "1"
 ${EndIf}
 ReadRegStr $DataRoot HKCU "${APP_KEY}" "DataDir"
 ${If} $DataRoot == ""
  StrCpy $DataRoot "$APPDATA\ParkingLedger"
 ${EndIf}
 ${If} $IsUpdate == "1"
  ReadEnvStr $0 "KEYTOP_UPDATE_ROOT"
  ${If} $0 != ""
   StrCpy $DataRoot $0
  ${EndIf}
  ; Wait for the exact updater parent to finish saving, including --no-ui mode.
  ReadEnvStr $0 "KEYTOP_UPDATE_PARENT"
  ${If} $0 != ""
   System::Call 'kernel32::OpenProcess(i 0x100000, i 0, i r0) p.r1'
   ${If} $1 != 0
    System::Call 'kernel32::WaitForSingleObject(p r1, i 150000) i.r2'
    System::Call 'kernel32::CloseHandle(p r1)'
    ${If} $2 != 0
     SetErrorLevel 2
     Abort
    ${EndIf}
   ${EndIf}
  ${EndIf}
 ${EndIf}
 wait_for_window:
 FindWindow $0 "ParkingLedgerControlWindow"
 ${If} $0 != 0
  MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "请先在程序控制窗口中点击“退出”，等待登记保存完成，再点击“重试”。安装程序不会强制终止登记。" /SD IDCANCEL IDRETRY wait_for_window
  SetErrorLevel 2
  Abort
 ${EndIf}
FunctionEnd

Section "应用程序（必须）" SEC_MAIN
 SectionIn RO
 SetOutPath "$INSTDIR"
 SetOverwrite on
 File "${SOURCE_DIR}/parking-ledger.exe"
 File "${SOURCE_DIR}/THIRD-PARTY-NOTICES.txt"
 File "${SOURCE_DIR}/NSIS-LICENSE.txt"
 File "${SOURCE_DIR}/使用说明.md"
 FileOpen $0 "$INSTDIR\.keytop-install" w
 FileWrite $0 "KeytopHelper installer v1$\r$\n${ARCH}$\r$\n"
 FileClose $0
 WriteUninstaller "$INSTDIR\uninstall.exe"
 CreateDirectory "$SMPROGRAMS\${APP_NAME}"
 CreateShortCut "$SMPROGRAMS\${APP_NAME}\${APP_NAME}.lnk" "$INSTDIR\parking-ledger.exe" '--data-dir "$DataRoot"'
 CreateShortCut "$SMPROGRAMS\${APP_NAME}\卸载.lnk" "$INSTDIR\uninstall.exe"
 WriteRegStr HKCU "${APP_KEY}" "InstallDir" "$INSTDIR"
 WriteRegStr HKCU "${APP_KEY}" "DataDir" "$DataRoot"
 WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayName" "${APP_NAME}"
 WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayVersion" "${APP_VERSION}"
 WriteRegStr HKCU "${UNINSTALL_KEY}" "Publisher" "Siem"
 WriteRegStr HKCU "${UNINSTALL_KEY}" "InstallLocation" "$INSTDIR"
 WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayIcon" "$INSTDIR\parking-ledger.exe"
 WriteRegStr HKCU "${UNINSTALL_KEY}" "UninstallString" '$\"$INSTDIR\uninstall.exe$\"'
 WriteRegStr HKCU "${UNINSTALL_KEY}" "QuietUninstallString" '$\"$INSTDIR\uninstall.exe$\" /S'
 WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoModify" 1
 WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoRepair" 1
SectionEnd
Section "桌面快捷方式" SEC_DESKTOP
 CreateShortCut "$DESKTOP\${APP_NAME}.lnk" "$INSTDIR\parking-ledger.exe" '--data-dir "$DataRoot"'
SectionEnd
Function LaunchApp
 Exec '"$INSTDIR\parking-ledger.exe" --data-dir "$DataRoot"'
FunctionEnd
Function .onInstSuccess
 ${If} $IsUpdate == "1"
  Exec '"$INSTDIR\parking-ledger.exe" --data-dir "$DataRoot" --no-browser --start-minimized'
 ${EndIf}
FunctionEnd

Function un.onInit
 SetShellVarContext current
 SetRegView 64
 FindWindow $0 "ParkingLedgerControlWindow"
 ${If} $0 != 0
  MessageBox MB_OK|MB_ICONEXCLAMATION "请先退出程序后再卸载，确保正在处理的登记已保存。" /SD IDOK
  SetErrorLevel 2
  Abort
 ${EndIf}
FunctionEnd
Section "Uninstall"
 ReadRegStr $0 HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "ParkingLedger"
 ${UnStrStr} $1 $0 "$INSTDIR\parking-ledger.exe"
 ${If} $1 != ""
  DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "ParkingLedger"
 ${EndIf}
 Delete "$DESKTOP\${APP_NAME}.lnk"
 Delete "$SMPROGRAMS\${APP_NAME}\${APP_NAME}.lnk"
 Delete "$SMPROGRAMS\${APP_NAME}\卸载.lnk"
 RMDir "$SMPROGRAMS\${APP_NAME}"
 Delete "$INSTDIR\parking-ledger.exe"
 Delete "$INSTDIR\THIRD-PARTY-NOTICES.txt"
 Delete "$INSTDIR\NSIS-LICENSE.txt"
 Delete "$INSTDIR\使用说明.md"
 Delete "$INSTDIR\.keytop-install"
 Delete "$INSTDIR\uninstall.exe"
 RMDir "$INSTDIR"
 DeleteRegKey HKCU "${UNINSTALL_KEY}"
 DeleteRegKey HKCU "${APP_KEY}"
 ; Deliberately do not touch DataRoot, APPDATA, settings, SQLite or backups.
SectionEnd
