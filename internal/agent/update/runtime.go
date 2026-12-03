package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/crmf/crmf/internal/agent/managed"
	"github.com/crmf/crmf/internal/agent/privatefs"
	"github.com/crmf/crmf/internal/agent/release"
	"github.com/google/uuid"
)

// Installation is an explicit, nonsecret assertion for the ORIGINAL managed
// installation and already installed/signed baseline. It is never a new device.
type Installation struct {
	AgentState         string    `json:"agent_state"`
	InstallationID     uuid.UUID `json:"installation_id"`
	BaselineExecutable string    `json:"baseline_executable"`
	BaselineManifest   string    `json:"baseline_manifest"`
	CodeRoot           string    `json:"code_root"`
}
type runtimeConfig struct {
	Schema       int          `json:"schema"`
	Installation Installation `json:"installation"`
	PublicKey    string       `json:"public_key"`
	Binding      string       `json:"binding"`
	Baseline     Image        `json:"baseline"`
}
type runtimeController interface {
	Controller
	Close() error
}
type runtimePolicy struct {
	trust      func(string) error
	compatible func(context.Context, string, uuid.UUID) error
	controller func(context.Context, string, uuid.UUID, []AdmittedImage) (runtimeController, error)
}

func nativeRuntimePolicy() runtimePolicy {
	return runtimePolicy{release.Authenticode, managed.CheckUpdateCompatibility, newRuntimeController}
}

// RuntimeRoot is deterministic for the original agent root and installation ID.
// A missing journal inside an existing runtime is never recreated. Administrators
// able to restore/remove the entire root remain in the trusted computing base.
func RuntimeRoot(agent string, id uuid.UUID) string {
	return filepath.Join(filepath.Dir(filepath.Clean(agent)), "updater-"+id.String())
}
func serviceBinding(agent string, id uuid.UUID) string {
	sum := sha256.Sum256([]byte("CRMF/update-service-binding/v1\x00CRMFAgent\x00" + strings.ToLower(filepath.Clean(agent)) + "\x00" + id.String()))
	return hex.EncodeToString(sum[:])
}
func validInstallation(root string, i Installation) bool {
	if i.InstallationID == uuid.Nil || !filepath.IsAbs(root) || root != filepath.Clean(root) || !strings.EqualFold(root, RuntimeRoot(i.AgentState, i.InstallationID)) {
		return false
	}
	for _, p := range []string{i.AgentState, i.BaselineExecutable, i.BaselineManifest, i.CodeRoot} {
		if !filepath.IsAbs(p) || p != filepath.Clean(p) {
			return false
		}
	}
	// Neither executable storage nor privileged metadata may descend from agent data.
	for _, p := range []string{root, i.CodeRoot} {
		p = strings.ToLower(filepath.Clean(p))
		a := strings.ToLower(i.AgentState)
		if p == a || strings.HasPrefix(p, a+string(filepath.Separator)) || strings.HasPrefix(a, p+string(filepath.Separator)) {
			return false
		}
	}
	a, b := strings.ToLower(root), strings.ToLower(i.CodeRoot)
	return a != b && !strings.HasPrefix(a, b+string(filepath.Separator)) && !strings.HasPrefix(b, a+string(filepath.Separator))
}

// Runtime has one lifecycle owner. Commands must not race Close or each other;
// the subordinate journals retain their own process leases and operation locks.
type Runtime struct {
	root    string
	info    os.FileInfo
	config  runtimeConfig
	raw     []byte
	public  ed25519.PublicKey
	policy  runtimePolicy
	journal *Store
	stager  *Stager
	closed  bool
}

