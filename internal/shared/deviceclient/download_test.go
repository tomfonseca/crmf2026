package deviceclient

import (
	"context"
	"crypto/x509"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func downloadFixture(t *testing.T, h http.HandlerFunc, timeout time.Duration) (*DownloadClient, *httptest.Server) {
	t.Helper()
	server := httptest.NewTLSServer(h)
	t.Cleanup(server.Close)
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	c, e := NewDownload(Config{Origin: server.URL, RootCAs: roots}, timeout)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(c.Close)
	return c, server
}
func TestReleaseDownloadExactStreamingAndCanonicalOrigin(t *testing.T) {
	var calls atomic.Int32
	c, server := downloadFixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer synthetic-release-test" || r.Header.Get("Cookie") != "" || r.Header.Get("Accept-Encoding") != "" || r.ProtoMajor != 1 {
			t.Error("request policy")
		}
		if r.URL.Path == "/descriptor" {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_, _ = io.WriteString(w, `{"synthetic":true}`)
		} else {
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = io.WriteString(w, "payload")
		}
	}, 0)
	raw, e := c.Descriptor(context.Background(), "synthetic-release-test", "/descriptor")
	if e != nil || string(raw) != `{"synthetic":true}` || c.Origin() != server.URL {
		t.Fatal("descriptor", e)
	}
	var body []byte
	e = c.Artifact(context.Background(), "synthetic-release-test", "/agent.exe", 7, func(r io.Reader) error { var err error; body, err = io.ReadAll(r); return err })
	if e != nil || string(body) != "payload" || calls.Load() != 2 {
		t.Fatal("stream", e)
	}
	for _, path := range []string{"https://other.invalid/a", "//other.invalid/a", "/../x", "/a/./x", "/a%2fx", "/a?token=x", "/a#x", "/a\\x", "/a/", ""} {
		if _, e = c.Descriptor(context.Background(), "synthetic-release-test", path); e == nil {
			t.Fatal("unsafe path admitted")
		}
	}
	if calls.Load() != 2 {
		t.Fatal("invalid destination reached network")
	}
}
func TestReleaseDownloadRejectsResponsesWithoutReplay(t *testing.T) {
	for _, mode := range []string{"redirect", "status", "cookie", "encoding", "range", "type", "length", "short", "suffix", "large-descriptor", "consumer"} {
		t.Run(mode, func(t *testing.T) {
			var calls atomic.Int32
			c, _ := downloadFixture(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.Header().Set("Content-Type", "application/octet-stream")
				switch mode {
				case "redirect":
					w.Header().Set("Location", "https://other.invalid/steal")
					w.WriteHeader(302)
					return
				case "status":
					w.WriteHeader(401)
					return
				case "cookie":
					w.Header().Set("Set-Cookie", "x=y")
				case "encoding":
					w.Header().Set("Content-Encoding", "gzip")
				case "range":
					w.Header().Set("Content-Range", "bytes 0-6/7")
				case "type":
					w.Header().Set("Content-Type", "text/html")
				case "length":
					_, _ = io.WriteString(w, "bad")
					return
				case "short":
					w.Header().Set("Content-Length", "7")
					_, _ = io.WriteString(w, "bad")
					return
				case "suffix":
					w.Header().Set("Content-Length", "8")
					_, _ = io.WriteString(w, "payloadx")
					return
				case "large-descriptor":
					w.Header().Set("Content-Type", "application/json")
					_, _ = io.WriteString(w, strings.Repeat("x", 4097))
					return
				}
				_, _ = io.WriteString(w, "payload")
			}, 0)
			consume := func(r io.Reader) error { _, e := io.ReadAll(r); return e }
			if mode == "consumer" {
				consume = func(io.Reader) error { return errors.New("synthetic consumer failure") }
			}
			var e error
			if mode == "large-descriptor" {
				_, e = c.Descriptor(context.Background(), "synthetic-release-test", "/descriptor")
			} else {
				e = c.Artifact(context.Background(), "synthetic-release-test", "/agent.exe", 7, consume)
			}
			if e == nil || calls.Load() != 1 {
				t.Fatal("response accepted or retried", e, calls.Load())
			}
			if strings.Contains(e.Error(), "synthetic-release-test") || strings.Contains(e.Error(), "other.invalid") {
				t.Fatal("request data leaked")
			}
		})
	}
}
func TestReleaseDownloadDeadlineCloseAndConsumerCompletion(t *testing.T) {
	for _, closeClient := range []bool{false, true} {
		t.Run(map[bool]string{false: "deadline", true: "close"}[closeClient], func(t *testing.T) {
			entered := make(chan struct{})
			var calls atomic.Int32
			c, _ := downloadFixture(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.Header().Set("Content-Type", "application/octet-stream")
				w.Header().Set("Content-Length", "7")
				w.WriteHeader(200)
				w.(http.Flusher).Flush()
				close(entered)
				<-r.Context().Done()
			}, 100*time.Millisecond)
			done := make(chan error, 1)
			go func() {
				done <- c.Artifact(context.Background(), "synthetic-release-test", "/agent.exe", 7, func(r io.Reader) error { _, e := io.ReadAll(r); return e })
			}()
			<-entered
			if closeClient {
				c.Close()
			}
			select {
			case e := <-done:
				if e == nil {
					t.Fatal("blocked body accepted")
				}
			case <-time.After(3 * time.Second):
				t.Fatal("body deadline ignored")
			}
			if calls.Load() != 1 {
				t.Fatal("automatic replay")
			}
		})
	}
	c, _ := downloadFixture(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = io.WriteString(w, "payload")
	}, 0)
	if e := c.Artifact(context.Background(), "synthetic-release-test", "/agent.exe", 7, func(io.Reader) error { return nil }); e == nil {
		t.Fatal("unread body accepted")
	}
	c.Close()
	if _, e := c.Descriptor(context.Background(), "synthetic-release-test", "/descriptor"); e == nil {
		t.Fatal("closed client reopened")
	}
}
func TestReleaseDownloadTLSAndConfigurationRefusal(t *testing.T) {
	c, server := downloadFixture(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "not trusted") }, 0)
	c.Close()
	untrusted, e := NewDownload(Config{Origin: server.URL}, 0)
	if e != nil {
		t.Fatal(e)
	}
	defer untrusted.Close()
	if _, e = untrusted.Descriptor(context.Background(), "synthetic-release-test", "/descriptor"); e == nil {
		t.Fatal("untrusted TLS accepted")
	}
	for _, origin := range []string{"http://example.invalid", "https://example.invalid/", "https://user@example.invalid", "https://example.invalid?x=y"} {
		if x, e := NewDownload(Config{Origin: origin}, 0); e == nil {
			x.Close()
			t.Fatal("unsafe origin")
		}
	}
	if x, e := NewDownload(Config{Origin: server.URL}, 3*time.Minute); e == nil {
		x.Close()
		t.Fatal("unbounded timeout")
	}
}
