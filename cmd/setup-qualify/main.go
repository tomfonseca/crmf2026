// Developer/release qualification tool, NOT the customer's installer entry.
// Public file only; publisher pin is compiled from reviewed source, never args.
package main

import (
	"context"
	"fmt"
	"github.com/crmf/crmf/internal/setuppublisher"
	"os"
	"time"
)

func run(args []string) int {
	if len(args) != 2 || args[0] != "--file" || len(args[1]) < 4 || len(args[1]) >= 240 {
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	guard, err := setuppublisher.AdmitWorker(ctx, args[1])
	if err != nil {
		return 1
	}
	if guard.Close() != nil {
		return 1
	}
	fmt.Println("source-pinned-publisher-qualified/v1; operational_acceptance=false")
	return 0
}
func main() { os.Exit(run(os.Args[1:])) }
