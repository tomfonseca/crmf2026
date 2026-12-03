//go:build integration

package ledgerexperiment_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync/atomic"
	"testing"

	"github.com/crmf/crmf/internal/readgeneration/ledgerexperiment"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Fault injection at the REAL PostgreSQL wire boundary, not a mocked transaction.
// Drop ONE backend CommandComplete(COMMIT) after seeing it: PostgreSQL has
// committed, but pgx never receives its successful response. Scratch socket only.
type lostCommitAckConn struct {
	net.Conn
	armed   atomic.Bool
	claimed *atomic.Bool
	dropped *atomic.Bool
	pending []byte
}

func (c *lostCommitAckConn) Write(p []byte) (int, error) {
	// Simple-query protocol: type Q, length11, "commit\0". No query values logged.
	if bytes.Equal(p, []byte{'Q', 0, 0, 0, 11, 'c', 'o', 'm', 'm', 'i', 't', 0}) && c.claimed.CompareAndSwap(false, true) {
		c.armed.Store(true)
	}
	return c.Conn.Write(p)
}

func (c *lostCommitAckConn) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if len(c.pending) > 0 {
		n := copy(p, c.pending)
		c.pending = c.pending[n:]
		return n, nil
	}
	if !c.armed.Load() {
		return c.Conn.Read(p)
	}
	var header [5]byte
	if _, e := io.ReadFull(c.Conn, header[:]); e != nil {
		return 0, e
	}
	size := binary.BigEndian.Uint32(header[1:])
	if size < 4 || size > 65536 {
		return 0, io.ErrUnexpectedEOF
	}
	body := make([]byte, int(size)-4)
	if _, e := io.ReadFull(c.Conn, body); e != nil {
		return 0, e
	}
	if header[0] == 'C' && bytes.Equal(body, []byte("COMMIT\x00")) {
		c.dropped.Store(true)
		_ = c.Close()
		return 0, io.ErrUnexpectedEOF
	}
	c.pending = append(header[:], body...)
	n := copy(p, c.pending)
	c.pending = c.pending[n:]
	return n, nil
}

func TestCommittedButLostAcknowledgementIsRecoveredByExplicitInspection(t *testing.T) {
	_, admin, m, o := scenario(t)
	ctx := context.Background()
	cfg := connect(t, "crmf_generation_lab_runtime").Config()
	dial := cfg.ConnConfig.DialFunc
	var claimed, dropped atomic.Bool
	cfg.ConnConfig.DialFunc = func(ctx context.Context, network, address string) (net.Conn, error) {
		if network != "unix" {
			return nil, errors.New("scratch Unix socket required")
		}
		conn, e := dial(ctx, network, address)
		if e != nil {
			return nil, e
		}
		return &lostCommitAckConn{Conn: conn, claimed: &claimed, dropped: &dropped}, nil
	}
	faultPool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer faultPool.Close()
	faulty, e := ledgerexperiment.New(ctx, faultPool)
	if e != nil {
		t.Fatal(e)
	}
	calls := 0
	r, e := faulty.Execute(ctx, m.Binding, m, o, func(ctx context.Context, tx ledgerexperiment.WorkTx) error {
		calls++
		return effect(m, "committed-reply-lost")(ctx, tx)
	})
	if !errors.Is(e, ledgerexperiment.ErrUncertain) || r != (ledgerexperiment.Result{}) || calls != 1 || !dropped.Load() {
		t.Fatalf("lost commit did not remain uncertain: result=%+v calls=%d dropped=%t error=%v", r, calls, dropped.Load(), e)
	}
	fresh, e := ledgerexperiment.New(ctx, connect(t, "crmf_generation_lab_runtime"))
	if e != nil {
		t.Fatal(e)
	}
	status, e := fresh.Inspect(ctx, m.Binding, m.ID)
	if e != nil || status.ID != m.ID || status.Sequence != 1 {
		t.Fatalf("explicit lookup did not recover committed metadata: %+v %v", status, e)
	}
	var value string
	if e := admin.QueryRow(ctx, "SELECT value FROM generation_lab.synthetic_effects WHERE tenant_id=$1 AND store_id=$2", m.Binding.TenantID, m.Binding.StoreID).Scan(&value); e != nil || value != "committed-reply-lost" {
		t.Fatalf("committed synthetic work missing: %q %v", value, e)
	}
	// No automatic Execute retry, reset or adoption: only this read recovered it.
	if calls != 1 {
		t.Fatal("work automatically retried")
	}
}
