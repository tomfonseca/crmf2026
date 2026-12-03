package deviceclient_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/shared/apiclient/ingestcontract"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/google/uuid"
)

func TestDeviceClientBoundsResponseBodiesHeadersAndRequestBytes(t *testing.T) {
	for _, mode := range []string{"declared", "chunked", "headers"} {
		t.Run(mode, func(t *testing.T) {
			s, roots := tlsFixture(t, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Cache-Control", "no-store")
				if mode == "declared" {
					w.Header().Set("Content-Length", "1000000000")
					w.WriteHeader(200)
					return
				}
				if mode == "headers" {
					w.Header().Set("X-Synthetic", strings.Repeat("x", 32768))
				}
				w.WriteHeader(200)
				w.(http.Flusher).Flush()
				if mode == "chunked" {
					_, _ = io.WriteString(w, challengeJSON+strings.Repeat(" ", 10000))
				} else {
					_, _ = io.WriteString(w, challengeJSON)
				}
			})
			c, e := deviceclient.New(deviceclient.Config{Origin: s.URL, RootCAs: roots})
			if e != nil {
				t.Fatal(e)
			}
			defer c.Close()
			if challenge(t, c) != deviceclient.ErrUnavailable {
				t.Fatal("unbounded response accepted")
			}
		})
	}
	var sent atomic.Int32
	s, roots := tlsFixture(t, func(w http.ResponseWriter, _ *http.Request) { sent.Add(1); w.WriteHeader(500) })
	c, e := deviceclient.New(deviceclient.Config{Origin: s.URL, RootCAs: roots})
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	huge := strings.Repeat("x", 4097)
	if _, e = c.PairDeviceWithResponse(context.Background(), ingestcontract.DevicePairInput{PublicKey: huge}); e != deviceclient.ErrUnavailable || sent.Load() != 0 {
		t.Fatal("oversized request sent")
	}
}
func TestDeviceClientRealSlowHeaderBodyAndParentCancellation(t *testing.T) {
	for _, body := range []bool{false, true} {
		t.Run(map[bool]string{false: "headers", true: "body"}[body], func(t *testing.T) {
			s, roots := tlsFixture(t, func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				if body {
					w.Header().Set("Content-Type", "application/json")
					w.Header().Set("Cache-Control", "no-store")
					w.WriteHeader(200)
					w.(http.Flusher).Flush()
				}
				<-r.Context().Done()
			})
			limits := deviceclient.DefaultLimits()
			limits.RequestTimeout = 150 * time.Millisecond
			limits.DialTimeout = 100 * time.Millisecond
			limits.TLSHandshakeTimeout = 100 * time.Millisecond
			limits.HeaderTimeout = 100 * time.Millisecond
			c, e := deviceclient.New(deviceclient.Config{Origin: s.URL, RootCAs: roots, Limits: limits})
			if e != nil {
				t.Fatal(e)
			}
			defer c.Close()
			start := time.Now()
			if challenge(t, c) != deviceclient.ErrUnavailable || time.Since(start) > time.Second {
				t.Fatal("network response not deadline bounded")
			}
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
			defer cancel()
			start = time.Now()
			if _, e = c.ChallengeDeviceWithResponse(ctx, ingestcontract.DeviceChallengeInput{DeviceId: uuid.New()}); e != deviceclient.ErrUnavailable || time.Since(start) > time.Second {
				t.Fatal("parent deadline ignored")
			}
		})
	}
}
func TestDeviceClientBoundsTLSHandshake(t *testing.T) {
	listener, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = listener.Close() }()
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, e := listener.Accept()
		if e == nil {
			defer func() { _ = conn.Close() }()
			b := make([]byte, 4096)
			for {
				if _, e = conn.Read(b); e != nil {
					return
				}
			}
		}
	}()
	l := deviceclient.DefaultLimits()
	l.TLSHandshakeTimeout = 80 * time.Millisecond
	c, e := deviceclient.New(deviceclient.Config{Origin: "https://" + listener.Addr().String(), Limits: l})
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	start := time.Now()
	if challenge(t, c) != deviceclient.ErrUnavailable || time.Since(start) > time.Second {
		t.Fatal("TLS handshake deadline missing")
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("TLS socket retained")
	}
}
func TestDeviceClientNonblockingConcurrencyAndCloseCancel(t *testing.T) {
	entered := make(chan struct{}, 4)
	s, roots := tlsFixture(t, func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		entered <- struct{}{}
		<-r.Context().Done()
	})
	l := deviceclient.DefaultLimits()
	l.MaxConcurrent = 1
	c, e := deviceclient.New(deviceclient.Config{Origin: s.URL, RootCAs: roots, Limits: l})
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	done := make(chan error, 1)
	go func() {
		_, e := c.ChallengeDeviceWithResponse(context.Background(), ingestcontract.DeviceChallengeInput{DeviceId: uuid.New()})
		done <- e
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("request did not enter fixture")
	}
	start := time.Now()
	if challenge(t, c) != deviceclient.ErrUnavailable || time.Since(start) > 100*time.Millisecond {
		t.Fatal("client queued excess work")
	}
	c.Close()
	select {
	case e := <-done:
		if e != deviceclient.ErrUnavailable {
			t.Fatal("close swallowed request failure")
		}
	case <-time.After(time.Second):
		t.Fatal("close did not cancel active request")
	}
}
