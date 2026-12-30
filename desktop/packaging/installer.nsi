Unicode true
!include "LogicLib.nsh"
!include "Win\COM.nsh"
Target amd64-unicode
RequestExecutionLevel user
SetCompressor /FINAL zlib
Name "BLACK CODEX DIALOG 0.8"
OutFile "${OUTPUT}"
!define ROOT "$LOCALAPPDATA\Programs\BLACK CODEX DIALOG\0.8"
!define ARP "Software\Microsoft\Windows\CurrentVersion\Uninstall\BlackCodexDialogBeta08"
!define OWNER "BLACKCODEX.DIALOG.Beta08"
!define DIALOG_URI_CMD '"$INSTDIR\BlackCodexDialog.exe" --dialog-open -- "%1"'
!define LINK "$SMPROGRAMS\BLACK CODEX DIALOG 0.8.lnk"
InstallDir "${ROOT}"
Icon "${ICON_FILE}"
UninstallIcon "${ICON_FILE}"
VIProductVersion "0.8.0.1"
VIAddVersionKey /LANG=1033 "ProductName" "BLACK CODEX DIALOG 0.8"
VIAddVersionKey /LANG=1033 "FileDescription" "BLACK CODEX DIALOG 0.8 per-user installer"
VIAddVersionKey /LANG=1033 "CompanyName" "BLACK CODEX"
VIAddVersionKey /LANG=1033 "FileVersion" "0.8.0.1"
VIAddVersionKey /LANG=1033 "ProductVersion" "0.8.0.1"
VIAddVersionKey /LANG=1033 "LegalCopyright" "BLACK CODEX"
Page instfiles
UninstPage uninstConfirm
UninstPage instfiles

!macro common
SetShellVarContext current
SetRegView 64
StrCpy $INSTDIR "${ROOT}"
!macroend

!macro NoJunction target bad
System::Call 'kernel32::GetFileAttributesW(w "${target}") i.r0 ?e'
Pop $1
${If} $0 != -1
 IntOp $0 $0 & 0x400
 ${If} $0 != 0
  Goto ${bad}
 ${EndIf}
${ElseIf} $1 != 2
${AndIf} $1 != 3
 Goto ${bad}
${EndIf}
!macroend

!macro MustNotExist target bad
System::Call 'kernel32::GetFileAttributesW(w "${target}") i.r0 ?e'
Pop $1
${If} $0 != -1
 Goto ${bad}
${ElseIf} $1 != 2
${AndIf} $1 != 3
 Goto ${bad}
${EndIf}
!macroend

; open existing keys read-only, treating access errors as conflicts rather than absence
!macro CheckKey root key occupied denied
System::Call 'advapi32::RegOpenKeyExW(p ${root}, w "${key}", i 0, i 0x20119, *p .r3) i.r2'
${If} $2 == 0
 System::Call 'advapi32::RegCloseKey(p r3)'
 Goto ${occupied}
${ElseIf} $2 != 2
 Goto ${denied}
${EndIf}
!macroend

!macro WriteScheme key
WriteRegStr HKCU "Software\Classes\${key}" "DialogOwner" "${OWNER}"
WriteRegStr HKCU "Software\Classes\${key}" "" "URL:BLACK CODEX DIALOG 0.8"
WriteRegStr HKCU "Software\Classes\${key}" "URL Protocol" ""
WriteRegStr HKCU "Software\Classes\${key}\shell\open\command" "" '${DIALOG_URI_CMD}'
!macroend

!macro ClearScheme key
ReadRegStr $0 HKCU "Software\Classes\${key}" "DialogOwner"
ReadRegStr $1 HKCU "Software\Classes\${key}\shell\open\command" ""
${If} $0 == "${OWNER}"
${AndIf} $1 == '${DIALOG_URI_CMD}'
 DeleteRegValue HKCU "Software\Classes\${key}\shell\open\command" ""
 DeleteRegKey /ifempty HKCU "Software\Classes\${key}\shell\open\command"
 DeleteRegKey /ifempty HKCU "Software\Classes\${key}\shell\open"
 DeleteRegKey /ifempty HKCU "Software\Classes\${key}\shell"
 DeleteRegValue HKCU "Software\Classes\${key}" "DialogOwner"
 DeleteRegValue HKCU "Software\Classes\${key}" "URL Protocol"
 DeleteRegValue HKCU "Software\Classes\${key}" ""
 DeleteRegKey /ifempty HKCU "Software\Classes\${key}"
${EndIf}
!macroend

!macro DeleteOwnedShortcut
StrCpy $3 0
StrCpy $4 0
!insertmacro ComHlpr_CreateInProcInstance ${CLSID_ShellLink} ${IID_IShellLink} r3 ""
${If} $3 P<> 0
 ${IUnknown::QueryInterface} $3 '("${IID_IPersistFile}",.r4)'
 ${If} $4 P<> 0
  ${IPersistFile::Load} $4 '("${LINK}",0).r5'
  ${If} $5 = 0
   ${IShellLink::GetPath} $3 '(.r6,${NSIS_MAX_STRLEN},0,4).r5'
   ${If} $5 = 0
   ${AndIf} $6 == "$INSTDIR\BlackCodexDialog.exe"
    ${IShellLink::GetArguments} $3 '(.r6,${NSIS_MAX_STRLEN}).r5'
    ${If} $5 = 0
    ${AndIf} $6 == ""
     Delete "${LINK}"
    ${EndIf}
   ${EndIf}
  ${EndIf}
  ${IUnknown::Release} $4 ""
 ${EndIf}
 ${IUnknown::Release} $3 ""
