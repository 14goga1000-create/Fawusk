; Fawusk Beta 6 - Windows installer (NSIS 3 / Modern UI 2)
; Per-user installation (no administrator rights), Russian + English UI.
; The file is stored as UTF-8 with BOM: NSIS needs the BOM for Unicode strings.
; Build from the repository root (or installer/windows):
;   makensis.exe /DEXE_PATH=<abs exe> /DOUT_PATH=<abs setup.exe> installer\windows\fawusk.nsi

Unicode true
ManifestDPIAware true

!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "FileFunc.nsh"

!ifndef VERSION
  !define VERSION "4.1.0"
!endif
!ifndef VERSION_FULL
  !define VERSION_FULL "beta 6"
!endif
!ifndef EXE_PATH
  !define EXE_PATH "..\..\dist\Fawusk-beta6.exe"
!endif
!ifndef OUT_PATH
  !define OUT_PATH "..\..\dist\Fawusk-beta6-setup.exe"
!endif
!ifndef LICENSE_FILE
  !define LICENSE_FILE "..\..\LICENSE"
!endif

!define APP_NAME "Fawusk"
!define APP_EXE "Fawusk.exe"
!define APP_PUBLISHER "Fawusk"
!define APP_URL "https://github.com/14goga1000-create/Fawusk"
!define APP_COPYRIGHT "MIT License · Fawusk Contributors"
!define UNINST_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\Fawusk"
!define APP_PATHS_KEY "Software\Microsoft\Windows\CurrentVersion\App Paths\Fawusk.exe"
!define PROGID_KEY "Software\Classes\Fawusk.FAW"
!define OPENWITH_KEY "Software\Classes\.faw\OpenWithProgids"

VIProductVersion "${VERSION}.0"
VIAddVersionKey /LANG=1033 "ProductName" "Fawusk"
VIAddVersionKey /LANG=1033 "FileDescription" "Fawusk ${VERSION_FULL} setup"
VIAddVersionKey /LANG=1033 "FileVersion" "${VERSION}.0"
VIAddVersionKey /LANG=1033 "ProductVersion" "${VERSION_FULL}"
VIAddVersionKey /LANG=1033 "CompanyName" "${APP_PUBLISHER}"
VIAddVersionKey /LANG=1033 "LegalCopyright" "${APP_COPYRIGHT}"
VIAddVersionKey /LANG=1049 "ProductName" "Fawusk"
VIAddVersionKey /LANG=1049 "FileDescription" "Установщик Fawusk ${VERSION_FULL}"
VIAddVersionKey /LANG=1049 "FileVersion" "${VERSION}.0"
VIAddVersionKey /LANG=1049 "ProductVersion" "${VERSION_FULL}"
VIAddVersionKey /LANG=1049 "CompanyName" "${APP_PUBLISHER}"
VIAddVersionKey /LANG=1049 "LegalCopyright" "${APP_COPYRIGHT}"

Name "Fawusk ${VERSION_FULL}"
Caption "$(CaptionText)"
BrandingText "Fawusk ${VERSION_FULL} · Windows · Linux"
OutFile "${OUT_PATH}"
InstallDir "$LOCALAPPDATA\Programs\Fawusk"
InstallDirRegKey HKCU "${UNINST_KEY}" "InstallLocation"
RequestExecutionLevel user
SetCompressor /SOLID lzma
SetOverwrite on
ShowInstDetails nevershow
ShowUnInstDetails nevershow

