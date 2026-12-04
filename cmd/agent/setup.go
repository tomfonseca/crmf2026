package main

// Simplified store setup: one command turns a pairing code plus the ERP
// password into a paired, running agent. Used by the MSI (deferred custom
// action, as SYSTEM) and by the "Configurar CRMF" shortcut (interactive console).
//
// It only composes primitives that already exist: installer prevalidation
// (non-consuming), source.Diagnose, managed.Create/Pair/RecoverPair and the
// Windows service. It is safe to run again: an existing state is resumed,
// never replaced or deleted.

import (
	"bufio"
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/crmf/crmf/internal/agent/managed"
	"github.com/crmf/crmf/internal/agent/runlog"
	"github.com/crmf/crmf/internal/agent/source"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/crmf/crmf/internal/shared/installprotocol"
	"github.com/crmf/crmf/internal/shared/paircode"
)

// Central origin compiled into the release; overridable with --origin for tests.
var defaultOrigin = "https://api.crmfarma.app.br"

const (
	setupDefaultPort = 3306
	setupDefaultUser = "crmf_leitura"
	setupTimeout     = 4 * time.Minute
)

type setupRequest struct {
	Root     string
	Origin   string
	Code     string
	Password []byte
	Port     uint16
	User     string
}

// setupResult is non-secret and is written to a file the installer shows.
type setupResult struct {
	OK      bool   `json:"ok"`
	Step    string `json:"step"`
	Message string `json:"message"`
	Network string `json:"network,omitempty"`
	Store   string `json:"store,omitempty"`
	At      string `json:"at"`
}

type setupStore interface {
	Status(context.Context) (managed.Status, error)
	Pair(context.Context, string, *x509.CertPool) (managed.Status, error)
	RecoverPair(context.Context, *x509.CertPool) (managed.Status, error)
	Close() error
}

type setupOps struct {
	prevalidate    func(ctx context.Context, origin, code string) (installprotocol.Destination, error)
	diagnose       func(context.Context, source.Config, []byte) (source.Report, error)
	create         func(context.Context, string, managed.Profile, []byte) (setupStore, error)
	open           func(context.Context, string) (setupStore, error)
	exists         func(string) (bool, error)
	serviceRunning func() (bool, error)
	startService   func(context.Context) error
	markConfigured func(network, store string) error
	prepareLogs    func(root string) error
	progress       func(string)
}

func realSetupOps(diagnose func(context.Context, source.Config, []byte) (source.Report, error)) setupOps {
	return setupOps{
		prevalidate: func(ctx context.Context, origin, code string) (installprotocol.Destination, error) {
			c, e := deviceclient.New(deviceclient.Config{Origin: origin})
			if e != nil {
				return installprotocol.Destination{}, e
			}
			defer c.Close()
			return c.PrevalidateInstallation(ctx, code)
		},
		diagnose: diagnose,
		create: func(ctx context.Context, root string, p managed.Profile, pw []byte) (setupStore, error) {
			return managed.Create(ctx, root, p, pw)
		},
		open: func(ctx context.Context, root string) (setupStore, error) {
			return managed.Open(ctx, root)
		},
		exists: func(root string) (bool, error) {
			_, e := os.Lstat(root)
			if e == nil {
				return true, nil
			}
			if errors.Is(e, os.ErrNotExist) {
				return false, nil
			}
			return false, e
		},
		serviceRunning: setupServiceRunning,
		startService:   setupStartService,
		markConfigured: setupMarkConfigured,
		// The service account cannot create the sidecar log folder itself in
		// ProgramData; create it here (elevated) with the service's access.
		prepareLogs: func(root string) error {
			l, e := runlog.Open(runlog.Sidecar(root), runlog.Agent)
			if e != nil {
				return e
			}
			return l.Close()
		},
		progress: func(string) {},
	}
}

// NormalizePairCode accepts lower case, spaces and one dash ("k7qx-29md").
func normalizePairCode(raw string) string {
	r := strings.NewReplacer("-", "", " ", "", "\t", "")
	return strings.ToUpper(r.Replace(strings.TrimSpace(raw)))
}

func setupFail(step, message string) setupResult {
	return setupResult{OK: false, Step: step, Message: message}
}

func erpMessage(e error) string {
	switch {
	case errors.Is(e, source.ErrConfig):
		return "Os dados de acesso ao ERP são inválidos. Confira a porta e o usuário (o servidor precisa ser este computador e o banco, gerente)."
	case errors.Is(e, source.ErrConnection):
		return "Não foi possível entrar no ERP. Confira a senha, a porta e se o banco do ERP está ligado neste computador."
	case errors.Is(e, source.ErrSession), errors.Is(e, source.ErrPrivileges), errors.Is(e, source.ErrRollback):
		return "O usuário do ERP não tem as permissões esperadas. Ele precisa ser somente leitura (SELECT) no banco gerente."
	case errors.Is(e, source.ErrMetadata):
		return "A estrutura do banco do ERP é diferente da esperada por esta versão do agente. Fale com o suporte CRMF."
	default:
		return "Não foi possível testar a conexão com o ERP. Tente de novo; se continuar, fale com o suporte CRMF."
	}
}

