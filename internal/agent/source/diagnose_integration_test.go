//go:build integration

package source

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/crmf/crmf/internal/agent/spool"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/linxbig/soldcore"
)

// This test creates ONLY its own in-memory synthetic MariaDB. No configurable
// database, existing container, host datadir, real credential or real ERP rows.
func TestMariaDBDiagnosticTCP(t *testing.T) {
	if os.Getenv("CRMF_AGENT_SOURCE_FIXTURE") != "1" {
		t.Skip("explicit disposable source fixture not requested")
	}
	const image = "sha256:22edfe1c78349f8cae88bbb5c2873b7e6c515be767c91c691308ce57445806f3"
	token := make([]byte, 12)
	if _, e := rand.Read(token); e != nil {
		t.Fatal("random source unavailable")
	}
	nonce := hex.EncodeToString(token)
	name := "crmf-agent-diag-" + nonce
	docker := func(input string, args ...string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "docker", args...)
		cmd.Stdin = strings.NewReader(input)
		out, e := cmd.Output()
		if e != nil {
			t.Fatal("disposable fixture command failed; command/input/stderr intentionally redacted")
		}
		return strings.TrimSpace(string(out))
	}
	docker("", "image", "inspect", image)
	cid := docker("", "run", "-d", "--pull=never", "--name", name, "--label", "crmf.agent.fixture="+nonce, "--restart=no", "--read-only", "--memory=512m", "--cpus=1", "--pids-limit=128", "--tmpfs", "/var/lib/mysql:rw,nosuid,size=256m", "--tmpfs", "/run/mysqld:rw,noexec,nosuid,size=16m", "--tmpfs", "/tmp:rw,noexec,nosuid,size=32m", "-p", "127.0.0.1::3306", "-e", "MYSQL_ALLOW_EMPTY_PASSWORD=1", "-e", "MYSQL_ROOT_HOST=localhost", "-e", "MYSQL_DATABASE=gerente", image, "--innodb-buffer-pool-size=32M", "--innodb-log-file-size=8M", "--skip-log-bin", "--event-scheduler=OFF", "--local-infile=0", "--default-time-zone=-03:00")
	pin := func() {
		t.Helper()
		var rows []struct {
			ID     string `json:"Id"`
			Image  string
			Config struct{ Labels map[string]string }
			Mounts []struct{ Type string }
		}
		if json.Unmarshal([]byte(docker("", "inspect", cid)), &rows) != nil || len(rows) != 1 || rows[0].ID != cid || rows[0].Image != image || rows[0].Config.Labels["crmf.agent.fixture"] != nonce {
			t.Fatal("fixture identity mismatch")
		}
		for _, m := range rows[0].Mounts {
			if m.Type != "tmpfs" {
				t.Fatal("unexpected persistent fixture mount")
			}
		}
	}
	t.Cleanup(func() {
		// Independent fixed identity check before deleting only this synthetic tmpfs.
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{index .Config.Labels \"crmf.agent.fixture\"}}", cid)
		b, e := cmd.Output()
		if e != nil || strings.TrimSpace(string(b)) != nonce {
			t.Error("fixture preserved: cleanup identity unconfirmed")
			return
		}
		if exec.CommandContext(ctx, "docker", "rm", "-f", cid).Run() != nil {
			t.Error("fixture cleanup unconfirmed")
		}
	})
	pin()
	ready := false
	for i := 0; i < 60; i++ {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		cmd := exec.CommandContext(ctx, "docker", "exec", cid, "sh", "-c", `test "$(cat /proc/1/comm)" = mysqld && mysqladmin --protocol=socket --user=root ping --silent`)
		e := cmd.Run()
		cancel()
		if e == nil {
			ready = true
			break
		}
		time.Sleep(time.Second)
	}
	if !ready {
		t.Fatal("disposable MariaDB readiness unavailable")
	}
	admin := func(q string) string {
		t.Helper()
		pin()
		return docker(q, "exec", "-i", "--user", "0:0", cid, "mysql", "--protocol=socket", "--user=root", "--batch", "--skip-column-names")
	}
	b, e := os.ReadFile("../../../connectors/linxbig/sold-subset/v1/profile.yaml")
	if e != nil {
		t.Fatal(e)
	}
	var profile struct{ Source soldcore.SourceMetadata }
	if json.Unmarshal(b, &profile) != nil {
		t.Fatal("profile")
	}
	declarations := []string{}
	for _, c := range profile.Source.Columns {
		nullable := " NOT NULL"
		if c.Nullable == "YES" {
			nullable = " NULL"
		}
		declarations = append(declarations, "`"+c.Name+"` "+c.SQLType+nullable)
	}
	admin("CREATE TABLE gerente.movment (" + strings.Join(declarations, ",") + ", PRIMARY KEY(filial_id,movment_id), KEY filial_id(filial_id,data_hora)) ENGINE=InnoDB;")
	raw := make([]byte, 32)
	if _, e = rand.Read(raw); e != nil {
		t.Fatal("random password unavailable")
	}
	password := hex.EncodeToString(raw)
	admin("CREATE USER 'crmf_test_reader'@'%' IDENTIFIED BY '" + password + "'; GRANT SELECT ON gerente.movment TO 'crmf_test_reader'@'%';")
	var network []struct {
		NetworkSettings struct {
			Ports map[string][]struct{ HostIP, HostPort string }
		}
	}
	if json.Unmarshal([]byte(docker("", "inspect", cid)), &network) != nil || len(network) != 1 {
		t.Fatal("fixture port")
	}
	ports := network[0].NetworkSettings.Ports["3306/tcp"]
	if len(ports) != 1 || ports[0].HostIP != "127.0.0.1" {
		t.Fatal("non-loopback fixture port")
	}
	port, e := strconv.ParseUint(ports[0].HostPort, 10, 16)
	if e != nil {
		t.Fatal("fixture port")
	}
	c := config()
	c.Port = uint16(port)
	got, e := Diagnose(t.Context(), c, []byte(password))
	if e != nil || !got.MetadataVerified || !got.LeastPrivilege || got.BusinessRowsRead != 0 || got.ProductionCaptureApproved {
		t.Fatalf("native TCP diagnostic failed: %v", e)
	}
	// Clock fixture timezone was pinned at creation, not SET by the probe.
	clock, e := ProbeClock(t.Context(), c, []byte(password))
	if e != nil || !clock.ReadOnly || clock.LocalDate != clock.LocalTime[:10] || clock.BusinessRowsRead != 0 || clock.CaptureAuthorized {
		t.Fatal("native source clock failed", e)
	}
	if admin("SELECT @@global.time_zone") != "-03:00" {
		t.Fatal("probe changed synthetic global timezone")
	}
	// The ERP may remain globally writable; only the diagnostic's session is RO.
	if admin("SELECT @@global.read_only; SELECT COUNT(*) FROM gerente.movment;") != "0\n0" {
		t.Fatal("global settings or synthetic business rows changed")
	}
	// Seed only this owned synthetic tmpfs, then capture through the same native
	// Windows TCP path. Unsupported operations and SQL NULLs must remain raw.
	values := []string{}
	for i := 1; i <= 201; i++ {
		values = append(values, fmt.Sprintf("(4,%d,10,'2026-04-01 10:00:00',1,12.30,NULL,8,'S',NULL,'N',-3)", i))
	}
	admin("INSERT INTO gerente.movment VALUES " + strings.Join(values, ",") + ";")
	local, e := spool.Create(t.Context(), filepath.Join(t.TempDir(), "spool"), 4)
	if e != nil {
		t.Fatal(e)
	}
	defer local.Close()
	receipt, e := CaptureLocal(t.Context(), c, []byte(password), "2026-04-01", local)
	if e != nil || receipt.Rows != 201 || !receipt.LocalOnly {
		t.Fatal("bounded TCP capture failed", e)
	}
	if _, _, e = local.ReadReady(t.Context(), receipt.ID); e != nil {
		t.Fatal("durable raw artifact failed verification", e)
	}
	// Retire a synthetic incomplete local attempt, then read all 201 source rows
	// AGAIN with a new identity/transaction; no page/cursor adoption is possible.
	partial, e := local.Begin(t.Context(), "2026-04-01")
	if e != nil || partial.Stop() != nil {
		t.Fatal("incomplete local fixture")
	}
	observed, e := local.Inspect(t.Context())
	if e != nil || len(observed.Lots) != 2 {
		t.Fatal("local inspection", e)
	}
	pending := observed.Lots[1]
	if _, e = local.Abandon(t.Context(), pending.ID, pending.AbandonToken); e != nil {
		t.Fatal("explicit abandonment", e)
	}
	next, e := CaptureLocal(t.Context(), c, []byte(password), "2026-04-01", local)
	if e != nil || next.Rows != 201 || next.ID == receipt.ID || next.ID == pending.ID || next.Sequence <= pending.Sequence {
		t.Fatal("fresh TCP snapshot after abandonment", e)
	}
	admin("GRANT INSERT ON gerente.movment TO 'crmf_test_reader'@'%';")
	if report, err := Diagnose(t.Context(), c, []byte(password)); err != ErrPrivileges || report != (Report{}) {
		t.Fatal("write-capable source account accepted")
	}
	admin("REVOKE INSERT ON gerente.movment FROM 'crmf_test_reader'@'%'; ALTER TABLE gerente.movment MODIFY quanti_uni bigint(20) NOT NULL;")
	if report, err := Diagnose(t.Context(), c, []byte(password)); err != ErrMetadata || report != (Report{}) {
		t.Fatal("catalog drift accepted")
	}
}
