; Windows 资源管理器右键菜单（当前用户 HKCU，无需管理员权限）。
; 若用户曾在应用设置中主动关闭（ContextMenuDisabled=1），静默升级时不重新写入。

!macro customInstall
  ClearErrors
  ReadRegDWORD $0 HKCU "Software\tech.lury.lmd" "ContextMenuDisabled"
  IfErrors 0 +2
    StrCpy $0 "0"
  StrCmp $0 "1" lmd_skip_context_menu

  WriteRegStr HKCU "Software\Classes\Directory\shell\tech.lury.lmd" "" "用 lmd 打开"
  WriteRegStr HKCU "Software\Classes\Directory\shell\tech.lury.lmd" "Icon" "$INSTDIR\lmd.exe,0"
  WriteRegStr HKCU "Software\Classes\Directory\shell\tech.lury.lmd\command" "" '"$INSTDIR\lmd.exe" "%1"'

  WriteRegStr HKCU "Software\Classes\Directory\Background\shell\tech.lury.lmd" "" "用 lmd 打开"
  WriteRegStr HKCU "Software\Classes\Directory\Background\shell\tech.lury.lmd" "Icon" "$INSTDIR\lmd.exe,0"
  WriteRegStr HKCU "Software\Classes\Directory\Background\shell\tech.lury.lmd\command" "" '"$INSTDIR\lmd.exe" "%V"'

  WriteRegStr HKCU "Software\Classes\SystemFileAssociations\.md\shell\tech.lury.lmd" "" "用 lmd 打开"
  WriteRegStr HKCU "Software\Classes\SystemFileAssociations\.md\shell\tech.lury.lmd" "Icon" "$INSTDIR\lmd.exe,0"
  WriteRegStr HKCU "Software\Classes\SystemFileAssociations\.md\shell\tech.lury.lmd\command" "" '"$INSTDIR\lmd.exe" "%1"'

  WriteRegStr HKCU "Software\Classes\SystemFileAssociations\.markdown\shell\tech.lury.lmd" "" "用 lmd 打开"
  WriteRegStr HKCU "Software\Classes\SystemFileAssociations\.markdown\shell\tech.lury.lmd" "Icon" "$INSTDIR\lmd.exe,0"
  WriteRegStr HKCU "Software\Classes\SystemFileAssociations\.markdown\shell\tech.lury.lmd\command" "" '"$INSTDIR\lmd.exe" "%1"'

lmd_skip_context_menu:
!macroend

!macro customUnInstall
  DeleteRegKey HKCU "Software\Classes\Directory\shell\tech.lury.lmd"
  DeleteRegKey HKCU "Software\Classes\Directory\Background\shell\tech.lury.lmd"
  DeleteRegKey HKCU "Software\Classes\SystemFileAssociations\.md\shell\tech.lury.lmd"
  DeleteRegKey HKCU "Software\Classes\SystemFileAssociations\.markdown\shell\tech.lury.lmd"
  DeleteRegValue HKCU "Software\tech.lury.lmd" "ContextMenuDisabled"
  DeleteRegKey /ifempty HKCU "Software\tech.lury.lmd"
!macroend
