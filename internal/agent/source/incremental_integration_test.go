package source

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/linxbig/soldcore"
)

// sourceMariaDBFixture shares the E10 pinned, owned synthetic tmpfs fixture,
// never a configurable ERP or an existing container. The explicit gate lets
// operators run CRMF_AGENT_SOURCE_FIXTURE=1 go test ./internal/agent/source
// -run 'Test(IncrementalMariaDB|CycleMariaDB)$' without a build tag.
func sourceMariaDBFixture(t *testing.T) (Config, []byte, func(string) string) {
	t.Helper()
	if os.Getenv("CRMF_AGENT_SOURCE_FIXTURE") != "1" {
		t.Skip("explicit disposable source fixture not requested")
	}
	const image = "sha256:22edfe1c78349f8cae88bbb5c2873b7e6c515be767c91c691308ce57445806f3"
	token := make([]byte, 12)
	if _, e := rand.Read(token); e != nil {
		t.Fatal("random source unavailable")
	}
	nonce := hex.EncodeToString(token)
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
	cid := docker("", "run", "-d", "--pull=never", "--name", "crmf-agent-incremental-"+nonce, "--label", "crmf.agent.fixture="+nonce, "--restart=no", "--read-only", "--memory=512m", "--cpus=1", "--pids-limit=128", "--tmpfs", "/var/lib/mysql:rw,nosuid,size=256m", "--tmpfs", "/run/mysqld:rw,noexec,nosuid,size=16m", "--tmpfs", "/tmp:rw,noexec,nosuid,size=32m", "-p", "127.0.0.1::3306", "-e", "MYSQL_ALLOW_EMPTY_PASSWORD=1", "-e", "MYSQL_ROOT_HOST=localhost", "-e", "MYSQL_DATABASE=gerente", image, "--innodb-buffer-pool-size=32M", "--innodb-log-file-size=8M", "--skip-log-bin", "--event-scheduler=OFF", "--local-infile=0", "--default-time-zone=-03:00")
	t.Cleanup(func() {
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
		t.Fatal("profile unavailable")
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
	password := []byte(hex.EncodeToString(raw))
	admin("CREATE USER 'crmf_test_reader'@'%' IDENTIFIED BY '" + string(password) + "'; GRANT SELECT ON gerente.movment TO 'crmf_test_reader'@'%';")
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
	return c, password, admin
}

func TestIncrementalMariaDB(t *testing.T) {
	c, password, admin := sourceMariaDBFixture(t)
	if id, e := Probe(t.Context(), c, password); e != nil || id != 0 {
		t.Fatal("empty store probe", e)
	}
	values := []string{}
	for i := 1; i <= 1000; i++ {
		values = append(values, fmt.Sprintf("(4,%d,10,'2026-04-01 10:00:00',1,12.30,NULL,8,'S',NULL,'N',-3)", i))
	}
	admin("INSERT INTO gerente.movment VALUES " + strings.Join(values, ",") + ";")
	_, e := readSource(t.Context(), c, password, openIncremental, func(ctx context.Context, tx *sql.Tx, _ soldcore.SourceMetadata) error {
		rows, e := tx.QueryContext(ctx, "EXPLAIN "+deltaSQL(), c.SourceStore, 800, 200)
		if e != nil {
			return ErrCapture
		}
		defer rows.Close()
		cols, e := rows.Columns()
		if e != nil {
			return ErrCapture
		}
		values := make([]sql.NullString, len(cols))
		dest := make([]any, len(cols))
		for i := range values {
			dest[i] = &values[i]
		}
		count := 0
		for rows.Next() {
			if rows.Scan(dest...) != nil {
				return ErrCapture
			}
			plan := map[string]string{}
			for i, col := range cols {
				plan[col] = values[i].String
			}
			if plan["type"] != "range" || plan["key"] != "PRIMARY" {
				t.Error("expected incremental EXPLAIN type=range key=PRIMARY")
			}
			count++
		}
		if count != 1 || rows.Err() != nil || rows.Close() != nil {
			return ErrCapture
		}
		return nil
	})
	if e != nil {
		t.Fatal("incremental EXPLAIN failed", e)
	}
	delta, e := ReadDelta(t.Context(), c, password, 900, 100, 100)
	if e != nil || len(delta.Rows) != 100 || delta.MaxID != 900 || !delta.Truncated {
		t.Fatal("store 4 incremental TCP delta", e)
	}
	for i, r := range delta.Rows {
		if r.Movement == nil || *r.Movement != strconv.Itoa(801+i) || r.Filial == nil || *r.Filial != "4" {
			t.Fatal("store 4 rows not strictly ordered")
		}
	}
	if id, e := Probe(t.Context(), c, password); e != nil || id != 1000 {
		t.Fatal("probe after delta", e)
	}
	if admin("SELECT COUNT(*) FROM gerente.movment; SELECT @@global.read_only;") != "1000\n0" {
		t.Fatal("incremental reader mutated fixture")
	}
}
