package rawreceive

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCaptureAuthorizationValidWindowUsesV1Policy(t *testing.T) {
	for _, track := range []string{"hot", "cold"} {
		t.Run(track, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			identity := rawprotocol.Identity{DeviceID: uuid.New(), TenantID: uuid.New(), StoreID: uuid.New()}
			const day = "2026-01-02" // Explicitly pinned windows do not depend on today's date.
			pool := captureAuthorizationPool(t, identity, day)
			_, key, err := ed25519.GenerateKey(rand.Reader)
			if err != nil {
				t.Fatal(err)
			}
			kid := uuid.New()
			signer, err := deviceauth.NewSigner(key, kid)
			if err != nil {
				t.Fatal(err)
			}
			auth, err := deviceauth.New(pool, signer)
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now()
			token := jwt.NewWithClaims(jwt.SigningMethodEdDSA, jwt.MapClaims{
				"iss": "crmf-ingest", "aud": []string{"crmf-device"},
				"sub": identity.DeviceID.String(), "tid": identity.TenantID.String(), "sid": identity.StoreID.String(),
				"jti": uuid.NewString(), "iat": now.Unix(), "exp": now.Add(15 * time.Minute).Unix(),
			})
			token.Header["kid"], token.Header["typ"] = kid.String(), "crmf-device+jwt"
			raw, err := token.SignedString(key)
			if err != nil {
				t.Fatal(err)
			}
			service, err := (&Service{auth: auth, connector: "synthetic-raw-1"}).WithWindow(Window{Identity: identity, Day: day, Track: track})
			if err != nil {
				t.Fatal(err)
			}
			got, err := service.CaptureAuthorization(ctx, raw)
			if err != nil {
				t.Fatalf("valid capture window must pass the v1 policy: %v", err)
			}
			want := rawprotocol.CaptureAuthorization{Identity: identity, Day: day, Track: track, Connector: "synthetic-raw-1", SourceStore: 4}
			if got != want {
				t.Fatalf("capture authorization = %+v, want %+v", got, want)
			}
		})
	}
}

