// Package source provides bounded Linx diagnostics and a local-only raw capture
// adapter. It does not persist credentials, grant access or authorize loads.
package source

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/crmf/crmf/internal/linxbig/soldcore"
	"github.com/crmf/crmf/internal/linxbig/soldmap"
	"github.com/go-sql-driver/mysql"
)

// Config contains no password or DSN. This first diagnostic supports numeric
// loopback TCP only. Remote ERP connections require a separately approved TLS path.
type Config struct {
	Host        string `json:"host"`
	Port        uint16 `json:"port"`
	Database    string `json:"database"`
	User        string `json:"user"`
	SourceStore int32  `json:"source_store"`
	Timezone    string `json:"timezone"`
}

var (
	ErrConfig     = errors.New("agent source configuration invalid")
	ErrConnection = errors.New("agent source connection unavailable")
	ErrSession    = errors.New("agent source readonly session unconfirmed")
	ErrPrivileges = errors.New("agent source least privilege account unconfirmed")
	ErrMetadata   = errors.New("agent source metadata outside candidate profile")
	ErrRollback   = errors.New("agent source transaction closure unconfirmed")
)

func (c Config) Validate() error {
	addr, e := netip.ParseAddr(c.Host)
	if e != nil || !addr.IsLoopback() || c.Port == 0 || c.Database != "gerente" || c.SourceStore <= 0 || c.Timezone != "America/Sao_Paulo" || !regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,31}$`).MatchString(c.User) {
		return ErrConfig
	}
	switch strings.ToLower(c.User) {
	case "root", "mysql", "mariadb", "admin":
		return ErrConfig
	}
	return nil
}

// ReadConfig rejects oversized files, unknown/duplicate/missing fields, nulls,
// trailing documents and embedded secrets, without echoing input or decoder errors.
func ReadConfig(r io.Reader) (Config, error) {
	var zero Config
	b, e := io.ReadAll(io.LimitReader(r, 4097))
	if e != nil || len(b) > 4096 {
		return zero, ErrConfig
	}
	d := json.NewDecoder(bytes.NewReader(b))
	tok, e := d.Token()
	if e != nil || tok != json.Delim('{') {
		return zero, ErrConfig
	}
	seen := map[string]bool{}
	for d.More() {
		t, err := d.Token()
		if err != nil {
			return zero, ErrConfig
		}
		k, ok := t.(string)
		if !ok || seen[k] {
			return zero, ErrConfig
		}
		seen[k] = true
		var raw json.RawMessage
		if d.Decode(&raw) != nil || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return zero, ErrConfig
		}
	}
	if _, e = d.Token(); e != nil {
		return zero, ErrConfig
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return zero, ErrConfig
	}
	if len(seen) != 6 {
		return zero, ErrConfig
	}
	for _, k := range []string{"host", "port", "database", "user", "source_store", "timezone"} {
		if !seen[k] {
			return zero, ErrConfig
		}
	}
	d = json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	var c Config
	if d.Decode(&c) != nil || c.Validate() != nil {
		return zero, ErrConfig
	}
	return c, nil
}

type Report struct {
	Scope                     string `json:"scope"`
	Engine                    string `json:"engine"`
	ReadOnly                  bool   `json:"read_only"`
	Isolation                 string `json:"isolation"`
	LeastPrivilege            bool   `json:"least_privilege"`
	MetadataVerified          bool   `json:"metadata_verified"`
	PaginationIndexVerified   bool   `json:"pagination_index_verified"`
	CandidateMapper           string `json:"candidate_mapper"`
	BusinessRowsRead          int    `json:"business_rows_read"`
	ProductionCaptureApproved bool   `json:"production_capture_approved"`
}

type silentLogger struct{}

func (silentLogger) Print(...any) {}

// Diagnose uses a dedicated, bounded connection, with no generic DSN,
// application retries, business row SELECT, global SET, DDL or DML.
// Errors deliberately exclude driver messages.
// Password is borrowed for this call; the caller owns clearing its input buffer.
func Diagnose(ctx context.Context, c Config, password []byte) (Report, error) {
	return diagnose(ctx, c, password, func(mc *mysql.Config) (*sql.DB, error) {
		connector, e := mysql.NewConnector(mc)
		if e != nil {
			return nil, e
		}
		return sql.OpenDB(connector), nil
	})
}
func diagnose(ctx context.Context, c Config, password []byte, open func(*mysql.Config) (*sql.DB, error)) (Report, error) {
	return readSource(ctx, c, password, open, nil)
}
func readSource(ctx context.Context, c Config, password []byte, open func(*mysql.Config) (*sql.DB, error), consume func(context.Context, *sql.Tx, soldcore.SourceMetadata) error) (Report, error) {
	var zero Report
	if c.Validate() != nil || len(password) == 0 || len(password) > 1024 || bytes.IndexByte(password, 0) >= 0 {
		return zero, ErrConfig
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	mc := mysql.NewConfig()
	mc.User = c.User
	mc.Passwd = string(password)
	mc.Net = "tcp"
	mc.Addr = net.JoinHostPort(c.Host, strconv.Itoa(int(c.Port)))
	mc.DBName = c.Database
	mc.Logger = silentLogger{}
	mc.Timeout = 3 * time.Second
	mc.ReadTimeout = 8 * time.Second
	mc.WriteTimeout = 3 * time.Second
	// NewConnector takes a Config directly: charset is a driver option, not
	// a server system variable in Params (which would issue SET charset=...).
	if mc.Apply(mysql.Charset("utf8mb4", "")) != nil {
		return zero, ErrConfig
	}
	db, e := open(mc)
	if e != nil {
		return zero, ErrConnection
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(0)
	conn, e := db.Conn(ctx)
	if e != nil {
		return zero, ErrConnection
	}
	defer conn.Close()
	if _, e = conn.ExecContext(ctx, "SET SESSION TRANSACTION READ ONLY"); e != nil {
		return zero, ErrSession
	}
	tx, e := conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if e != nil {
		return zero, ErrSession
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, "SET SESSION max_statement_time=5"); e != nil {
		return zero, ErrSession
	}
	var account, readonly, isolation, version string
	var role sql.NullString
	e = tx.QueryRowContext(ctx, "SELECT CURRENT_USER(),@@tx_read_only,@@tx_isolation,VERSION(),CURRENT_ROLE() LIMIT 1").Scan(&account, &readonly, &isolation, &version, &role)
	if e != nil || readonly != "1" || isolation != "REPEATABLE-READ" || !strings.HasPrefix(version, "10.4.") || !strings.Contains(version, "MariaDB") || len(version) > 128 || (role.Valid && role.String != "" && role.String != "NONE") {
		return zero, ErrSession
	}
	parts := strings.Split(account, "@")
	if len(parts) != 2 || parts[0] != c.User || parts[1] == "" || strings.ContainsAny(parts[1], "'\r\n") {
		return zero, ErrPrivileges
	}
	grantee := "'" + parts[0] + "'@'" + parts[1] + "'"
	if checkPrivileges(ctx, tx, grantee) != nil {
		return zero, ErrPrivileges
	}
	md, e := metadata(ctx, tx)
	if e != nil {
		return zero, ErrMetadata
	}
	if _, e = soldmap.New(c.SourceStore, c.Timezone, md); e != nil {
		return zero, ErrMetadata
	}
	if checkIndex(ctx, tx) != nil {
		return zero, ErrMetadata
	}
	var engine string
	if tx.QueryRowContext(ctx, "SELECT ENGINE FROM information_schema.TABLES WHERE TABLE_SCHEMA='gerente' AND TABLE_NAME='movment' AND TABLE_TYPE='BASE TABLE' LIMIT 1").Scan(&engine) != nil || engine != "InnoDB" {
		return zero, ErrMetadata
	}
	if consume != nil {
		if e = consume(ctx, tx, md); e != nil {
			return zero, e
		}
	}
	if e = tx.Rollback(); e != nil || ctx.Err() != nil {
		return zero, ErrRollback
	}
	return Report{Scope: "connection_metadata_only", Engine: "MariaDB", ReadOnly: true, Isolation: "REPEATABLE-READ", LeastPrivilege: true, MetadataVerified: true, PaginationIndexVerified: true, CandidateMapper: soldmap.Version}, nil
}

func checkPrivileges(ctx context.Context, tx *sql.Tx, grantee string) error {
	var roles int
	if tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.APPLICABLE_ROLES").Scan(&roles) != nil || roles != 0 {
		return ErrPrivileges
	}
	for _, q := range []string{
		"SELECT COUNT(*) FROM information_schema.USER_PRIVILEGES WHERE GRANTEE=? AND (PRIVILEGE_TYPE<>'USAGE' OR IS_GRANTABLE<>'NO')",
		"SELECT COUNT(*) FROM information_schema.SCHEMA_PRIVILEGES WHERE GRANTEE=?",
		"SELECT COUNT(*) FROM information_schema.COLUMN_PRIVILEGES WHERE GRANTEE=?",
	} {
		var n int
		if tx.QueryRowContext(ctx, q, grantee).Scan(&n) != nil || n != 0 {
			return ErrPrivileges
		}
	}
	rows, e := tx.QueryContext(ctx, "SELECT TABLE_SCHEMA,TABLE_NAME,PRIVILEGE_TYPE,IS_GRANTABLE FROM information_schema.TABLE_PRIVILEGES WHERE GRANTEE=? LIMIT 2", grantee)
	if e != nil {
		return ErrPrivileges
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var schema, table, priv, grant string
		if rows.Scan(&schema, &table, &priv, &grant) != nil || schema != "gerente" || table != "movment" || priv != "SELECT" || grant != "NO" {
			return ErrPrivileges
		}
		count++
	}
	if rows.Err() != nil || rows.Close() != nil || count != 1 {
		return ErrPrivileges
	}
	return nil
}
func projection() []string {
	return []string{"filial_id", "movment_id", "numlanc", "data_hora", "quanti_uni", "preco_cad", "valor_tot", "oper", "E_S", "apagado", "cancelado", "produto_id"}
}
func metadata(ctx context.Context, tx *sql.Tx) (soldcore.SourceMetadata, error) {
	md := soldcore.SourceMetadata{Database: "gerente", Table: "movment"}
	quoted := []string{}
	for _, n := range projection() {
		quoted = append(quoted, "'"+n+"'")
	}
	rows, e := tx.QueryContext(ctx, "SELECT COLUMN_NAME,COLUMN_TYPE,IS_NULLABLE FROM information_schema.COLUMNS WHERE TABLE_SCHEMA='gerente' AND TABLE_NAME='movment' AND COLUMN_NAME IN ("+strings.Join(quoted, ",")+") ORDER BY ORDINAL_POSITION LIMIT 13")
	if e != nil {
		return md, e
	}
	cols := map[string]soldcore.SourceColumn{}
	for rows.Next() {
		var c soldcore.SourceColumn
		if e = rows.Scan(&c.Name, &c.SQLType, &c.Nullable); e != nil {
			_ = rows.Close()
			return md, e
		}
		if _, ok := cols[c.Name]; ok {
			_ = rows.Close()
			return md, ErrMetadata
		}
		cols[c.Name] = c
	}
	e = rows.Err()
	ce := rows.Close()
	if e != nil || ce != nil || len(cols) != 12 {
		return md, ErrMetadata
	}
	for _, n := range projection() {
		c, ok := cols[n]
		if !ok {
			return md, ErrMetadata
		}
		md.Columns = append(md.Columns, c)
	}
	rows, e = tx.QueryContext(ctx, "SELECT INDEX_NAME,NON_UNIQUE,SEQ_IN_INDEX,COLUMN_NAME FROM information_schema.STATISTICS WHERE TABLE_SCHEMA='gerente' AND TABLE_NAME='movment' AND INDEX_NAME='PRIMARY' ORDER BY SEQ_IN_INDEX LIMIT 3")
	if e != nil {
		return md, e
	}
	defer rows.Close()
	for rows.Next() {
		var k soldcore.SourceIndexColumn
		if rows.Scan(&k.Index, &k.NonUnique, &k.Ordinal, &k.Name) != nil {
			return md, ErrMetadata
		}
		md.PrimaryKey = append(md.PrimaryKey, k)
	}
	if rows.Err() != nil || rows.Close() != nil {
		return md, ErrMetadata
	}
	return md, nil
}
func checkIndex(ctx context.Context, tx *sql.Tx) error {
	rows, e := tx.QueryContext(ctx, "SELECT COLUMN_NAME,SEQ_IN_INDEX,NON_UNIQUE,INDEX_TYPE,SUB_PART FROM information_schema.STATISTICS WHERE TABLE_SCHEMA='gerente' AND TABLE_NAME='movment' AND INDEX_NAME='filial_id' ORDER BY SEQ_IN_INDEX LIMIT 4")
	if e != nil {
		return ErrMetadata
	}
	defer rows.Close()
	names := []string{}
	for rows.Next() {
		var name, kind string
		var pos, nonunique int
		var sub sql.NullInt64
		if rows.Scan(&name, &pos, &nonunique, &kind, &sub) != nil || pos != len(names)+1 || nonunique != 1 || kind != "BTREE" || sub.Valid {
			return ErrMetadata
		}
		names = append(names, name)
	}
	if rows.Err() != nil || rows.Close() != nil {
		return ErrMetadata
	}
	if strings.Join(names, ",") != "filial_id,data_hora" && strings.Join(names, ",") != "filial_id,data_hora,movment_id" {
		return ErrMetadata
	}
	return nil
}
