package update

import (
	"bytes"
	"context"
	"crypto/x509"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/crmf/crmf/internal/agent/privatefs"
	"github.com/crmf/crmf/internal/shared/deviceclient"
)

func TestReleaseDownloadToProtectedStaging(t *testing.T) {
	for _, mode := range []string{"valid", "bad-signature", "hash", "partial", "native-trust", "duplicate", "quota", "slots", "redirect"} {
		t.Run(mode, func(t *testing.T) {
			s, key := stagingFixture(t)
			body := minimalStagePE(t)
			raw := stageDescriptor(t, key, "1.1.0", body, 0)
			switch mode {
			case "bad-signature":
				raw = bytes.Replace(raw, []byte("1.1.0"), []byte("1.2.0"), 1)
			case "hash":
				body[len(body)-1] ^= 1
			case "native-trust":
				s.authenticode = func(string) error { return ErrUncertain }
			case "duplicate":
				_ = stageOne(t, s, key, "1.1.0")
			case "quota":
				for i := 0; i < 3; i++ {
					size := int64(192 << 20)
					if i == 2 {
						size = 128 << 20
					}
					d := stageDescriptor(t, key, "1.0."+strconv.Itoa(i+1), body, size)
					_, _ = s.Stage(ctx, d, strings.NewReader("short"), "1.0.0")
				}
			case "slots":
				for i := 0; i < MaxStagedImages; i++ {
					d := stageDescriptor(t, key, "1.0."+strconv.Itoa(i+1), body, 0)
					_, _ = s.Stage(ctx, d, strings.NewReader("short"), "1.0.0")
				}
			}
			var artifacts atomic.Int32
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer synthetic-stage-download" {
					t.Error("authentication missing")
				}
				if r.URL.Path == "/release.json" {
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write(raw)
					return
				}
				artifacts.Add(1)
				if mode == "redirect" {
					http.Redirect(w, r, "https://other.invalid/agent.exe", http.StatusFound)
					return
				}
				w.Header().Set("Content-Type", "application/octet-stream")
				w.Header().Set("Content-Length", strconv.Itoa(len(body)))
				if mode == "partial" {
					_, _ = w.Write(body[:len(body)/2])
					return
				}
				_, _ = w.Write(body)
			}))
			defer server.Close()
			roots := x509.NewCertPool()
			roots.AddCert(server.Certificate())
			c, e := deviceclient.NewDownload(deviceclient.Config{Origin: server.URL, RootCAs: roots}, 0)
			if e != nil {
				t.Fatal(e)
			}
			defer c.Close()
			record, e := s.Download(context.Background(), c, "synthetic-stage-download", "/release.json", "/agent.exe", "1.0.0")
			if mode == "valid" {
				if e != nil || record.Phase != "sealed" || artifacts.Load() != 1 {
					t.Fatal("download", e)
				}
				path := filepath.Join(s.config.CodeRoot, record.Image.Version, "agent.exe")
				got, err := os.ReadFile(path)
				if err != nil || !bytes.Equal(got, body) || privatefs.CheckSystem(path) != nil || privatefs.CheckPublicCode(path) == nil {
					t.Fatal("body not conserved privately", err)
				}
				if _, err = s.Published(ctx, record.ID); err == nil {
					t.Fatal("download silently published")
				}
				if _, err = s.Download(ctx, c, "synthetic-stage-download", "/release.json", "/agent.exe", "1.0.0"); err == nil || artifacts.Load() != 1 {
					t.Fatal("download replayed sealed version")
				}
				return
			}
			if e == nil {
				t.Fatal("invalid release accepted")
			}
			list, err := s.Inspect(ctx)
			if err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "bad-signature":
				if artifacts.Load() != 0 || len(list) != 0 {
					t.Fatal("bad descriptor caused payload I/O or reservation")
				}
			case "duplicate", "quota", "slots":
				if artifacts.Load() != 0 {
					t.Fatal("known version/capacity refusal opened payload request")
				}
			case "redirect":
				if len(list) != 0 || artifacts.Load() != 1 {
					t.Fatal("redirect caused staging/replay")
				}
			default:
				if len(list) != 1 || list[0].Phase != "receiving" || artifacts.Load() != 1 {
					t.Fatal("failed body lost durable reservation")
				}
				path := filepath.Join(s.config.CodeRoot, "1.1.0", "agent.exe")
				info, err := os.Stat(path)
				if err != nil || info.Size() > int64(len(body)) || privatefs.CheckSystem(path) != nil {
					t.Fatal("failed bytes not bounded/private", err)
				}
				if _, err = s.Download(ctx, c, "synthetic-stage-download", "/release.json", "/agent.exe", "1.0.0"); err == nil || artifacts.Load() != 1 {
					t.Fatal("failed release resumed")
				}
			}
		})
	}
}

func TestDownloadRefusesUnconsumedResponse(t *testing.T) {
	// This also exercises the streaming client's completion guard with a real TLS
	// response, independently of the stager's exact-size/hash guards.
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = io.WriteString(w, "synthetic")
	}))
	defer server.Close()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	c, e := deviceclient.NewDownload(deviceclient.Config{Origin: server.URL, RootCAs: roots}, 0)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	if c.Artifact(ctx, "synthetic-stage-download", "/agent.exe", 9, func(io.Reader) error { return nil }) == nil {
		t.Fatal("partial consumer accepted")
	}
}
