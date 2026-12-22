; NSIS compiles this file. UpdateInstaller embeds the same file and reads these
; defines, so the two sides cannot drift. 0 is a finished install. 2 is a
; failed install, and an automatic update rolls that result back. The exit
; code means the new files are already published and only registration did not
; finish. An installed copy of an older helper only accepts 0, so the
; installer returns the new code only when that helper passes the switch.
!ifndef WARDEN_EXIT_REGISTRATION_INCOMPLETE
!define WARDEN_EXIT_REGISTRATION_INCOMPLETE 3
!endif
!ifndef WARDEN_UPDATE_REGISTRATION_SWITCH
!define WARDEN_UPDATE_REGISTRATION_SWITCH "/REGISTRATIONRESULT"
!endif
