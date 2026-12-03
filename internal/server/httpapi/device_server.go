package httpapi

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// DeviceServer owns actual HTTP I/O deadlines and pre-header connection bounds.
// Serve requires a raw private-network listener; ServeTLS adds TLS ABOVE the
// connection limiter so net/http retains real TLS state and handshake deadlines.
// neither construction nor this package opens a socket or enables a CLI profile.
type DeviceServer struct {
	server *http.Server
	limits DeviceIngressLimits
	served atomic.Bool
}

func NewDeviceServer(g *DeviceIngress) (*DeviceServer, error) {
	if g == nil || g.next == nil || !g.limits.valid() {
		return nil, ErrDeviceIngress
	}
	l := g.limits
	return &DeviceServer{limits: l, server: &http.Server{Handler: g, MaxHeaderBytes: 8192, ReadHeaderTimeout: l.ReadHeaderTimeout, ReadTimeout: l.ReadTimeout, WriteTimeout: l.WriteTimeout, IdleTimeout: l.IdleTimeout, ErrorLog: log.New(io.Discard, "", 0)}}, nil
}
func (s *DeviceServer) ServeTLS(listener net.Listener, c *tls.Config) error {
	if c == nil || len(c.Certificates) == 0 || c.GetCertificate != nil || c.GetConfigForClient != nil || c.KeyLogWriter != nil || (c.MaxVersion != 0 && c.MaxVersion < tls.VersionTLS13) {
		return ErrDeviceIngress
	}
	cfg := c.Clone()
	cfg.MinVersion = tls.VersionTLS13
	cfg.NextProtos = []string{"http/1.1"}
	return s.serve(listener, cfg)
}
func (s *DeviceServer) Serve(listener net.Listener) error { return s.serve(listener, nil) }
func (s *DeviceServer) serve(listener net.Listener, cfg *tls.Config) error {
	if s == nil || s.server == nil || listener == nil || !s.served.CompareAndSwap(false, true) {
		return ErrDeviceIngress
	}
	bounded := &deviceListener{Listener: listener, permits: make(chan struct{}, s.limits.Connections), done: make(chan struct{}), started: time.Now(), maximum: s.limits.ConnectionsPerMinute}
	var transport net.Listener = bounded
	if cfg != nil {
		transport = tls.NewListener(bounded, cfg)
	}
	e := s.server.Serve(transport)
	if errors.Is(e, http.ErrServerClosed) {
		return nil
	}
	return ErrDeviceIngress
}
func (s *DeviceServer) Shutdown(ctx context.Context) error {
	if s == nil || s.server == nil {
		return ErrDeviceIngress
	}
	return s.server.Shutdown(ctx)
}
func (s *DeviceServer) Close() error {
	if s == nil || s.server == nil {
		return ErrDeviceIngress
	}
	return s.server.Close()
}

type deviceListener struct {
	net.Listener
	permits       chan struct{}
	done          chan struct{}
	closeOnce     sync.Once
	closeErr      error
	started       time.Time
	epoch         int64
	used, maximum int
}

func (l *deviceListener) Accept() (net.Conn, error) {
	for {
		select {
		case l.permits <- struct{}{}:
		case <-l.done:
			return nil, net.ErrClosed
		}
		c, e := l.Listener.Accept()
		if e != nil {
			<-l.permits
			return nil, e
		}
		elapsed := time.Since(l.started)
		epoch := int64(elapsed / time.Minute)
		if l.epoch != epoch {
			l.epoch = epoch
			l.used = 0
		}
		if l.used >= l.maximum {
			_ = c.Close()
			<-l.permits
			timer := time.NewTimer(time.Minute - elapsed%time.Minute)
			select {
			case <-timer.C:
			case <-l.done:
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				return nil, net.ErrClosed
			}
			continue
		}
		l.used++
		return &deviceConnection{Conn: c, release: func() { <-l.permits }}, nil
	}
}
func (l *deviceListener) Close() error {
	l.closeOnce.Do(func() { close(l.done); l.closeErr = l.Listener.Close() })
	return l.closeErr
}

type deviceConnection struct {
	net.Conn
	once    sync.Once
	release func()
}

func (c *deviceConnection) Close() error { e := c.Conn.Close(); c.once.Do(c.release); return e }
