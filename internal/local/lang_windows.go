package local

import "golang.org/x/sys/windows"

func nativeLang() string {
	id, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage").Call()
	if id&0x3ff == 4 {
		return "zh"
	}
	return "en"
}
