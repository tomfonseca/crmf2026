//go:build windows

package setuppublisher

import (
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// SDK memory/protected-read primitives only. No WinVerifyTrust call, signed
// system file, network, trust store, production certificate or operational EXE.
func TestMain(m *testing.M) {
	if windows.GetCurrentProcessToken().IsElevated() {
		os.Exit(40)
	}
	os.Exit(m.Run())
}

func signerFixture() (*providerSigner, []byte) {
	data := []byte("public synthetic leaf bytes, not an actual certificate")
	certificate := &windows.CertContext{EncodingType: 1, EncodedCert: &data[0], Length: uint32(len(data))}
	leaf := &providerCertificate{Size: uint32(unsafe.Sizeof(providerCertificate{})), Certificate: certificate}
	signer := &providerSigner{Size: uint32(unsafe.Sizeof(providerSigner{})), CertificateCount: 1, Certificates: leaf}
	return signer, data
}

func TestSDKLayouts(t *testing.T) {
	sizes := []uintptr{unsafe.Sizeof(trustFile{}), unsafe.Sizeof(trustData{}), unsafe.Sizeof(signatureSettings{}), unsafe.Sizeof(providerSigner{}), unsafe.Sizeof(providerCertificate{})}
	expected := []uintptr{32, 88, 32, 64, 88}
	if unsafe.Sizeof(uintptr(0)) == 4 {
		expected = []uintptr{16, 52, 24, 44, 60}
	}
	for index, size := range sizes {
		if size != expected[index] {
			t.Fatal("wintrust.h layout mismatch", index, size)
		}
	}
}

func TestPrimaryVerifiedProviderOnlyAndAlwaysClose(t *testing.T) {
	for _, mode := range []string{"valid", "verify-error", "missing-state", "wrong-index", "missing-provider", "missing-signer", "close-error", "cancelled", "extract-error"} {
		t.Run(mode, func(t *testing.T) {
			signer, bytes := signerFixture()
			var marker byte
			verified, closed, providers, signers := 0, 0, 0, 0
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			api := nativeAPI{
				verify: func(data *trustData) uintptr {
					if data.Action == 2 {
						closed++
						if mode == "close-error" {
							return 1
						}
						return 0
					}
					verified++
					if data.Action != 1 || data.UI != 2 || data.Revocation != 1 || data.Union != 1 || data.Flags != 0x3080 || data.File.Handle != 123 || data.Signatures.Flags != 1 || data.Signatures.Index != 0 {
						t.Fatal("trust policy weakened")
					}
					if mode == "verify-error" {
						return 1
					}
					if mode != "missing-state" {
						data.State = 456
					}
					if mode == "wrong-index" {
						data.Signatures.VerifiedIndex = 1
					}
					if mode == "cancelled" {
						cancel()
					}
					return 0
				},
				provider: func(handle windows.Handle) unsafe.Pointer {
					providers++
					if handle != 456 {
						t.Fatal("different trust state")
					}
					if mode == "missing-provider" {
						return nil
					}
					return unsafe.Pointer(&marker)
				},
				signer: func(pointer unsafe.Pointer) *providerSigner {
					signers++
					if pointer != unsafe.Pointer(&marker) {
						t.Fatal("different provider")
					}
					if mode == "missing-signer" {
						return nil
					}
					if mode == "extract-error" {
						signer.Error = 1
					}
					return signer
				},
			}
			hash, err := verifyCertificate(ctx, `C:\synthetic.exe`, 123, api)
			if mode == "valid" {
				if err != nil || hash != sha256.Sum256(bytes) {
					t.Fatal("selected leaf not hashed")
				}
			} else if err == nil || hash != ([32]byte{}) {
				t.Fatal("partial authority returned", mode)
			}
			if verified != 1 || closed != 1 {
				t.Fatal("state not closed exactly once")
			}
			if (mode == "verify-error" || mode == "missing-state" || mode == "wrong-index" || mode == "cancelled") && (providers != 0 || signers != 0) {
				t.Fatal("unverified provider consulted")
			}
		})
	}
}

func TestSelectedLeafRejectsMalformedOrCounterSigner(t *testing.T) {
	for _, mode := range []string{"nil", "size", "count-zero", "count-over", "chain-nil", "signer-error", "timestamp", "leaf-size", "leaf-error", "revoked", "cyclic", "certificate-nil", "encoding", "bytes-nil", "empty", "oversize"} {
		t.Run(mode, func(t *testing.T) {
			signer, _ := signerFixture()
			leaf := signer.Certificates
			switch mode {
			case "nil":
				signer = nil
			case "size":
				signer.Size--
			case "count-zero":
				signer.CertificateCount = 0
			case "count-over":
				signer.CertificateCount = 33
			case "chain-nil":
				signer.Certificates = nil
			case "signer-error":
				signer.Error = 1
			case "timestamp":
				signer.SignerType = 16
			case "leaf-size":
				leaf.Size--
			case "leaf-error":
				leaf.Error = 1
			case "revoked":
				leaf.RevokedReason = 1
			case "cyclic":
				leaf.Cyclic = 1
			case "certificate-nil":
				leaf.Certificate = nil
			case "encoding":
				leaf.Certificate.EncodingType = 0
			case "bytes-nil":
				leaf.Certificate.EncodedCert = nil
			case "empty":
				leaf.Certificate.Length = 0
			case "oversize":
				leaf.Certificate.Length = 65537
			}
			hash, err := selectedCertificate(signer)
			if err == nil || hash != ([32]byte{}) {
				t.Fatal("unconfirmed signer admitted")
			}
		})
	}
}

func TestNativeOpenReadGuardWithoutCallingTrust(t *testing.T) {
	path := filepath.Join(t.TempDir(), "public-synthetic.bin")
	if os.WriteFile(path, []byte("not executable, not certificate"), 0600) != nil {
		t.Fatal("fixture")
	}
	source, err := nativeOpen(path)
	if err != nil {
		t.Fatal(err)
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	file, writeErr := windows.CreateFile(name, windows.GENERIC_WRITE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, 0, 0)
	if writeErr == nil {
		_ = windows.CloseHandle(file)
		t.Fatal("signature read guard allowed write")
	}
	if writeErr != windows.ERROR_SHARING_VIOLATION {
		t.Fatal("unexpected write error", writeErr)
	}
	if windows.DeleteFile(name) != windows.ERROR_SHARING_VIOLATION {
		t.Fatal("signature read guard allowed delete")
	}
	if source.close() != nil {
		t.Fatal("close")
	}
	if err := os.Link(path, path+"-alias"); err != nil {
		t.Fatal("hardlink fixture", err)
	}
	if source, err := nativeOpen(path); err == nil {
		_ = source.close()
		t.Fatal("hardlink accepted")
	}
	for _, invalid := range []string{"", `relative`, `\\server\share\file.exe`, `C:\foo:stream`, `C:\foo\..\bar.exe`, `C:\trailing.\file.exe`} {
		if localPath(invalid) {
			t.Fatal("path accepted", invalid)
		}
	}
}
