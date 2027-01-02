Unicode true
Name "FlyQ replacement test"
OutFile "${OUTPUT}"
SilentInstall silent
RequestExecutionLevel user
!include "x64.nsh"
!include "LogicLib.nsh"
!define PRODUCT_EXECUTABLE "飞秋Pro.exe"
!define SUPPORTS_AMD64
!define SUPPORTS_ARM64
!define ARG_WAILS_AMD64_BINARY "replace.nsi"
!define ARG_WAILS_ARM64_BINARY "replace.nsi"
!include "../replace.nsh"

Section
    ReadEnvStr $INSTDIR "FLYQ_TEST_DIR"
    StrCmp $INSTDIR "" 0 +2
    Abort
    SetOutPath "$INSTDIR"
    Call InstallExecutable
SectionEnd