!define MUI_ICON "fawusk.ico"
!define MUI_UNICON "fawusk.ico"
!define MUI_ABORTWARNING
!define MUI_HEADERIMAGE
!define MUI_HEADERIMAGE_BITMAP "header.bmp"
!define MUI_HEADERIMAGE_RIGHT
!define MUI_WELCOMEFINISHPAGE_BITMAP "welcome.bmp"
!define MUI_UNWELCOMEFINISHPAGE_BITMAP "welcome.bmp"
!define MUI_COMPONENTSPAGE_SMALLDESC
!define MUI_PAGE_HEADER_TEXT "$(HdrInstall)"
!define MUI_PAGE_HEADER_SUBTEXT "$(HdrInstallSub)"
!define MUI_LICENSEPAGE_TEXT_TOP "$(LicTop)"
!define MUI_LICENSEPAGE_TEXT_BOTTOM "$(LicBottom)"
!define MUI_LICENSEPAGE_BUTTON "$(LicNext)"
!define MUI_DIRECTORYPAGE_TEXT_TOP "$(DirTop)"
!define MUI_DIRECTORYPAGE_TEXT "$(DirText)"
!define MUI_INSTFILESPAGE_PROGRESSBAR colored
!define MUI_INSTFILESPAGE_FINISHHEADER_TEXT "$(DoneHead)"
!define MUI_INSTFILESPAGE_FINISHHEADER_SUBTEXT "$(DoneSub)"
!define MUI_FINISHPAGE_RUN "$INSTDIR\${APP_EXE}"
!define MUI_FINISHPAGE_RUN_TEXT "$(FinRun)"
!define MUI_FINISHPAGE_LINK "$(FinLink)"
!define MUI_FINISHPAGE_LINK_LOCATION "${APP_URL}"
!define MUI_FINISHPAGE_TITLE "$(FinTitle)"
!define MUI_FINISHPAGE_TEXT "$(FinText)"
!define MUI_WELCOMEPAGE_TITLE "$(WelTitle)"
!define MUI_WELCOMEPAGE_TEXT "$(WelText)"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE "${LICENSE_FILE}"
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!define MUI_UNCONFIRMPAGE_TEXT_TOP "$(UnTitle)"
!define MUI_UNCONFIRMPAGE_TEXT_LOCATION "$(UnText)"
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "Russian"
!insertmacro MUI_LANGUAGE "English"

; ---------- Russian ----------
LangString CaptionText ${LANG_RUSSIAN} "Установка Fawusk ${VERSION_FULL}"
LangString WelTitle ${LANG_RUSSIAN} "Установка Fawusk ${VERSION_FULL}"
LangString WelText ${LANG_RUSSIAN} "Fawusk — лёгкий архиватор для Windows и Linux: собственные FAW и ZIP, чтение RAR, 7z, ISO, TAR, GZ, BZ2, XZ и ZST, избирательная распаковка и статическое сканирование CustomAV.$\r$\n$\r$\nНовое в Beta 6: Engine 4.1.0 с расширенными классами и ускорением, встроенное обновление — Fawusk сам скачивает установщик, проверяет SHA-256, закрывается и устанавливает новую версию; отдельный лёгкий консольный CLI только для FAW 5 и ZIP в быстром режиме.$\r$\n$\r$\nFAW 5: восстановление, многотомные архивы .faw.001…, редактор в браузере, обновление, конвертация и лимиты. FAW 4 и предыдущие версии остаются совместимыми; внешние архиваторы и облачные сервисы не требуются.$\r$\n$\r$\nCustomAV выполняет ограниченный статический анализ и не заменяет полноценный антивирус. Beta-версия: храните резервные копии важных данных."
LangString LicTop ${LANG_RUSSIAN} "Лицензионное соглашение (MIT)"
LangString LicBottom ${LANG_RUSSIAN} "Fawusk распространяется по лицензии MIT: гарантии и ответственность ограничены, исходный код открыт."
LangString LicNext ${LANG_RUSSIAN} "Принимаю"
LangString HdrInstall ${LANG_RUSSIAN} "Установка Fawusk"
LangString HdrInstallSub ${LANG_RUSSIAN} "Архиватор с CustomAV · ${VERSION_FULL}"
LangString DirTop ${LANG_RUSSIAN} "Выберите папку для установки Fawusk."
LangString DirText ${LANG_RUSSIAN} "Fawusk будет установлен в указанную папку. Ярлыки и запись об удалении будут созданы для текущего пользователя."
LangString SecMainTitle ${LANG_RUSSIAN} "Fawusk (обязательно)"
LangString SecMainDesc ${LANG_RUSSIAN} "Программа Fawusk, ярлык в меню «Пуск», средство удаления и запись в «Приложениях»."
LangString SecDesktopTitle ${LANG_RUSSIAN} "Ярлык на рабочем столе"
LangString SecDesktopDesc ${LANG_RUSSIAN} "Создать ярлык Fawusk на рабочем столе."
LangString SecAssocTitle ${LANG_RUSSIAN} "Интеграция с Проводником"
LangString SecAssocDesc ${LANG_RUSSIAN} "Добавить Fawusk в список «Открыть с помощью» для архивов .faw (приложение по умолчанию не меняется)."
LangString DoneHead ${LANG_RUSSIAN} "Установка завершена"
LangString DoneSub ${LANG_RUSSIAN} "Fawusk ${VERSION_FULL} установлен."
LangString FinRun ${LANG_RUSSIAN} "Запустить Fawusk"
LangString FinLink ${LANG_RUSSIAN} "Исходный код и релизы на GitHub"
LangString FinTitle ${LANG_RUSSIAN} "Fawusk установлен"
LangString FinText ${LANG_RUSSIAN} "Fawusk ${VERSION_FULL} готов к работе.$\r$\n$\r$\nУстановлены: программа Fawusk, ярлык в меню «Пуск» и средство удаления. Дополнительно можно было добавить ярлык на рабочем столе и пункт «Открыть с помощью» для .faw.$\r$\n$\r$\nBeta-версия: храните резервные копии важных файлов. EXE не подписан — сверяйте SHA-256 с SHA256SUMS.txt из релиза."
LangString UninstallShortcut ${LANG_RUSSIAN} "Удалить Fawusk.lnk"
LangString UnTitle ${LANG_RUSSIAN} "Удаление Fawusk"
LangString UnText ${LANG_RUSSIAN} "Удалить Fawusk ${VERSION_FULL} из папки:"
LangString AppRunning ${LANG_RUSSIAN} "Fawusk сейчас запущен. Закройте окно Fawusk и нажмите «Повторить»."
LangString AlreadyInst ${LANG_RUSSIAN} "Найдена установленная версия Fawusk. Она будет обновлена до ${VERSION_FULL}."

