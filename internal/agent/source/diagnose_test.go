package source

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/linxbig/soldcore"
	"github.com/go-sql-driver/mysql"
)

func config() Config {
	return Config{Host: "127.0.0.1", Port: 3306, Database: "gerente", User: "crmf_test_reader", SourceStore: 4, Timezone: "America/Sao_Paulo"}
}
func TestConfigClosed(t *testing.T) {
	b, _ := json.Marshal(config())
	if _, e := ReadConfig(strings.NewReader(string(b))); e != nil {
		t.Fatal(e)
	}
	for _, s := range []string{
		string(b) + "{}",
		strings.Replace(string(b), `"port":3306`, `"port":3306,"port":3307`, 1),
		strings.Replace(string(b), `"port":3306`, `"port":null`, 1),
		strings.Replace(string(b), `"host":"127.0.0.1"`, `"host":"127.0.0.1","HOST":"127.0.0.2"`, 1),
		strings.Replace(string(b), `"user":"crmf_test_reader"`, `"user":"root"`, 1),
		strings.Replace(string(b), `"host":"127.0.0.1"`, `"host":"erp.example.invalid"`, 1),
		strings.Replace(string(b), `"host":"127.0.0.1"`, `"host":"192.0.2.1"`, 1),
		strings.Replace(string(b), `"database":"gerente"`, `"database":"mysql"`, 1),
		strings.Replace(string(b), `"timezone":"America/Sao_Paulo"`, `"timezone":"UTC"`, 1),
		strings.Replace(string(b), `"source_store":4`, `"source_store":0`, 1),
		strings.Replace(string(b), `"port":3306`, `"password":"DO_NOT_ECHO","port":3306`, 1),
		strings.Repeat(" ", 4097),
		`{}`,
		`null`,
	} {
		got, e := ReadConfig(strings.NewReader(s))
		if e != ErrConfig || got != (Config{}) {
			t.Fatal("unsafe config accepted or partial output")
		}
		if strings.Contains(e.Error(), "DO_NOT_ECHO") {
			t.Fatal("secret leaked")
		}
	}
	for _, host := range []string{"::1", "127.0.0.2"} {
		c := config()
		c.Host = host
		if c.Validate() != nil {
			t.Fatal("numeric loopback rejected")
		}
	}
}

type step struct {
	needle string
	cols   []string
	rows   [][]driver.Value
	late   error
}
type scripted struct {
	t         *testing.T
	steps     []step
	at        int
	rollback  error
	execs     []string
	begun     bool
	business  bool
	begins    int
	rollbacks int
	queries   []string
	args      [][]driver.NamedValue
}
type connector struct{ s *scripted }

func (c connector) Connect(context.Context) (driver.Conn, error) { return c.s, nil }
func (c connector) Driver() driver.Driver                        { return unusedDriver{} }

type unusedDriver struct{}

func (unusedDriver) Open(string) (driver.Conn, error)   { return nil, errors.New("unexpected DSN open") }
func (s *scripted) Prepare(string) (driver.Stmt, error) { return nil, errors.New("unexpected prepare") }
func (s *scripted) Close() error                        { return nil }
func (s *scripted) Begin() (driver.Tx, error)           { return nil, errors.New("unexpected begin") }
func (s *scripted) BeginTx(_ context.Context, o driver.TxOptions) (driver.Tx, error) {
	if !o.ReadOnly || o.Isolation != driver.IsolationLevel(sql.LevelRepeatableRead) {
		s.t.Fatal("not RO/RR")
	}
	s.begun = true
	s.begins++
	return s, nil
}
func (s *scripted) Commit() error   { s.t.Fatal("unexpected commit"); return nil }
func (s *scripted) Rollback() error { s.rollbacks++; return s.rollback }
func (s *scripted) ExecContext(_ context.Context, q string, _ []driver.NamedValue) (driver.Result, error) {
	if q != "SET SESSION TRANSACTION READ ONLY" && q != "SET SESSION max_statement_time=5" {
		s.t.Fatal("unexpected source mutation")
	}
	s.execs = append(s.execs, q)
	return driver.RowsAffected(0), nil
}
func (s *scripted) QueryContext(_ context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	s.queries = append(s.queries, q)
	s.args = append(s.args, append([]driver.NamedValue(nil), args...))
	if !strings.HasPrefix(q, "SELECT ") || (!s.business && strings.Contains(strings.ToLower(q), " from gerente.")) {
		s.t.Fatal("diagnostic must not read business rows")
	}
	if s.at >= len(s.steps) {
		s.t.Fatal("extra query")
	}
	v := s.steps[s.at]
	s.at++
	if !strings.Contains(q, v.needle) {
		s.t.Fatalf("unexpected query %s want %s", q, v.needle)
	}
	return &resultRows{v: v}, nil
}