// performSetup never returns secrets or raw errors in the result.
func performSetup(ctx context.Context, r setupRequest, ops setupOps) setupResult {
	ok := func(network, store string) setupResult {
		msg := "Loja conectada. O agente está instalado e enviando dados para o CRMF."
		if network == "" {
			msg = "O agente já estava configurado e foi iniciado."
		}
		if ops.markConfigured != nil {
			_ = ops.markConfigured(network, store)
		}
		return setupResult{OK: true, Step: "concluido", Message: msg, Network: network, Store: store}
	}
	start := func(network, store string) setupResult {
		ops.progress("Iniciando o serviço")
		if e := ops.startService(ctx); e != nil {
			return setupFail("servico", "A loja foi pareada, mas o serviço do agente não iniciou. Use Configurar CRMF para tentar de novo ou reinicie o computador.")
		}
		return ok(network, store)
	}

	prepareLogs := func(store setupStore) bool {
		if ops.prepareLogs == nil {
			return true
		}
		ops.progress("Preparando a pasta de registros do serviço")
		if ops.prepareLogs(r.Root) != nil {
			_ = store.Close()
			return false
		}
		return true
	}
	logsFailed := setupFail("servico", "A loja foi pareada, mas não foi possível preparar a pasta de registros do serviço. Fale com o suporte CRMF.")

	if running, e := ops.serviceRunning(); e == nil && running {
		return ok("", "")
	}

	exists, e := ops.exists(r.Root)
	if e != nil {
		return setupFail("estado", "Não foi possível verificar a configuração local do agente. Fale com o suporte CRMF.")
	}
	if exists {
		store, e := ops.open(ctx, r.Root)
		if e != nil {
			return setupFail("estado", "Já existe uma configuração do agente neste computador, mas ela não pôde ser aberta. Fale com o suporte CRMF antes de tentar de novo.")
		}
		status, e := store.Status(ctx)
		if e != nil {
			_ = store.Close()
			return setupFail("estado", "A configuração local do agente não pôde ser lida. Fale com o suporte CRMF.")
		}
		var network, storeName string
		switch status.Phase {
		case "paired":
		case "pair_attempted":
			ops.progress("Confirmando o pareamento com a central")
			if _, e = store.RecoverPair(ctx, nil); e != nil {
				_ = store.Close()
				return setupFail("pareamento", "A central ainda não confirmou o pareamento desta loja. Verifique a internet e tente de novo.")
			}
		case "initialized":
			code := normalizePairCode(r.Code)
			if !paircode.Valid(code) {
				_ = store.Close()
				return setupFail("codigo", "Digite o código de pareamento de 8 caracteres gerado no QG para esta loja.")
			}
			if d, e := ops.prevalidate(ctx, r.Origin, code); e == nil {
				network, storeName = d.NetworkName, d.StoreName
			}
			ops.progress("Pareando com a central")
			if _, e = store.Pair(ctx, code, nil); e != nil {
				_ = store.Close()
				return setupFail("pareamento", "A central não confirmou o pareamento. Tente de novo; se continuar, gere um novo código no QG.")
			}
		default:
			_ = store.Close()
			return setupFail("estado", "A configuração local do agente está em um estado desconhecido. Fale com o suporte CRMF.")
		}
		if !prepareLogs(store) {
			return logsFailed
		}
		if store.Close() != nil {
			return setupFail("estado", "Não foi possível fechar a configuração local do agente. Reinicie o computador e tente de novo.")
		}
		return start(network, storeName)
	}

	code := normalizePairCode(r.Code)
	if !paircode.Valid(code) {
		return setupFail("codigo", "Digite o código de pareamento de 8 caracteres gerado no QG para esta loja.")
	}
	if len(r.Password) == 0 {
		return setupFail("senha", "Digite a senha do usuário do ERP.")
	}
	ops.progress("Validando o código com a central")
	d, e := ops.prevalidate(ctx, r.Origin, code)
	if e != nil {
		switch {
		case errors.Is(e, deviceclient.ErrInstallationCodeRejected):
			return setupFail("codigo", "Código recusado: inválido ou expirado. Gere um novo código no QG.")
		case errors.Is(e, deviceclient.ErrInstallationStoreUnavailable):
			return setupFail("loja", "Loja indisponível para instalação. Consulte o responsável no QG.")
		case errors.Is(e, deviceclient.ErrInstallationPlanUnavailable):
			return setupFail("plano", "Plano indisponível para instalação. Consulte o responsável no QG.")
		case errors.Is(e, deviceclient.ErrInstallationAttemptsLimited):
			return setupFail("tentativas", "Limite de tentativas. Aguarde um minuto antes de tentar novamente.")
		default:
			return setupFail("central", "Central indisponível. Verifique a conexão com a internet e tente novamente mais tarde; isso não significa que o código foi recusado.")
		}
	}
	device := d.DeviceID
	profile := managed.Profile{
		ExpectedDeviceID: &device,
		ExpectedTenantID: d.TenantID,
		ExpectedStoreID:  d.StoreID,
		Origin:           r.Origin,
		Source: source.Config{
			Host:        "127.0.0.1",
			Port:        r.Port,
			Database:    "gerente",
			User:        r.User,
			SourceStore: d.SourceStore,
			Timezone:    d.Timezone,
		},
		IntervalSeconds: int(d.HotInterval),
	}
	ops.progress("Testando a conexão com o ERP")
	if _, e = ops.diagnose(ctx, profile.Source, r.Password); e != nil {
		return setupFail("erp", erpMessage(e))
	}
	ops.progress("Gravando a configuração protegida")
	store, e := ops.create(ctx, r.Root, profile, r.Password)
	if e != nil {
		return setupFail("estado", "Não foi possível gravar a configuração protegida do agente. Fale com o suporte CRMF.")
	}
	ops.progress("Pareando com a central")
	if _, e = store.Pair(ctx, code, nil); e != nil {
		_ = store.Close()
		return setupFail("pareamento", "A central não confirmou o pareamento. Use Configurar CRMF para tentar de novo; se continuar, gere um novo código no QG.")
	}
	if !prepareLogs(store) {
		return logsFailed
	}
	if store.Close() != nil {
		return setupFail("estado", "Não foi possível fechar a configuração local do agente. Reinicie o computador e use Configurar CRMF.")
	}
	return start(d.NetworkName, d.StoreName)
}

