package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"time"

	"github.com/crmf/crmf/internal/agent/spool"
)

func runSpool(ctx context.Context, args []string, out, errOut io.Writer, deps dependencies) int {
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	root := fs.String("spool", "", "")
	store := fs.Int64("source-store", 0, "")
	var id, digest string
	var confirm bool
	abandoning := args[0] == "spool-abandon"
	if abandoning {
		fs.StringVar(&id, "local-id", "", "")
		fs.StringVar(&digest, "inspection-sha256", "", "")
		fs.BoolVar(&confirm, "confirm-preserve", false, "")
	}
	if fs.Parse(args[1:]) != nil || fs.NArg() != 0 || *root == "" || *store < 1 || *store > math.MaxInt32 || (abandoning && (id == "" || digest == "" || !confirm)) {
		help(errOut)
		return 2
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var result any
	var e error
	if abandoning {
		result, e = deps.abandon(ctx, *root, int32(*store), id, digest)
	} else {
		result, e = deps.inspect(ctx, *root, int32(*store))
	}
	if e != nil {
		fmt.Fprintln(errOut, "Operação local não confirmada. Preserve arquivos/estado; encerre captura ativa, confira identidade/inspeção e não repita alteração incerta. Nenhum acesso ao ERP ou envio foi iniciado.")
		return 1
	}
	if json.NewEncoder(out).Encode(result) != nil {
		fmt.Fprintln(errOut, "Saída local não confirmada; faça nova inspeção antes de alterar o estado.")
		return 1
	}
	return 0
}
func inspectLocal(ctx context.Context, root string, sourceStore int32) (spool.Inspection, error) {
	var zero spool.Inspection
	s, e := spool.Open(ctx, root, sourceStore)
	if e != nil {
		return zero, e
	}
	report, e := s.Inspect(ctx)
	ce := s.Close()
	if e != nil {
		return zero, e
	}
	if ce != nil {
		return zero, ce
	}
	return report, nil
}
func abandonLocal(ctx context.Context, root string, sourceStore int32, id, digest string) (spool.Abandonment, error) {
	var zero spool.Abandonment
	s, e := spool.Open(ctx, root, sourceStore)
	if e != nil {
		return zero, e
	}
	report, e := s.Abandon(ctx, id, digest)
	ce := s.Close()
	if e != nil {
		return zero, e
	}
	if ce != nil {
		return zero, ce
	}
	return report, nil
}