// The auth service owns a concrete pgx pool. An in-memory PostgreSQL protocol
// stub keeps this a unit test with no database, sockets, migrations or new
// production injection points. Only storage is stubbed: CaptureAuthorization,
// JWT verification and the complete policy (including its version gate) run.
func captureAuthorizationPool(t *testing.T, identity rawprotocol.Identity, day string) *pgxpool.Pool {
	t.Helper()
	cfg, err := pgxpool.ParseConfig("host=127.0.0.1 user=synthetic dbname=synthetic sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 1
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	cfg.ConnConfig.DialFunc = func(_ context.Context, _, _ string) (net.Conn, error) {
		client, server := net.Pipe()
		if err := server.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
			_ = client.Close()
			_ = server.Close()
			return nil, err
		}
		go func() {
			defer func() { _ = server.Close() }()
			b := pgproto3.NewBackend(server, server)
			if _, err := b.ReceiveStartupMessage(); err != nil {
				return
			}
			b.Send(&pgproto3.AuthenticationOk{})
			b.Send(&pgproto3.ParameterStatus{Name: "client_encoding", Value: "UTF8"})
			b.Send(&pgproto3.ParameterStatus{Name: "standard_conforming_strings", Value: "on"})
			b.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
			if b.Flush() != nil {
				return
			}
			for {
				message, err := b.Receive()
				if err != nil {
					return
				}
				switch m := message.(type) {
				case *pgproto3.Terminate:
					return
				case *pgproto3.Query:
					captureAuthorizationQuery(t, b, m.String, identity, day)
				default:
					t.Errorf("unexpected PostgreSQL message %T", message)
					return
				}
				if b.Flush() != nil {
					return
				}
			}
		}()
		return client, nil
	}
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func captureAuthorizationQuery(t *testing.T, b *pgproto3.Backend, query string, id rawprotocol.Identity, day string) {
	t.Helper()
	var values []any
	switch {
	case strings.HasPrefix(query, "begin"):
		b.Send(&pgproto3.CommandComplete{CommandTag: []byte("BEGIN")})
		b.Send(&pgproto3.ReadyForQuery{TxStatus: 'T'})
		return
	case query == "commit", query == "rollback":
		b.Send(&pgproto3.CommandComplete{CommandTag: []byte(strings.ToUpper(query))})
		b.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
		return
	case strings.Contains(query, "-- name: DeviceOwner "):
		values = []any{id.TenantID, id.StoreID}
	case strings.Contains(query, "-- name: LockDeviceTenant "):
		values = []any{id.TenantID}
	case strings.Contains(query, "-- name: LockDeviceStore "):
		values = []any{id.StoreID, id.TenantID, "active", int32(1)}
	case strings.Contains(query, "-- name: LockAuthenticationDevice "):
		values = []any{id.DeviceID, id.TenantID, id.StoreID, make([]byte, 32), "active", nil}
	case strings.Contains(query, "-- name: ValidDeviceSession "):
		values = []any{true}
	case strings.Contains(query, "INSERT INTO core.raw_reception_attempts"):
		values = []any{int32(1)}
	case strings.Contains(query, "-- name: LockStoreNetworkPolicy "):
		values = []any{"active", int64(4), "ready"}
	case strings.Contains(query, "-- name: TenantPlan "):
		values = []any{"active", "active", int32(5400), int32(3), int32(15), int32(6), []string{"core"}, []byte("{}")}
	case strings.Contains(query, "SELECT sub.status,st.status,st.timezone"):
		values = []any{"active", "active", "America/Sao_Paulo", day, "2026-01-01"}
	case strings.Contains(query, "SELECT EXISTS(SELECT 1 FROM core.device_enrollments"):
		values = []any{true}
	case strings.Contains(query, "SELECT source_store FROM core.device_enrollments"):
		values = []any{int32(4)}
	case strings.Contains(query, "INSERT INTO core.raw_reception_events"):
		b.Send(&pgproto3.CommandComplete{CommandTag: []byte("INSERT 0 1")})
		b.Send(&pgproto3.ReadyForQuery{TxStatus: 'T'})
		return
	default:
		t.Errorf("unexpected capture authorization query: %s", query)
		b.Send(&pgproto3.ErrorResponse{Severity: "ERROR", Code: "XX000", Message: "unexpected unit-test query"})
		b.Send(&pgproto3.ReadyForQuery{TxStatus: 'T'})
		return
	}
	fields := make([]pgproto3.FieldDescription, len(values))
	data := make([][]byte, len(values))
	codecs := pgtype.NewMap()
	for i, value := range values {
		oid := uint32(pgtype.TextOID)
		switch v := value.(type) {
		case uuid.UUID:
			oid, value = pgtype.UUIDOID, pgtype.UUID{Bytes: v, Valid: true}
		case int32:
			oid = pgtype.Int4OID
		case int64:
			oid = pgtype.Int8OID
		case bool:
			oid = pgtype.BoolOID
		case []byte:
			oid = pgtype.ByteaOID
		case []string:
			oid = pgtype.TextArrayOID
		}
		fields[i] = pgproto3.FieldDescription{Name: []byte(fmt.Sprint("column", i)), DataTypeOID: oid, DataTypeSize: -1}
		var err error
		data[i], err = codecs.Encode(oid, pgx.TextFormatCode, value, nil)
		if err != nil {
			t.Errorf("encode unit-test row: %v", err)
		}
	}
	b.Send(&pgproto3.RowDescription{Fields: fields})
	b.Send(&pgproto3.DataRow{Values: data})
	b.Send(&pgproto3.CommandComplete{CommandTag: []byte("SELECT 1")})
	b.Send(&pgproto3.ReadyForQuery{TxStatus: 'T'})
}