func writeSetupResult(path string, r setupResult) error {
	if path == "" {
		return nil
	}
	if e := os.MkdirAll(filepath.Dir(path), 0o755); e != nil {
		return e
	}
	b, e := json.MarshalIndent(r, "", "  ")
	if e != nil {
		return e
	}
	tmp := path + ".tmp"
	if e = os.WriteFile(tmp, append(b, '\n'), 0o644); e != nil {
		return e
	}
	return os.Rename(tmp, path)
}

// splitRawPassword removes "--password-raw=..." and everything after it from
// args. The MSI places it last so that any character (quotes, spaces) in the
// password survives: the value is read verbatim from the raw command line.
func splitRawPassword(args []string, rawCommandLine string) ([]string, []byte, bool) {
	const marker = "--password-raw="
	for i, a := range args {
		if strings.HasPrefix(a, marker) {
			k := strings.Index(rawCommandLine, marker)
			if k < 0 {
				return args[:i], nil, true
			}
			return args[:i], []byte(rawCommandLine[k+len(marker):]), true
		}
	}
	return args, nil, false
}

func runSetup(ctx context.Context, args []string, out, errOut io.Writer, in io.Reader, deps dependencies) int {
	args, rawPassword, fromMSI := splitRawPassword(args, setupRawCommandLine())
	defer clear(rawPassword)
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	root := fs.String("state", "", "")
	origin := fs.String("origin", defaultOrigin, "")
	code := fs.String("code", "", "")
	port := fs.String("port", strconv.Itoa(setupDefaultPort), "")
	user := fs.String("user", setupDefaultUser, "")
	result := fs.String("result", "", "")
	if fs.Parse(args) != nil || fs.NArg() != 0 || *root == "" || !filepath.IsAbs(*root) {
		fmt.Fprintln(errOut, "Uso: agent setup --state <pasta> [--code <código>] [--port 3306] [--user crmf_leitura] [--result <arquivo>]")
		return 2
	}
	p, e := strconv.ParseUint(strings.TrimSpace(*port), 10, 16)
	if strings.TrimSpace(*port) == "" {
		p, e = setupDefaultPort, nil
	}
	if e != nil || p == 0 {
		r := setupFail("erp", "A porta do ERP precisa ser um número entre 1 e 65535.")
		r.At = time.Now().UTC().Format(time.RFC3339)
		_ = writeSetupResult(*result, r)
		fmt.Fprintln(errOut, r.Message)
		return 1
	}
	u := strings.TrimSpace(*user)
	if u == "" {
		u = setupDefaultUser
	}

	interactive := !fromMSI
	if interactive && !setupElevated() {
		if e := setupRelaunchElevated(); e != nil {
			fmt.Fprintln(errOut, "É preciso confirmar como administrador para configurar o agente.")
			return 1
		}
		return 0
	}

	req := setupRequest{Root: *root, Origin: *origin, Code: *code, Password: rawPassword, Port: uint16(p), User: u}
	reader := bufio.NewReader(in)
	if interactive {
		fmt.Fprintln(out, "CRMF — Configuração do agente")
		fmt.Fprintln(out)
		needsInput, _ := setupNeedsInput(*root)
		if needsInput && req.Code == "" {
			fmt.Fprint(out, "Código de pareamento: ")
			line, _ := reader.ReadString('\n')
			req.Code = strings.TrimSpace(line)
			fmt.Fprintf(out, "Porta do ERP [%d]: ", req.Port)
			line, _ = reader.ReadString('\n')
			if v := strings.TrimSpace(line); v != "" {
				n, e := strconv.ParseUint(v, 10, 16)
				if e != nil || n == 0 {
					fmt.Fprintln(errOut, "A porta do ERP precisa ser um número entre 1 e 65535.")
					setupPause(out, reader)
					return 1
				}
				req.Port = uint16(n)
			}
			fmt.Fprintf(out, "Usuário do ERP [%s]: ", req.User)
			line, _ = reader.ReadString('\n')
			if v := strings.TrimSpace(line); v != "" {
				req.User = v
			}
		}
		if needsInput && len(req.Password) == 0 && deps.password != nil {
			pw, e := deps.password()
			if e != nil {
				clear(pw)
				fmt.Fprintln(errOut, "Não foi possível ler a senha. Abra Configurar CRMF pelo menu Iniciar.")
				setupPause(out, reader)
				return 1
			}
			req.Password = pw
		}
	}
	defer clear(req.Password)

	ops := realSetupOps(deps.diagnose)
	if interactive {
		ops.progress = func(s string) { fmt.Fprintln(out, s+"...") }
	}
	ctx, cancel := context.WithTimeout(ctx, setupTimeout)
	defer cancel()
	r := performSetup(ctx, req, ops)
	r.At = time.Now().UTC().Format(time.RFC3339)
	_ = writeSetupResult(*result, r)
	if interactive {
		fmt.Fprintln(out)
		if r.OK && r.Store != "" {
			fmt.Fprintf(out, "Pronto: %s (%s) conectada.\n", r.Store, r.Network)
		} else {
			fmt.Fprintln(out, r.Message)
		}
		setupPause(out, reader)
	}
	if !r.OK {
		return 1
	}
	return 0
}

