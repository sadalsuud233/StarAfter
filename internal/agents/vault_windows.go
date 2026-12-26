package agents

import (
	"bytes"
	"golang.org/x/sys/windows"
	"unsafe"
)

func seal(raw, aad []byte, open bool) ([]byte, error) {
	var out windows.DataBlob
	in := windows.DataBlob{Size: uint32(len(raw)), Data: unsafe.SliceData(raw)}
	salt := windows.DataBlob{Size: uint32(len(aad)), Data: unsafe.SliceData(aad)}
	var err error
	if open {
		err = windows.CryptUnprotectData(&in, nil, &salt, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	} else {
		err = windows.CryptProtectData(&in, nil, &salt, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	}
	if err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return bytes.Clone(unsafe.Slice(out.Data, int(out.Size))), nil
}
