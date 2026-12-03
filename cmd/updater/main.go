package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
)

var version = "dev"

func main() {
	if len(os.Args) == 2 && os.Args[1] == "version" {
		fmt.Println(version)
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "verify-release" {
		code := verifyRelease(os.Args[2:], os.Stdout)
		if code != 0 {
			fmt.Fprintln(os.Stderr, "Release não confirmada; preserve instalação e estado originais.")
		}
		os.Exit(code)
	}
	if len(os.Args) > 1 && os.Args[1] == "service" {
		code := updaterService(os.Args[2:])
		if code != 0 {
			fmt.Fprintln(os.Stderr, "Serviço updater não confirmado; preserve configuração, journal e binários originais.")
		}
		os.Exit(code)
	}
	if len(os.Args) > 1 && bootstrapAction(os.Args[1]) {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		code := managedBootstrap(ctx, os.Args[1], os.Args[2:], os.Stdout)
		stop()
		if code != 0 {
			fmt.Fprintln(os.Stderr, "Bootstrap do updater não confirmado; preserve identidade e journal. Não repita pareamento ou efeitos incertos.")
		}
		os.Exit(code)
	}
	if len(os.Args) > 1 && managedAction(os.Args[1]) {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		code := managedUpdate(ctx, os.Args[1], os.Args[2:], os.Stdout)
		stop()
		if code != 0 {
			fmt.Fprintln(os.Stderr, "Atualização não confirmada. Preserve configuração, journal, binários e dados originais; consulte o estado sem repetir efeitos incertos.")
		}
		os.Exit(code)
	}
	fmt.Fprintln(os.Stderr, "Uso: updater version | verify-release | init | status | stage-release | publish-release | confirm-published | prepare | apply | rollback | reconcile | service | bootstrap-capabilities | bootstrap-prevalidate | bootstrap-service-observe | bootstrap-effect-intent | bootstrap-effect-claim | bootstrap-effect-resolve | bootstrap-plan-bind-updater|bootstrap-plan-bind-agent|bootstrap-plan-bind-agent-service|bootstrap-service-register|bootstrap-service-start|bootstrap-service-reconcile|bootstrap-agent-readiness|bootstrap-database-test|bootstrap-agent-adopt | bootstrap-agent-observe | bootstrap-init | bootstrap-status | bootstrap-pair | bootstrap-recover-pair | bootstrap-heartbeat | bootstrap-advance | bootstrap-interrupt | bootstrap-resume. Operações assistidas explícitas; consultas stateless não recebem --state. Sem instalação ou OTA automática. Raiz de assinatura somente embutida no build.")
	os.Exit(2)
}