func CreateRuntime(ctx context.Context, root string, i Installation, public ed25519.PublicKey) (*Runtime, error) {
	return createRuntime(ctx, root, i, public, nativeRuntimePolicy())
}
func createRuntime(ctx context.Context, root string, i Installation, public ed25519.PublicKey, policy runtimePolicy) (*Runtime, error) {
	if !validInstallation(root, i) || len(public) != 32 || ctx.Err() != nil || policy.compatible(ctx, i.AgentState, i.InstallationID) != nil {
		return nil, ErrUncertain
	}
	baseline, e := admitWith(ctx, i.BaselineExecutable, i.BaselineManifest, public, policy.trust)
	if e != nil {
		return nil, ErrUncertain
	}
	c, e := policy.controller(ctx, i.AgentState, i.InstallationID, []AdmittedImage{baseline})
	if e != nil {
		return nil, ErrUncertain
	}
	observed, e := c.Observe(ctx)
	ce := c.Close()
	binding := serviceBinding(i.AgentState, i.InstallationID)
	if e != nil || ce != nil || !observed.Running || observed.Binding != binding || observed.Selected.Image != baseline.image {
		return nil, ErrUncertain
	}
	if privatefs.CreateSystem(root) != nil {
		return nil, ErrUncertain
	}
	cfg := runtimeConfig{1, i, base64.RawURLEncoding.EncodeToString(public), binding, baseline.image}
	raw, _ := json.Marshal(cfg)
	if writeStageFile(filepath.Join(root, "runtime.json"), raw) != nil {
		return nil, ErrUncertain
	}
	journal, e := Create(ctx, filepath.Join(root, "journal"), binding, baseline.image)
	if e != nil {
		return nil, ErrUncertain
	}
	stager, e := CreateStager(ctx, filepath.Join(root, "staging"), i.CodeRoot, binding, public, baseline.image.Architecture)
	if e != nil {
		_ = journal.Close()
		return nil, ErrUncertain
	}
	stager.authenticode = policy.trust
	info, e := os.Stat(root)
	if e != nil {
		_ = stager.Close()
		_ = journal.Close()
		return nil, ErrUncertain
	}
	return &Runtime{root, info, cfg, raw, bytes.Clone(public), policy, journal, stager, false}, nil
}
func OpenRuntime(ctx context.Context, root string, public ed25519.PublicKey) (*Runtime, error) {
	return openRuntime(ctx, root, public, nativeRuntimePolicy())
}
func openRuntime(ctx context.Context, root string, public ed25519.PublicKey, policy runtimePolicy) (*Runtime, error) {
	if !filepath.IsAbs(root) || len(public) != 32 || privatefs.CheckSystem(root) != nil {
		return nil, ErrUncertain
	}
	path := filepath.Join(root, "runtime.json")
	if privatefs.CheckSystem(path) != nil {
		return nil, ErrUncertain
	}
	raw, e := readRuntimeFile(path)
	var cfg runtimeConfig
	if e != nil || !canonical(raw, &cfg) || cfg.Schema != 1 || !validInstallation(root, cfg.Installation) || cfg.PublicKey != base64.RawURLEncoding.EncodeToString(public) || cfg.Binding != serviceBinding(cfg.Installation.AgentState, cfg.Installation.InstallationID) || !cfg.Baseline.valid() {
		return nil, ErrUncertain
	}
	journal, e := Open(ctx, filepath.Join(root, "journal"))
	if e != nil {
		return nil, ErrUncertain
	}
	stager, e := OpenStager(ctx, filepath.Join(root, "staging"), cfg.Installation.CodeRoot, cfg.Binding, public, cfg.Baseline.Architecture)
	if e != nil {
		_ = journal.Close()
		return nil, ErrUncertain
	}
	info, e := os.Stat(root)
	r := &Runtime{root, info, cfg, raw, bytes.Clone(public), policy, journal, stager, false}
	r.stager.authenticode = policy.trust
	if e != nil || !r.ready(ctx) {
		_ = r.Close()
		return nil, ErrUncertain
	}
	return r, nil
}
func readRuntimeFile(path string) ([]byte, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, ErrUncertain
	}
	raw, e := io.ReadAll(io.LimitReader(f, 4097))
	ce := f.Close()
	if e != nil || ce != nil || len(raw) > 4096 {
		return nil, ErrUncertain
	}
	return raw, nil
}
func (r *Runtime) ready(ctx context.Context) bool {
	if r.closed || ctx.Err() != nil || privatefs.CheckSystem(r.root) != nil {
		return false
	}
	info, e := os.Stat(r.root)
	if e != nil || !os.SameFile(info, r.info) {
		return false
	}
	entries, e := os.ReadDir(r.root)
	if e != nil || len(entries) != 3 {
		return false
	}
	for _, entry := range entries {
		if entry.Name() != "runtime.json" && entry.Name() != "journal" && entry.Name() != "staging" || privatefs.CheckSystem(filepath.Join(r.root, entry.Name())) != nil {
			return false
		}
	}
	raw, e := readRuntimeFile(filepath.Join(r.root, "runtime.json"))
	if e != nil || !bytes.Equal(raw, r.raw) {
		return false
	}
	r.journal.mu.Lock()
	valid := r.journal.ready()
	binding, _, _, e := r.journal.settings(ctx)
	r.journal.mu.Unlock()
	return valid && e == nil && binding == r.config.Binding
}
func (r *Runtime) Status(ctx context.Context) (Plan, []Staged, error) {
	if !r.ready(ctx) {
		return Plan{}, nil, ErrUncertain
	}
	p, e := r.journal.Status(ctx)
	if e != nil {
		return Plan{}, nil, ErrUncertain
	}
	stages, e := r.stager.Inspect(ctx)
	if e != nil {
		return Plan{}, nil, ErrUncertain
	}
	return p, stages, nil
}
func (r *Runtime) Stage(ctx context.Context, manifest []byte, body io.Reader) (Staged, error) {
	if !r.ready(ctx) {
		return Staged{}, ErrUncertain
	}
	r.journal.mu.Lock()
	_, _, high, e := r.journal.settings(ctx)
	r.journal.mu.Unlock()
	if e != nil {
		return Staged{}, ErrUncertain
	}
	return r.stager.Stage(ctx, manifest, body, high)
}
func (r *Runtime) Publish(ctx context.Context, id uuid.UUID, confirm bool) error {
	if !r.ready(ctx) {
		return ErrUncertain
	}
	if confirm {
		_, e := r.stager.ConfirmPublished(ctx, id)
		return e
	}
	_, e := r.stager.Publish(ctx, id)
	return e
}
func (r *Runtime) controller(ctx context.Context) (runtimeController, error) {
	if !r.ready(ctx) {
		return nil, ErrUncertain
	}
	i := r.config.Installation
	if r.policy.compatible(ctx, i.AgentState, i.InstallationID) != nil {
		return nil, ErrUncertain
	}
	baseline, e := admitWith(ctx, i.BaselineExecutable, i.BaselineManifest, r.public, r.policy.trust)
	if e != nil || baseline.image != r.config.Baseline {
		return nil, ErrUncertain
	}
	images := []AdmittedImage{baseline}
	stages, e := r.stager.Inspect(ctx)
	if e != nil {
		return nil, ErrUncertain
	}
	for _, stage := range stages {
		if stage.Phase == "published" {
			a, err := r.stager.Published(ctx, stage.ID)
			if err != nil {
				return nil, ErrUncertain
			}
			images = append(images, a)
		}
	}
	return r.policy.controller(ctx, i.AgentState, i.InstallationID, images)
}
func (r *Runtime) Prepare(ctx context.Context, id uuid.UUID) (Plan, error) {
	target, e := r.stager.Published(ctx, id)
	if e != nil {
		return Plan{}, ErrUncertain
	}
	c, e := r.controller(ctx)
	if e != nil {
		return Plan{}, ErrUncertain
	}
	p, e := r.journal.Prepare(ctx, c, target.image)
	ce := c.Close()
	if e != nil || ce != nil {
		return Plan{}, ErrUncertain
	}
	return p, nil
}

// Run exposes only explicit existing-journal actions. Health failure does not
// silently choose automatic rollback policy or repeat an uncertain effect.
func (r *Runtime) Run(ctx context.Context, action string) error {
	if action != "apply" && action != "rollback" && action != "reconcile" {
		return ErrUncertain
	}
	c, e := r.controller(ctx)
	if e != nil {
		return ErrUncertain
	}
	switch action {
	case "apply":
		e = r.journal.Apply(ctx, c)
	case "rollback":
		e = r.journal.Rollback(ctx, c)
	case "reconcile":
		e = r.journal.Reconcile(ctx, c)
	}
	ce := c.Close()
	if ce != nil {
		return ErrUncertain
	}
	return e
}
func (r *Runtime) Close() error {
	if r.closed {
		return ErrUncertain
	}
	r.closed = true
	a := r.stager.Close()
	b := r.journal.Close()
	if a != nil || b != nil {
		return ErrUncertain
	}
	return nil
}
