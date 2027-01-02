# The existing single-instance mutex also covers upgrades initiated by v0.1.6
# and v0.1.7, which launch the installer without any command-line arguments.
!ifndef FLYQ_MUTEX
    !define FLYQ_MUTEX "wails-app-DZH.FlyQPro-sim"
!endif

# Never present "Ignore" for the application's only executable.
AllowSkipFiles off
Var StagedExe

Function InstallExecutable
    # Extract on the destination volume. Do not truncate the installed binary,
    # even if extraction fails or another process starts during installation.
    ClearErrors
    GetTempFileName $StagedExe "$INSTDIR"
    IfErrors stageFailed
    SetOverwrite on
    !ifdef SUPPORTS_AMD64
        ${If} ${IsNativeAMD64}
            File "/oname=$StagedExe" "${ARG_WAILS_AMD64_BINARY}"
        ${EndIf}
    !endif
    !ifdef SUPPORTS_ARM64
        ${If} ${IsNativeARM64}
            File "/oname=$StagedExe" "${ARG_WAILS_ARM64_BINARY}"
        ${EndIf}
    !endif
    IfErrors stageFailed
    # Refuse an empty placeholder even if an architecture check was skipped.
    FileOpen $0 "$StagedExe" r
    IfErrors stageFailed
    FileSeek $0 0 END $1
    FileClose $0
    IfErrors stageFailed
    IntCmp $1 0 stageFailed stageFailed

    StrCpy $0 "$StagedExe"
    StrCpy $1 "$INSTDIR\${PRODUCT_EXECUTABLE}"
    DetailPrint "正在等待飞秋Pro退出并更新程序文件…"
  retry:
    StrCpy $2 40
  check:
    # SYNCHRONIZE only. Close the handle before sleeping so that we never
    # keep a mutex alive after the app has exited.
    System::Call 'kernel32::OpenMutexW(i 0x100000, i 0, w "${FLYQ_MUTEX}") p.r3'
    ${If} $3 != 0
        System::Call 'kernel32::CloseHandle(p r3)'
        StrCpy $4 "飞秋Pro仍在运行。请等待传输完成，右键单击系统托盘中的飞秋Pro，选择“退出飞秋Pro”。关闭窗口只会最小化。"
    ${Else}
        # MOVEFILE_REPLACE_EXISTING | MOVEFILE_WRITE_THROUGH. This is the
        # final check for locks held in other sessions or by a virus scanner.
        System::Call 'kernel32::MoveFileExW(w r0, w r1, i 9) i.r3 ?e'
        Pop $5
        ${If} $3 != 0
            StrCpy $StagedExe ""
            Return
        ${EndIf}
        StrCpy $4 "无法替换 $1（Windows 错误 $5）。请确认飞秋Pro已完全退出，检查文件占用和目录写入权限。"
        ${If} $5 != 5
        ${AndIf} $5 != 32
        ${AndIf} $5 != 33
            Goto prompt
        ${EndIf}
    ${EndIf}
    IntOp $2 $2 - 1
    IntCmp $2 0 prompt
    Sleep 250
    Goto check
  prompt:
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$4$\r$\n$\r$\n处理后请选择“重试”，或选择“取消”保留原版本。" /SD IDCANCEL IDRETRY retry
    Delete "$StagedExe"
    SetErrorLevel 1
    Abort "未替换程序文件，安装已中止。"
  stageFailed:
    Delete "$StagedExe"
    MessageBox MB_OK|MB_ICONSTOP "无法在 $INSTDIR 创建新程序，请检查磁盘空间和安装目录权限。" /SD IDOK
    SetErrorLevel 1
    Abort "未能写入新程序。"
FunctionEnd
