package main

import "syscall"

// windowsLanguage returns "de" or "en" from the user's UI language (LANGID; the primary
// language is the low 10 bits, German is 0x07).
func windowsLanguage() string {
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage")
	if proc.Find() != nil {
		return ""
	}
	id, _, _ := proc.Call()
	if id&0x3ff == 0x07 {
		return "de"
	}
	return "en"
}
