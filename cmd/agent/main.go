package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"

	"github.com/crmf/crmf/internal/agent/source"
	"github.com/crmf/crmf/internal/agent/spool"
	"golang.org/x/term"
)

var version = "dev"

type dependencies struct {
	config          func(string) (source.Config, error)
	password        func() ([]byte, error)
	setupInput      func(byte) ([]byte, error)
	diagnose        func(context.Context, source.Config, []byte) (source.Report, error)
	capture         func(context.Context, source.Config, []byte, string, string) (spool.Receipt, error)
	captureExisting func(context.Context, source.Config, []byte, string, string) (spool.Receipt, error)
	inspect         func(context.Context, string, int32) (spool.Inspection, error)
	abandon         func(context.Context, string, int32, string, string) (spool.Abandonment, error)
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr, dependencies{config: loadConfig, password: terminalPassword, setupInput: inheritedSetupInput, diagnose: source.Diagnose, capture: captureNewLocal, captureExisting: captureExistingLocal, inspect: inspectLocal, abandon: abandonLocal})
	if code != 0 {
		os.Exit(code)
	}
}
func help(w io.Writer) {
	fmt.Fprintln(w, "Uso: agent setup --state <pasta> [--code <código>] [--port 3306] [--user crmf_leitura]   (configura, pareia e inicia o serviço)")
	fmt.Fprintln(w, "     agent version | agent diagnose --config <arquivo.json>")
	fmt.Fprintln(w, "     agent capture-local --config <arquivo.json> --day AAAA-MM-DD --spool-new <pasta-nova-privada>")
	fmt.Fprintln(w, "     agent capture-local --config <arquivo.json> --day AAAA-MM-DD --spool-existing <pasta-verificada>")
	fmt.Fprintln(w, "     agent spool-inspect --spool <pasta> --source-store <numero>")
	fmt.Fprintln(w, "     agent spool-abandon --spool <pasta> --source-store <numero> --local-id <id> --inspection-sha256 <digest> --confirm-preserve")
	fmt.Fprintln(w, "diagnose: somente metadata. capture-local: laboratório local, até 1000 linhas brutas/dia; não é coleta de produção, cobertura ou envio. Não retoma páginas/IDs de capturas interrompidas; pasta existente só com --spool-existing.")
	fmt.Fprintln(w, "     agent init --profile <perfil.json> --state <pasta-nova> | agent pair --state <pasta>")
	fmt.Fprintln(w, "     agent agent-status|pair-recover|queue-once --state <pasta>")
	fmt.Fprintln(w, "     agent capture-send --state <pasta> --day AAAA-MM-DD --track hot|cold --connector <rotulo-local>")
	fmt.Fprintln(w, "     agent transfer-prepare --state <pasta> --local-id <id> --track hot|cold --connector <rotulo-local>")
	fmt.Fprintln(w, "     agent transfer-send|transfer-reconcile|transfer-upload-reserved|transfer-complete --state <pasta> --local-id <id>")
	fmt.Fprintln(w, "Senha/código no terminal sem eco ou protocolo local explícito pipe-v1 de setup; nunca use flags ou ambiente para segredos. Recibo bruto não autoriza apagar arquivos ou carga analítica.")
}
func run(ctx context.Context, args []string, out, errOut io.Writer, deps dependencies) int {
	if len(args) > 0 && (args[0] == "setup-input-capabilities" || args[0] == "setup-input-check") {
		return setupInputCommand(args, out, deps)
	}
	if len(args) == 1 && args[0] == "version" {
		fmt.Fprintln(out, version)
		return 0
	}
	if len(args) == 1 && (args[0] == "help" || args[0] == "--help") {
		help(out)
		return 0
	}
	if len(args) > 0 && args[0] == "setup" {
		return runSetup(ctx, args[1:], out, errOut, os.Stdin, deps)
	}
	if len(args) == 1 && args[0] == "setup-service-recovery" {
		return setupServiceRecovery()
	}
	if len(args) > 0 && args[0] == "setup-logs" {
		return runSetupLogs(args[1:])
	}
	if len(args) > 0 && args[0] == "setup-result" {
		return runSetupResult(args[1:], errOut)
	}
	if len(args) > 0 && isManaged(args[0]) {
		return runManaged(ctx, args, out, errOut, deps)
	}
	if len(args) > 0 && (args[0] == "spool-inspect" || args[0] == "spool-abandon") {
		return runSpool(ctx, args, out, errOut, deps)
	}
	if len(args) == 0 || (args[0] != "diagnose" && args[0] != "capture-local") {
		help(errOut)
		return 2
	}
	capturing := args[0] == "capture-local"
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	path := fs.String("config", "", "")
	var day, root, existingRoot string
	if capturing {
		fs.StringVar(&day, "day", "", "")
		fs.StringVar(&root, "spool-new", "", "")
		fs.StringVar(&existingRoot, "spool-existing", "", "")
	}
	if fs.Parse(args[1:]) != nil || *path == "" || fs.NArg() != 0 || (capturing && (day == "" || (root == "") == (existingRoot == ""))) {
		help(errOut)
		return 2
	}
	c, e := deps.config(*path)
	if e != nil {
		fmt.Fprintln(errOut, "Configuração da origem inválida; nenhum acesso ao banco foi iniciado.")
		return 2
	}
	if capturing {
		fmt.Fprintln(errOut, "Modo local experimental: grava bruto em pasta privada, sem envio. Use somente origem e dia autorizados.")
	}
	pw, e := deps.password()
	if e != nil {
		clear(pw)
		fmt.Fprintln(errOut, "Digite a senha em um terminal nativo interativo (PowerShell), sem redirecionamento.")
		return 2
	}
	defer clear(pw)
	if capturing {
		runCapture := deps.capture
		if existingRoot != "" {
			root = existingRoot
			runCapture = deps.captureExisting
		}
		receipt, err := runCapture(ctx, c, pw, day, root)
		if err != nil {
			fmt.Fprintln(errOut, "Captura local não confirmada. Preserve a pasta e a origem; não apague estado nem retome cursores. Nenhum envio foi iniciado.")
			return 1
		}
		if json.NewEncoder(out).Encode(receipt) != nil {
			fmt.Fprintln(errOut, "Saída do recibo não confirmada; preserve a pasta e inspecione antes de repetir.")
			return 1
		}
		return 0
	}
	report, e := deps.diagnose(ctx, c, pw)
	if e != nil {
		// Do not log paths, endpoints, driver errors, DSNs or credentials.
		fmt.Fprintln(errOut, "Diagnóstico não confirmado. Confira conectividade, usuário SELECT restrito, sessão e perfil de metadata; nenhum dado foi coletado.")
		return 1
	}
	if json.NewEncoder(out).Encode(report) != nil {
		return 1
	}
	return 0
}
func captureNewLocal(ctx context.Context, c source.Config, pw []byte, day, root string) (spool.Receipt, error) {
	return captureStoredLocal(ctx, c, pw, day, root, spool.Create)
}
func captureExistingLocal(ctx context.Context, c source.Config, pw []byte, day, root string) (spool.Receipt, error) {
	return captureStoredLocal(ctx, c, pw, day, root, spool.Open)
}
func captureStoredLocal(ctx context.Context, c source.Config, pw []byte, day, root string, open func(context.Context, string, int32) (*spool.Store, error)) (spool.Receipt, error) {
	var zero spool.Receipt
	if c.Validate() != nil {
		return zero, source.ErrConfig
	}
	local, e := open(ctx, root, c.SourceStore)
	if e != nil {
		return zero, e
	}
	receipt, e := source.CaptureLocal(ctx, c, pw, day, local)
	closeErr := local.Close()
	if e != nil {
		return zero, e
	}
	if closeErr != nil {
		return zero, closeErr
	}
	return receipt, nil
}
func loadConfig(path string) (source.Config, error) {
	f, e := os.Open(path)
	if e != nil {
		return source.Config{}, source.ErrConfig
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() > 4096 {
		return source.Config{}, source.ErrConfig
	}
	return source.ReadConfig(f)
}
func terminalPassword() ([]byte, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return nil, source.ErrConfig
	}
	fmt.Fprint(os.Stderr, "Senha do usuário MariaDB somente leitura: ")
	pw, e := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	return pw, e
}
