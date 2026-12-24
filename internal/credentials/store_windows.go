package credentials

import (
	"encoding/base64"
	"errors"
	"golang.org/x/sys/windows"
	"unsafe"
)

func convert(data, server []byte, encrypt bool) ([]byte, error) {
	if len(data) == 0 || len(server) == 0 {
		return nil, errors.New("缺少凭据或服务器")
	}
	in := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	entropy := windows.DataBlob{Size: uint32(len(server)), Data: &server[0]}
	var out windows.DataBlob
	var err error
	if encrypt {
		err = windows.CryptProtectData(&in, nil, &entropy, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	} else {
		err = windows.CryptUnprotectData(&in, nil, &entropy, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	}
	if err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...), nil
}
func protect(data, server []byte) (string, error) {
	out, err := convert(data, server, true)
	return base64.StdEncoding.EncodeToString(out), err
}
func unprotect(ref string, server []byte) ([]byte, error) {
	data, err := base64.StdEncoding.DecodeString(ref)
	if err != nil {
		return nil, err
	}
	return convert(data, server, false)
}

// DPAPI ciphertext lives entirely inside the settings file.
func forget(string) func()      { return func() {} }
func clearEntry(string, []byte) {}
