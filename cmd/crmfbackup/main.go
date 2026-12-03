// crmfbackup is operator-only. No server route invokes this process.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/crmf/crmf/internal/backup"
	"golang.org/x/crypto/ssh"
)

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "backup operation failed; inspect artifacts before retry")
		os.Exit(1)
	}
}
func run(ctx context.Context, args []string, out io.Writer) error {
	if len(args) == 0 || (args[0] != "probe" && args[0] != "create") {
		return errors.New("usage: crmfbackup probe|create")
	}
	flags := flag.NewFlagSet("backup", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	directory := flags.String("directory", "", "existing private artifact directory")
	recipientFile := flags.String("recipient-file", "", "public recipient file")
	fingerprint := flags.String("recipient-fingerprint", "", "pinned public SSH fingerprint")
	kind := flags.String("kind", "", "control or analytics database")
	limit := flags.Int64("max-bytes", 1<<30, "ciphertext disk budget per artifact")
	if flags.Parse(args[1:]) != nil || flags.NArg() != 0 {
		return backup.ErrUnavailable
	}
	f, err := os.Open(*recipientFile)
	if err != nil {
		return backup.ErrUnavailable
	}
	public, err := io.ReadAll(io.LimitReader(f, 8193))
	_ = f.Close()
	if err != nil || len(public) > 8192 {
		return backup.ErrUnavailable
	}
	key, _, options, rest, err := ssh.ParseAuthorizedKey(public)
	if err != nil || key.Type() != ssh.KeyAlgoED25519 || len(options) != 0 || len(strings.TrimSpace(string(rest))) != 0 || ssh.FingerprintSHA256(key) != *fingerprint {
		return backup.ErrUnavailable
	}
	store, err := backup.NewStore(*directory, *limit)
	if err != nil {
		return err
	}
	var produce backup.Producer
	if args[0] == "probe" {
		if *kind != "" {
			return backup.ErrUnavailable
		}
		*kind = "recovery-probe"
		produce = func(_ context.Context, w io.Writer) error {
			_, err := io.WriteString(w, backup.ProbePayload)
			return err
		}
	} else {
		if *kind != "control" && *kind != "analytics" {
			return backup.ErrUnavailable
		}
		environment, err := dumpEnvironment(os.Getenv)
		if err != nil {
			return err
		}
		executable, err := exec.LookPath("pg_dump")
		if err != nil {
			return backup.ErrUnavailable
		}
		produce = func(ctx context.Context, w io.Writer) error {
			command := exec.CommandContext(ctx, executable, "--format=custom", "--no-password", "--dbname=service=crmf_backup_"+*kind)
			command.Env = environment
			command.Stdout = w
			command.Stderr = io.Discard
			command.WaitDelay = 5 * time.Second
			return command.Run()
		}
	}
	bounded, cancel := context.WithTimeout(ctx, 20*time.Minute)
	defer cancel()
	manifest, err := store.Create(bounded, *kind, string(public), produce)
	if err != nil {
		return err
	}
	// Reopen and verify committed ciphertext before acknowledging success.
	_, verified, err := store.Open(bounded, manifest.ID)
	if err != nil {
		return err
	}
	_ = verified.Close()
	return json.NewEncoder(out).Encode(manifest)
}

// libpq receives only dedicated service/pass files, never a URI/password in argv
// or inherited PGOPTIONS/PGPASSWORD. No child stderr (possibly sensitive) is logged.
func dumpEnvironment(lookup func(string) string) ([]string, error) {
	if runtime.GOOS != "linux" {
		return nil, backup.ErrUnavailable
	}
	environment := []string{}
	for _, name := range []string{"PATH", "SYSTEMROOT", "WINDIR", "TMP", "TEMP", "TMPDIR"} {
		if value := lookup(name); value != "" {
			environment = append(environment, name+"="+value)
		}
	}
	for _, name := range []string{"PGSERVICEFILE", "PGPASSFILE"} {
		path := lookup(name)
		if !filepath.IsAbs(path) {
			return nil, backup.ErrUnavailable
		}
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
			return nil, backup.ErrUnavailable
		}
		environment = append(environment, name+"="+path)
	}
	return environment, nil
}
