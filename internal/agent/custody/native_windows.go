//go:build windows

package custody

import (
	"runtime"
	"unsafe"

	"github.com/google/uuid"
	"golang.org/x/sys/windows"
)

func blob(b []byte) windows.DataBlob { return windows.DataBlob{Size: uint32(len(b)), Data: &b[0]} }
func collect(out windows.DataBlob, limit int) ([]byte, error) {
	if out.Data == nil {
		return nil, ErrUnavailable
	}
	defer releaseNative(out)
	if out.Size < 1 || out.Size > uint32(limit) {
		return nil, ErrUnavailable
	}
	native := unsafe.Slice(out.Data, int(out.Size))
	result := append([]byte(nil), native...)
	return result, nil
}
func releaseNative(out windows.DataBlob) {
	if out.Data == nil {
		return
	}
	// Also wipe rejected over-plaintext-limit outputs within our ciphertext
	// ceiling. Never trust an unexpected native size for an unbounded slice.
	n := min(out.Size, uint32(MaxCiphertext))
	if n > 0 {
		b := unsafe.Slice(out.Data, int(n))
		clear(b)
		runtime.KeepAlive(b)
	}
	_, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
}
func nativeSeal(id uuid.UUID, input []byte) ([]byte, error) {
	entropy := entropy(id)
	in, key := blob(input), blob(entropy[:])
	var out windows.DataBlob
	e := windows.CryptProtectData(&in, nil, &key, 0, nil, windows.CRYPTPROTECT_LOCAL_MACHINE|windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	runtime.KeepAlive(input)
	runtime.KeepAlive(entropy)
	if e != nil {
		releaseNative(out)
		return nil, ErrUnavailable
	}
	return collect(out, MaxCiphertext)
}
func nativeOpen(id uuid.UUID, input []byte) ([]byte, error) {
	entropy := entropy(id)
	in, key := blob(input), blob(entropy[:])
	var out windows.DataBlob
	e := windows.CryptUnprotectData(&in, nil, &key, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	runtime.KeepAlive(input)
	runtime.KeepAlive(entropy)
	if e != nil {
		releaseNative(out)
		return nil, ErrUnavailable
	}
	return collect(out, MaxPlaintext)
}
