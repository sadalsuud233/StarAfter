package agents

import "golang.org/x/sys/windows"

// Request exclusive write access without changing the file. Windows denies this
// for a mapped executable and for handles opened without compatible sharing.
func inUse(path string) bool {
	name, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return true
	}
	h, e := windows.CreateFile(name, windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if e != nil {
		return true
	}
	return windows.CloseHandle(h) != nil
}
