//go:build windows

package setuppublisher

import (
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var trustDLL = windows.NewLazySystemDLL("wintrust.dll")
var verifyTrust = trustDLL.NewProc("WinVerifyTrust")
var providerFromState = trustDLL.NewProc("WTHelperProvDataFromStateData")
var signerFromChain = trustDLL.NewProc("WTHelperGetProvSignerFromChain")

// SDK wintrust.h layouts. Fail closed on unexpected sizes/provider state.
type trustFile struct {
	Size    uint32
	Path    *uint16
	Handle  windows.Handle
	Subject *windows.GUID
}
type signatureSettings struct {
	Size, Index, Flags, SecondaryCount, VerifiedIndex uint32
	CryptoPolicy                                      uintptr
}
type trustData struct {
	Size                  uint32
	Policy, SIP           uintptr
	UI, Revocation, Union uint32
	File                  *trustFile
	Action                uint32
	State                 windows.Handle
	URL                   *uint16
	Flags, UIContext      uint32
	Signatures            *signatureSettings
}
type providerSigner struct {
	Size                      uint32
	VerifyAsOf                windows.Filetime
	CertificateCount          uint32
	Certificates              *providerCertificate
	SignerType                uint32
	Signer                    uintptr
	Error, CounterSignerCount uint32
	CounterSigners            *providerSigner
	Chain                     uintptr
}
type providerCertificate struct {
	Size                                      uint32
	Certificate                               *windows.CertContext
	Commercial, TrustedRoot, SelfSigned, Test uint32
	RevokedReason, Confidence, Error          uint32
	TrustList                                 uintptr
	TrustListSigner                           uint32
	CTL                                       uintptr
	CTLError, Cyclic                          uint32
	ChainElement                              uintptr
}

type nativeAPI struct {
	verify   func(*trustData) uintptr
	provider func(windows.Handle) unsafe.Pointer
	signer   func(unsafe.Pointer) *providerSigner
}

func systemAPI() nativeAPI {
	return nativeAPI{
		verify: func(data *trustData) uintptr {
			if verifyTrust.Find() != nil {
				return 1
			}
			action := windows.GUID{Data1: 0x00aac56b, Data2: 0xcd44, Data3: 0x11d0, Data4: [8]byte{0x8c, 0xc2, 0x00, 0xc0, 0x4f, 0xc2, 0x95, 0xee}}
			status, _, _ := verifyTrust.Call(uintptr(windows.InvalidHandle), uintptr(unsafe.Pointer(&action)), uintptr(unsafe.Pointer(data)))
			return status
		},
		provider: func(state windows.Handle) unsafe.Pointer {
			if providerFromState.Find() != nil {
				return nil
			}
			pointer, _, _ := providerFromState.Call(uintptr(state))
			return unsafe.Pointer(pointer) //nolint:govet // WinTrust-owned native allocation, alive until STATEACTION_CLOSE.
		},
		signer: func(data unsafe.Pointer) *providerSigner {
			if signerFromChain.Find() != nil {
				return nil
			}
			// Primary signer 0, NOT a timestamp/countersigner or an arbitrary PKCS#7 cert.
			pointer, _, _ := signerFromChain.Call(uintptr(data), 0, 0, 0)
			return (*providerSigner)(unsafe.Pointer(pointer)) //nolint:govet // Same verified provider's native memory, not a Go heap uintptr.
		},
	}
}

type nativeCandidate struct {
	file *os.File
	path string
}

func nativeOpen(path string) (candidate, error) {
	if !localPath(path) || windows.RtlGetVersion().MajorVersion < 10 {
		return nil, ErrPublisher
	}
	drive, err := windows.UTF16PtrFromString(path[:3])
	if err != nil || windows.GetDriveType(drive) != windows.DRIVE_FIXED {
		return nil, ErrPublisher
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, ErrPublisher
	}
	handle, err := windows.CreateFile(name, windows.GENERIC_READ|windows.READ_CONTROL, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, ErrPublisher
	}
	file := os.NewFile(uintptr(handle), path)
	if file == nil {
		_ = windows.CloseHandle(handle)
		return nil, ErrPublisher
	}
	var info windows.ByHandleFileInformation
	kind, kindErr := windows.GetFileType(handle)
	if kindErr != nil || kind != windows.FILE_TYPE_DISK || windows.GetFileInformationByHandle(handle, &info) != nil || info.NumberOfLinks != 1 || info.FileSizeHigh != 0 || info.FileSizeLow == 0 || info.FileSizeLow > 192*1024*1024 || info.FileAttributes&(windows.FILE_ATTRIBUTE_DIRECTORY|windows.FILE_ATTRIBUTE_REPARSE_POINT) != 0 {
		_ = file.Close()
		return nil, ErrPublisher
	}
	return &nativeCandidate{file: file, path: path}, nil
}

func localPath(path string) bool {
	if len(path) < 3 || len(path) >= 240 {
		return false
	}
	letter := path[0] >= 'a' && path[0] <= 'z' || path[0] >= 'A' && path[0] <= 'Z'
	if !letter || path[1:3] != `:\` || filepath.Clean(path) != path || strings.ContainsAny(path[2:], ":/\x00\"<>|?*") {
		return false
	}
	for _, r := range path {
		if r < 32 {
			return false
		}
	}
	for _, part := range strings.Split(path[3:], `\`) {
		if part == "" || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return false
		}
	}
	return true
}

func (s *nativeCandidate) close() error { return s.file.Close() }
func (s *nativeCandidate) certificate(ctx context.Context) ([32]byte, error) {
	return verifyCertificate(ctx, s.path, windows.Handle(s.file.Fd()), systemAPI())
}

// Uses ONLY the provider state of a successful verification of this same handle.
// Close is always issued, including failed verification or extraction. No raw
// CryptQueryObject/subject-name/catalog fallback; no root/certificate import.
func verifyCertificate(ctx context.Context, path string, handle windows.Handle, api nativeAPI) (hash [32]byte, outcome error) {
	if ctx == nil || ctx.Err() != nil || handle == 0 || handle == windows.InvalidHandle || api.verify == nil || api.provider == nil || api.signer == nil {
		return hash, ErrPublisher
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return hash, ErrPublisher
	}
	file := trustFile{Path: name, Handle: handle}
	file.Size = uint32(unsafe.Sizeof(file))
	signatures := signatureSettings{Index: 0, Flags: 1} // WSS_VERIFY_SPECIFIC, primary signature only.
	signatures.Size = uint32(unsafe.Sizeof(signatures))
	data := trustData{UI: 2, Revocation: 1, Union: 1, File: &file, Action: 1, Flags: 0x80 | 0x1000 | 0x2000, Signatures: &signatures}
	data.Size = uint32(unsafe.Sizeof(data))
	defer func() {
		data.Action = 2 // WTD_STATEACTION_CLOSE, even if VERIFY failed with state == 0.
		closeStatus := api.verify(&data)
		runtime.KeepAlive(name)
		runtime.KeepAlive(file)
		runtime.KeepAlive(signatures)
		if closeStatus != 0 || ctx.Err() != nil {
			hash = [32]byte{}
			outcome = ErrPublisher
		}
	}()
	if api.verify(&data) != 0 || data.State == 0 || signatures.VerifiedIndex != 0 || ctx.Err() != nil {
		return hash, ErrPublisher
	}
	provider := api.provider(data.State)
	if provider == nil {
		return hash, ErrPublisher
	}
	signer := api.signer(provider)
	return selectedCertificate(signer)
}

func selectedCertificate(signer *providerSigner) ([32]byte, error) {
	var zero [32]byte
	if signer == nil || signer.Size != uint32(unsafe.Sizeof(providerSigner{})) || signer.Error != 0 || signer.SignerType != 0 || signer.CertificateCount == 0 || signer.CertificateCount > 32 || signer.Certificates == nil {
		return zero, ErrPublisher
	}
	leaf := signer.Certificates
	if leaf.Size != uint32(unsafe.Sizeof(providerCertificate{})) || leaf.Error != 0 || leaf.RevokedReason != 0 || leaf.Cyclic != 0 || leaf.Certificate == nil {
		return zero, ErrPublisher
	}
	certificate := leaf.Certificate
	if certificate.EncodingType&1 == 0 || certificate.EncodedCert == nil || certificate.Length == 0 || certificate.Length > 64*1024 {
		return zero, ErrPublisher
	}
	// The WinTrust-owned buffer is valid only until STATEACTION_CLOSE; consume now.
	return sha256.Sum256(unsafe.Slice(certificate.EncodedCert, int(certificate.Length))), nil
}
