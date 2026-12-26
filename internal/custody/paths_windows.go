package custody

import (
	"golang.org/x/sys/windows"
	"path/filepath"
)

// A mounted volume, junction or cloud placeholder can lead off the checked disk.
func plainVolumePath(path string) bool {
	for p := filepath.Clean(path); ; p = filepath.Dir(p) {
		name, e := windows.UTF16PtrFromString(p)
		if e != nil {
			return false
		}
		attrs, e := windows.GetFileAttributes(name)
		if e != nil || attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			return false
		}
		if filepath.Dir(p) == p {
			return true
		}
	}
}