; ---------- English ----------
LangString CaptionText ${LANG_ENGLISH} "Install Fawusk ${VERSION_FULL}"
LangString WelTitle ${LANG_ENGLISH} "Install Fawusk ${VERSION_FULL}"
LangString WelText ${LANG_ENGLISH} "Fawusk is a lightweight archiver for Windows and Linux with native FAW and ZIP, RAR, 7z, ISO, TAR, GZ, BZ2, XZ and ZST readers, selective extraction and static CustomAV scanning.$\r$\n$\r$\nNew in Beta 6: Engine 4.1.0 with expanded APIs and faster hot paths, and in-app updates — Fawusk downloads the installer, verifies SHA-256, closes itself and installs the new version; a separate lightweight console CLI supports only FAW 5 and ZIP in fast mode.$\r$\n$\r$\nFAW 5 adds recovery, multi-volume .faw.001… archives, a browser editor, update, convert and limits. FAW 4 and older versions stay compatible; no external archivers or cloud services are required.$\r$\n$\r$\nCustomAV performs limited static analysis and does not replace a full antivirus. Beta: keep backups of important data."
LangString LicTop ${LANG_ENGLISH} "License agreement (MIT)"
LangString LicBottom ${LANG_ENGLISH} "Fawusk is distributed under the MIT License: warranties and liability are limited, the source code is open."
LangString LicNext ${LANG_ENGLISH} "I Agree"
LangString HdrInstall ${LANG_ENGLISH} "Installing Fawusk"
LangString HdrInstallSub ${LANG_ENGLISH} "Archiver with CustomAV · ${VERSION_FULL}"
LangString DirTop ${LANG_ENGLISH} "Choose the folder where Fawusk will be installed."
LangString DirText ${LANG_ENGLISH} "Fawusk will be installed into the folder below. Shortcuts and the uninstall entry are created for the current user."
LangString SecMainTitle ${LANG_ENGLISH} "Fawusk (required)"
LangString SecMainDesc ${LANG_ENGLISH} "The Fawusk application, Start menu shortcut, uninstaller and Apps entry."
LangString SecDesktopTitle ${LANG_ENGLISH} "Desktop shortcut"
LangString SecDesktopDesc ${LANG_ENGLISH} "Create a Fawusk shortcut on the desktop."
LangString SecAssocTitle ${LANG_ENGLISH} "Explorer integration"
LangString SecAssocDesc ${LANG_ENGLISH} "Add Fawusk to the “Open with” list for .faw archives (the default application is not changed)."
LangString DoneHead ${LANG_ENGLISH} "Installation complete"
LangString DoneSub ${LANG_ENGLISH} "Fawusk ${VERSION_FULL} is installed."
LangString FinRun ${LANG_ENGLISH} "Run Fawusk"
LangString FinLink ${LANG_ENGLISH} "Source code and releases on GitHub"
LangString FinTitle ${LANG_ENGLISH} "Fawusk has been installed"
LangString FinText ${LANG_ENGLISH} "Fawusk ${VERSION_FULL} is ready.$\r$\n$\r$\nInstalled: Fawusk, a Start menu shortcut and the uninstaller. You could also add a desktop shortcut and the “Open with” entry for .faw.$\r$\n$\r$\nBeta build: keep backups of important files. The EXE is unsigned — compare SHA-256 with SHA256SUMS.txt from the release."
LangString UninstallShortcut ${LANG_ENGLISH} "Uninstall Fawusk.lnk"
LangString UnTitle ${LANG_ENGLISH} "Remove Fawusk"
LangString UnText ${LANG_ENGLISH} "Remove Fawusk ${VERSION_FULL} from:"
LangString AppRunning ${LANG_ENGLISH} "Fawusk is currently running. Close Fawusk and click Retry."
LangString AlreadyInst ${LANG_ENGLISH} "An installed version of Fawusk was found. It will be updated to ${VERSION_FULL}."

