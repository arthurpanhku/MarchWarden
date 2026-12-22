; Use the Windows display language instead of the user's number/date locale.
!macro WardenSelectInstallerLanguage
  Push $0
  System::Call 'kernel32::GetUserDefaultUILanguage() i .r0'
  IntOp $0 $0 & 0x03ff
  ; IntOp writes decimal text, and the LogicLib switch compares strings.
  StrCpy $LANGUAGE ${LANG_SIMPCHINESE}
  ${If} $0 = 9
    StrCpy $LANGUAGE ${LANG_ENGLISH}
  ${EndIf}
  Pop $0
!macroend
