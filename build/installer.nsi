; The Windows installer, built on Linux by make dist:
;
;   makensis -DARCH=amd64|arm64 -DEXE=<shade.exe> -DOUTFILE=<setup.exe> build/installer.nsi
;
; The install is shade.exe's own "service install" (README.md, Particularidades do
; Windows), which also registers the uninstaller: this installer writes no files and no
; uninstaller of its own. shade.exe runs from the plug-ins folder, so a reinstall
; replaces a running install the way the program does.

Unicode true
ManifestDPIAware true
RequestExecutionLevel admin
SetCompressor /SOLID lzma
; No file dates: the same shade.exe gives the same installer, as the build is reproducible.
SetDateSave off

!include MUI2.nsh
!include LogicLib.nsh
!include x64.nsh

Name "Shade"
OutFile "${OUTFILE}"
; Where "service install" puts the program.
InstallDir "$PROGRAMFILES64\Shade"
BrandingText " "

!define MUI_ICON "icon.ico"
!define MUI_FINISHPAGE_RUN
!define MUI_FINISHPAGE_RUN_TEXT "Abrir o Shade"
!define MUI_FINISHPAGE_RUN_FUNCTION OpenApp
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_LANGUAGE "PortugueseBR"

Function .onInit
	!if ${ARCH} == arm64
	${IfNot} ${IsNativeARM64}
	!else
	${IfNot} ${IsNativeAMD64}
	!endif
		MessageBox MB_ICONSTOP "Este instalador é do Shade para Windows ${ARCH} e não serve para este computador." /SD IDOK
		Abort
	${EndIf}
	InitPluginsDir
FunctionEnd

Section
	File "/oname=$PLUGINSDIR\shade.exe" "${EXE}"
	DetailPrint "Instalando o Shade…"
	ClearErrors
	; -quiet: shade.exe shows only a failure, in a message box of its own.
	ExecWait '"$PLUGINSDIR\shade.exe" service install -quiet' $0
	${If} ${Errors}
	${OrIf} $0 <> 0
		Abort "A instalação do Shade não terminou."
	${EndIf}
SectionEnd

; Explorer opens the app as the person signed in, as the Start menu would, not as this
; elevated installer.
Function OpenApp
	Exec '"$WINDIR\explorer.exe" "$INSTDIR\shade.exe"'
FunctionEnd