Function .onInit
  ${If} $LANGUAGE == ${LANG_RUSSIAN}
    StrCpy $LANGUAGE ${LANG_RUSSIAN}
  ${Else}
    StrCpy $LANGUAGE ${LANG_ENGLISH}
  ${EndIf}
FunctionEnd

Function un.onInit
  ${If} $LANGUAGE == ${LANG_RUSSIAN}
    StrCpy $LANGUAGE ${LANG_RUSSIAN}
  ${Else}
    StrCpy $LANGUAGE ${LANG_ENGLISH}
  ${EndIf}
  Call un.unCheckRunning
FunctionEnd

; Match the stable window classes, not the versioned title: an upgrade or
; uninstall must also detect an older/running Fawusk window (and its dialogs),
; otherwise the locked EXE could not be replaced reliably.
Function CheckRunning
  retry:
  FindWindow $0 "FawuskMainWindow" ""
  ${If} $0 == 0
    FindWindow $0 "FawuskSettingsWindow" ""
  ${EndIf}
  ${If} $0 == 0
    FindWindow $0 "FawuskPackReviewWindow" ""
  ${EndIf}
  ${If} $0 == 0
    FindWindow $0 "FawuskReportPasswordWindow" ""
  ${EndIf}
  ${If} $0 == 0
    Return
  ${EndIf}
  MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(AppRunning)" /SD IDCANCEL IDRETRY retry
  Abort
FunctionEnd

Function un.unCheckRunning
  retry:
  FindWindow $0 "FawuskMainWindow" ""
  ${If} $0 == 0
    FindWindow $0 "FawuskSettingsWindow" ""
  ${EndIf}
  ${If} $0 == 0
    FindWindow $0 "FawuskPackReviewWindow" ""
  ${EndIf}
  ${If} $0 == 0
    FindWindow $0 "FawuskReportPasswordWindow" ""
  ${EndIf}
  ${If} $0 == 0
    Return
  ${EndIf}
  MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(AppRunning)" /SD IDCANCEL IDRETRY retry
  Abort
FunctionEnd