type resultRows struct {
	v step
	i int
}

func (r *resultRows) Columns() []string { return r.v.cols }
func (r *resultRows) Close() error      { return nil }
func (r *resultRows) Next(dst []driver.Value) error {
	if r.i == len(r.v.rows) {
		if r.v.late != nil {
			return r.v.late
		}
		return io.EOF
	}
	copy(dst, r.v.rows[r.i])
	r.i++
	return nil
}
func fixture(t *testing.T) *scripted {
	t.Helper()
	b, e := os.ReadFile("../../../connectors/linxbig/sold-subset/v1/profile.yaml")
	if e != nil {
		t.Fatal(e)
	}
	var v struct{ Source soldcore.SourceMetadata }
	if json.Unmarshal(b, &v) != nil {
		t.Fatal("fixture")
	}
	cols := [][]driver.Value{}
	for _, c := range v.Source.Columns {
		cols = append(cols, []driver.Value{c.Name, c.SQLType, c.Nullable})
	}
	return &scripted{t: t, steps: []step{
		{"CURRENT_USER()", []string{"account", "ro", "isolation", "version", "role"}, [][]driver.Value{{"crmf_test_reader@%", "1", "REPEATABLE-READ", "10.4.34-MariaDB", nil}}, nil},
		{"APPLICABLE_ROLES", []string{"count"}, [][]driver.Value{{int64(0)}}, nil},
		{"USER_PRIVILEGES", []string{"count"}, [][]driver.Value{{int64(0)}}, nil},
		{"SCHEMA_PRIVILEGES", []string{"count"}, [][]driver.Value{{int64(0)}}, nil},
		{"COLUMN_PRIVILEGES", []string{"count"}, [][]driver.Value{{int64(0)}}, nil},
		{"TABLE_PRIVILEGES", []string{"schema", "table", "priv", "grant"}, [][]driver.Value{{"gerente", "movment", "SELECT", "NO"}}, nil},
		{"information_schema.COLUMNS", []string{"name", "type", "nullable"}, cols, nil},
		{"INDEX_NAME='PRIMARY'", []string{"name", "unique", "seq", "column"}, [][]driver.Value{{"PRIMARY", int64(0), int64(1), "filial_id"}, {"PRIMARY", int64(0), int64(2), "movment_id"}}, nil},
		{"INDEX_NAME='filial_id'", []string{"column", "seq", "unique", "type", "subpart"}, [][]driver.Value{{"filial_id", int64(1), int64(1), "BTREE", nil}, {"data_hora", int64(2), int64(1), "BTREE", nil}}, nil},
		{"SELECT ENGINE", []string{"engine"}, [][]driver.Value{{"InnoDB"}}, nil},
	}}
}
func use(s *scripted) func(*mysql.Config) (*sql.DB, error) {
	return func(c *mysql.Config) (*sql.DB, error) {
		if c.Net != "tcp" || c.Addr != "127.0.0.1:3306" || c.ParseTime || c.MultiStatements || c.AllowAllFiles || c.AllowCleartextPasswords || c.InterpolateParams || c.ReadTimeout == 0 || c.Logger == nil || len(c.Params) != 0 {
			s.t.Fatal("unsafe driver options")
		}
		return sql.OpenDB(connector{s}), nil
	}
}
func TestDiagnoseMetadataOnly(t *testing.T) {
	s := fixture(t)
	got, e := diagnose(t.Context(), config(), []byte("synthetic-password"), use(s))
	if e != nil {
		t.Fatal(e)
	}
	if !got.ReadOnly || !got.MetadataVerified || !got.PaginationIndexVerified || got.BusinessRowsRead != 0 || got.ProductionCaptureApproved || s.at != len(s.steps) || !s.begun || len(s.execs) != 2 {
		t.Fatal("incomplete diagnostic")
	}
}
func TestDiagnoseFailuresReturnZero(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*scripted)
		want error
	}{
		{"untested_server_family", func(s *scripted) { s.steps[0].rows[0][3] = "10.11.1-MariaDB" }, ErrSession},
		{"writable", func(s *scripted) { s.steps[0].rows[0][1] = "0" }, ErrSession},
		{"isolation", func(s *scripted) { s.steps[0].rows[0][2] = "READ-COMMITTED" }, ErrSession},
		{"active_role", func(s *scripted) { s.steps[0].rows[0][4] = "writer" }, ErrSession},
		{"latent_role", func(s *scripted) { s.steps[1].rows[0][0] = int64(1) }, ErrPrivileges},
		{"global_grant", func(s *scripted) { s.steps[2].rows[0][0] = int64(1) }, ErrPrivileges},
		{"schema_grant", func(s *scripted) { s.steps[3].rows[0][0] = int64(1) }, ErrPrivileges},
		{"write_grant", func(s *scripted) { s.steps[5].rows[0][2] = "INSERT" }, ErrPrivileges},
		{"extra_table", func(s *scripted) {
			s.steps[5].rows = append(s.steps[5].rows, []driver.Value{"gerente", "other", "SELECT", "NO"})
		}, ErrPrivileges},
		{"column_drift", func(s *scripted) { s.steps[6].rows[0][1] = "bigint(20)" }, ErrMetadata},
		{"metadata_late_error", func(s *scripted) { s.steps[6].late = errors.New("SENSITIVE") }, ErrMetadata},
		{"pk_drift", func(s *scripted) { s.steps[7].rows[0][3] = "movment_id" }, ErrMetadata},
		{"index_drift", func(s *scripted) { s.steps[8].rows[1][0] = "valor_tot" }, ErrMetadata},
		{"engine_drift", func(s *scripted) { s.steps[9].rows[0][0] = "MyISAM" }, ErrMetadata},
		{"rollback", func(s *scripted) { s.rollback = errors.New("SENSITIVE") }, ErrRollback},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := fixture(t)
			tc.edit(s)
			got, e := diagnose(t.Context(), config(), []byte("synthetic-password"), use(s))
			if e != tc.want || !reflect.DeepEqual(got, Report{}) {
				t.Fatal("failure did not return safe error and zero report")
			}
		})
	}
	got, e := diagnose(t.Context(), config(), []byte("SENSITIVE"), func(*mysql.Config) (*sql.DB, error) { return nil, errors.New("SENSITIVE") })
	if e != ErrConnection || got != (Report{}) {
		t.Fatal("connection error leaked")
	}
}

func TestInvalidPasswordCannotOpenSource(t *testing.T) {
	for _, password := range [][]byte{nil, []byte("bad\x00password"), []byte(strings.Repeat("x", 1025))} {
		report, err := diagnose(t.Context(), config(), password, func(*mysql.Config) (*sql.DB, error) {
			t.Fatal("invalid credential reached connector")
			return nil, nil
		})
		if err != ErrConfig || report != (Report{}) {
			t.Fatal("invalid password was accepted")
		}
	}
}