// setupNeedsInput reports whether code and password will be needed: only for
// a new installation or one that was never paired.
func setupNeedsInput(root string) (bool, error) {
	if running, e := setupServiceRunning(); e == nil && running {
		return false, nil
	}
	_, e := os.Lstat(root)
	if errors.Is(e, os.ErrNotExist) {
		return true, nil
	}
	if e != nil {
		return true, e
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s, e := managed.Open(ctx, root)
	if e != nil {
		return false, e
	}
	st, e := s.Status(ctx)
	_ = s.Close()
	return e == nil && st.Phase == "initialized", nil
}

func setupPause(out io.Writer, reader *bufio.Reader) {
	fmt.Fprintln(out)
	fmt.Fprint(out, "Pressione Enter para fechar.")
	_, _ = reader.ReadString('\n')
}

// runSetupResult shows the last setup result to the person at the installer.
func runSetupResult(args []string, errOut io.Writer) int {
	fs := flag.NewFlagSet("setup-result", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	path := fs.String("result", "", "")
	if fs.Parse(args) != nil || *path == "" {
		return 2
	}
	r := setupResult{OK: false, Message: "O instalador não encontrou o resultado da configuração. Abra Configurar CRMF no menu Iniciar para conectar a loja."}
	if b, e := os.ReadFile(*path); e == nil {
		var got setupResult
		if json.Unmarshal(b, &got) == nil && got.Message != "" {
			if t, e := time.Parse(time.RFC3339, got.At); e == nil && time.Since(t) < 30*time.Minute {
				r = got
			}
		}
	}
	title := "CRMF — Loja conectada"
	text := r.Message
	if r.OK && r.Store != "" {
		text = fmt.Sprintf("%s\n\nRede: %s\nLoja: %s", r.Message, r.Network, r.Store)
	}
	if !r.OK {
		title = "CRMF — Não foi possível conectar a loja"
		text = r.Message + "\n\nOs arquivos do agente ficaram instalados. Para tentar de novo, abra Configurar CRMF no menu Iniciar."
	}
	setupShowMessage(title, text, !r.OK)
	fmt.Fprintln(errOut, text)
	return 0
}
