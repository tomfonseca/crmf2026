package update

import (
	"context"
	"crypto/ed25519"
	"debug/pe"
	"io"
	"os"
	"path/filepath"

	"github.com/crmf/crmf/internal/agent/privatefs"
	"github.com/crmf/crmf/internal/agent/release"
)

// AdmittedImage cannot be fabricated by callers from metadata alone. Admission
// rechecks protected existing bytes, signed v2 compatibility and Authenticode.
// v1 permits verify-only, never rollback/application admission.
type AdmittedImage struct {
	image    Image
	path     string
	manifest []byte
	public   ed25519.PublicKey
}

func (a AdmittedImage) Image() Image { return a.image }
func Admit(ctx context.Context, path, manifestPath string, public ed25519.PublicKey) (AdmittedImage, error) {
	return admitWith(ctx, path, manifestPath, public, release.Authenticode)
}
func admitWith(ctx context.Context, path, manifestPath string, public ed25519.PublicKey, authenticode func(string) error) (AdmittedImage, error) {
	var zero AdmittedImage
	if ctx.Err() != nil || !filepath.IsAbs(path) || !filepath.IsAbs(manifestPath) || len(public) != 32 || privatefs.CheckCode(path) != nil || privatefs.CheckCode(manifestPath) != nil {
		return zero, ErrUncertain
	}
	mf, e := os.Open(manifestPath)
	if e != nil {
		return zero, ErrUncertain
	}
	raw, e := io.ReadAll(io.LimitReader(mf, 4097))
	ce := mf.Close()
	if e != nil || ce != nil {
		return zero, ErrUncertain
	}
	a := AdmittedImage{path: path, manifest: raw, public: append(ed25519.PublicKey(nil), public...)}
	if a.verifyWith(ctx, authenticode) != nil {
		return zero, ErrUncertain
	}
	m, e := release.Decode(raw)
	if e != nil {
		return zero, ErrUncertain
	}
	a.image = Image{Version: m.Version, SHA256: m.SHA256, Bytes: m.Size, Architecture: m.Architecture, ManagedSchema: m.ManagedStateSchema, SpoolSchema: m.MaxSpoolSchema}
	if !a.image.valid() {
		return zero, ErrUncertain
	}
	return a, nil
}
func (a AdmittedImage) verify(ctx context.Context) error {
	return a.verifyWith(ctx, release.Authenticode)
}
func (a AdmittedImage) verifyWith(ctx context.Context, authenticode func(string) error) error {
	m, e := release.Decode(a.manifest)
	if e != nil || m.Schema != 2 || m.Component != "agent" || m.MinSpoolSchema != 3 || m.MaxSpoolSchema != 3 || m.ManagedStateSchema != 1 || ctx.Err() != nil || privatefs.CheckCode(a.path) != nil {
		return ErrUncertain
	}
	f, e := os.Open(a.path)
	if e != nil {
		return ErrUncertain
	}
	_, e = release.Verify(a.manifest, f, a.public, "0.0.0", "agent", m.Architecture)
	machineOK := false
	if e == nil {
		header, peErr := pe.NewFile(f)
		if peErr == nil {
			machineOK = m.Architecture == "amd64" && header.Machine == pe.IMAGE_FILE_MACHINE_AMD64 || m.Architecture == "386" && header.Machine == pe.IMAGE_FILE_MACHINE_I386
			machineOK = machineOK && header.Characteristics&pe.IMAGE_FILE_DLL == 0
			_ = header.Close()
		}
	}
	ce := f.Close()
	if e != nil || !machineOK || ce != nil || authenticode == nil || authenticode(a.path) != nil || ctx.Err() != nil {
		return ErrUncertain
	}
	return nil
}