Section "$(SecMainTitle)" SecMain
  SectionIn RO
  Call CheckRunning
  SetShellVarContext current
  SetOutPath "$INSTDIR"
  File "/oname=${APP_EXE}" "${EXE_PATH}"
  WriteUninstaller "$INSTDIR\Uninstall.exe"

  CreateDirectory "$SMPROGRAMS\Fawusk"
  CreateShortCut "$SMPROGRAMS\Fawusk\Fawusk.lnk" "$INSTDIR\${APP_EXE}" "" "$INSTDIR\${APP_EXE}" 0
  CreateShortCut "$SMPROGRAMS\Fawusk\$(UninstallShortcut)" "$INSTDIR\Uninstall.exe"

  WriteRegStr HKCU "${UNINST_KEY}" "DisplayName" "Fawusk ${VERSION_FULL}"
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINST_KEY}" "Publisher" "${APP_PUBLISHER}"
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayIcon" "$INSTDIR\${APP_EXE},0"
  WriteRegStr HKCU "${UNINST_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINST_KEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKCU "${UNINST_KEY}" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegStr HKCU "${UNINST_KEY}" "URLInfoAbout" "${APP_URL}"
  WriteRegStr HKCU "${UNINST_KEY}" "URLUpdateInfo" "${APP_URL}/releases"
  WriteRegStr HKCU "${UNINST_KEY}" "HelpLink" "${APP_URL}"
  WriteRegDWORD HKCU "${UNINST_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINST_KEY}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  IntFmt $0 "0x%08X" $0
  WriteRegDWORD HKCU "${UNINST_KEY}" "EstimatedSize" "$0"

  WriteRegStr HKCU "${APP_PATHS_KEY}" "" "$INSTDIR\${APP_EXE}"
  WriteRegStr HKCU "${APP_PATHS_KEY}" "Path" "$INSTDIR"
SectionEnd

Section "$(SecDesktopTitle)" SecDesktop
  SetShellVarContext current
  CreateShortCut "$DESKTOP\Fawusk.lnk" "$INSTDIR\${APP_EXE}" "" "$INSTDIR\${APP_EXE}" 0
SectionEnd

Section "$(SecAssocTitle)" SecAssoc
  SetShellVarContext current
  WriteRegStr HKCU "${PROGID_KEY}" "" "Fawusk archive"
  WriteRegStr HKCU "${PROGID_KEY}\DefaultIcon" "" "$INSTDIR\${APP_EXE},0"
  WriteRegStr HKCU "${PROGID_KEY}\shell\open\command" "" '"$INSTDIR\${APP_EXE}" "%1"'
  WriteRegStr HKCU "${OPENWITH_KEY}" "Fawusk.FAW" ""
  System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, i 0, i 0)'
SectionEnd

Section "Uninstall"
  SetShellVarContext current
  Delete "$DESKTOP\Fawusk.lnk"
  Delete "$SMPROGRAMS\Fawusk\Fawusk.lnk"
  Delete "$SMPROGRAMS\Fawusk\Удалить Fawusk.lnk"
  Delete "$SMPROGRAMS\Fawusk\Uninstall Fawusk.lnk"
  Delete "$SMPROGRAMS\Fawusk\Uninstall.lnk"
  RMDir "$SMPROGRAMS\Fawusk"
  DeleteRegKey HKCU "${UNINST_KEY}"
  DeleteRegKey HKCU "${APP_PATHS_KEY}"
  DeleteRegKey HKCU "${PROGID_KEY}"
  DeleteRegValue HKCU "${OPENWITH_KEY}" "Fawusk.FAW"
  System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, i 0, i 0)'
  Delete "$INSTDIR\${APP_EXE}"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
SectionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SecMain} "$(SecMainDesc)"
  !insertmacro MUI_DESCRIPTION_TEXT ${SecDesktop} "$(SecDesktopDesc)"
  !insertmacro MUI_DESCRIPTION_TEXT ${SecAssoc} "$(SecAssocDesc)"
!insertmacro MUI_FUNCTION_DESCRIPTION_END
