//go:build windows

package privatefs

import "golang.org/x/sys/windows/svc/eventlog"

func RecoveryEvent() {
	if l, e := eventlog.Open("CRMFAgent"); e == nil {
		_ = l.Warning(103, "etapa spool_abandonar_vazio win32=0; lote reading sem arquivo, linhas ou recibo abandonado; sequência preservada")
		_ = l.Close()
	}
}