${EndIf}
!macroend

Section
!insertmacro common
!insertmacro NoJunction "$LOCALAPPDATA\Programs" conflict
!insertmacro NoJunction "$LOCALAPPDATA\Programs\BLACK CODEX DIALOG" conflict
!insertmacro MustNotExist "$INSTDIR" conflict
!insertmacro MustNotExist "$INSTDIR.stage" conflict
!insertmacro MustNotExist "${LINK}" conflict
!insertmacro CheckKey -2147483647 "${ARP}" conflict conflict
!insertmacro CheckKey -2147483648 "blackcodex-dialog-08" conflict conflict
ClearErrors
SetOutPath "$INSTDIR.stage"
IfErrors fail
File /r "${PAYLOAD}/*"
IfErrors fail
WriteUninstaller "$INSTDIR.stage\Uninstall.exe"
IfErrors fail
SetOutPath "$TEMP"
Rename "$INSTDIR.stage" "$INSTDIR"
IfErrors fail
ClearErrors
CreateShortcut "${LINK}" "$INSTDIR\BlackCodexDialog.exe"
IfErrors register_fail
WriteRegStr HKCU "${ARP}" "DisplayName" "BLACK CODEX DIALOG 0.8"
WriteRegStr HKCU "${ARP}" "DisplayVersion" "0.8.0.1"
WriteRegStr HKCU "${ARP}" "Publisher" "BLACK CODEX"
WriteRegStr HKCU "${ARP}" "DisplayIcon" "$INSTDIR\BlackCodexDialog.exe"
WriteRegStr HKCU "${ARP}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
IfErrors register_fail
!insertmacro WriteScheme "blackcodex-dialog-08"
IfErrors register_fail
; Old web releases invoke this canonical alias: leave existing handlers as-is.
!insertmacro CheckKey -2147483648 "blackcodex-dialog" done done
!insertmacro CheckKey -2147483647 "Software\Microsoft\Windows\Shell\Associations\UrlAssociations\blackcodex-dialog\UserChoice" done done
!insertmacro WriteScheme "blackcodex-dialog"
IfErrors register_fail
Goto done
conflict:
MessageBox MB_ICONSTOP "Установка остановлена: место установки 0.8 или запись 0.8 уже заняты. Существующий клиент и данные не изменены."
Abort
fail:
MessageBox MB_ICONSTOP "Файлы 0.8 не установлены. Старый клиент и профиль не изменялись. Проверьте свободное место и доступность отдельного каталога 0.8."
Abort
register_fail:
MessageBox MB_ICONSTOP "Не удалось закончить регистрацию 0.8 для текущего пользователя. Файлы 0.8 оставлены в отдельной папке. Старый клиент не удалён."
Abort
done:
SectionEnd

Section "Uninstall"
!insertmacro common
SetOutPath "$TEMP"
!insertmacro NoJunction "$LOCALAPPDATA\Programs" nochange
!insertmacro NoJunction "$LOCALAPPDATA\Programs\BLACK CODEX DIALOG" nochange
!insertmacro NoJunction "$INSTDIR" nochange
!include "${UNDIRS}"
ReadRegStr $0 HKCU "${ARP}" "UninstallString"
StrCmp $0 '"$INSTDIR\Uninstall.exe"' 0 nochange
ReadRegStr $0 HKCU "${ARP}" "DisplayVersion"
StrCmp $0 "0.8.0.1" 0 nochange
GetDLLVersion "$INSTDIR\BlackCodexDialog.exe" $0 $1
StrCmp $0 8 0 nochange
StrCmp $1 1 0 nochange
System::Call 'kernel32::CreateFileW(w "$INSTDIR\BlackCodexDialog.exe", i 0x40000000, i 0, p 0, i 3, i 0x80, p 0) p.r2'
StrCmp $2 -1 locked 0
System::Call 'kernel32::CloseHandle(p r2)'
!insertmacro ClearScheme "blackcodex-dialog-08"
!insertmacro ClearScheme "blackcodex-dialog"
!insertmacro DeleteOwnedShortcut
ReadRegStr $0 HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "${OWNER}"
${If} $0 == '"$INSTDIR\BlackCodexDialog.exe" --in-tray'
 DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "${OWNER}"
${EndIf}
DeleteRegValue HKCU "${ARP}" "DisplayName"
DeleteRegValue HKCU "${ARP}" "DisplayVersion"
DeleteRegValue HKCU "${ARP}" "Publisher"
DeleteRegValue HKCU "${ARP}" "DisplayIcon"
DeleteRegValue HKCU "${ARP}" "UninstallString"
DeleteRegKey /ifempty HKCU "${ARP}"
; Remove only exact build-owned paths; never recurse, never remove AppData profile.
!include "${UNFILES}"
Delete "$INSTDIR\Uninstall.exe"
RMDir "$INSTDIR"
Goto un_done
locked:
MessageBox MB_ICONSTOP "Сначала полностью выйдите из DIALOG 0.8 через трей."
Abort
nochange:
MessageBox MB_ICONSTOP "Не удалось подтвердить принадлежность или безопасный путь 0.8. Ничего не удалено."
Abort
un_done:
SectionEnd
