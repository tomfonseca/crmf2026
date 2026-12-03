//go:build integration && linux

package deviceauth_test

import (
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/server/httpapi"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/crmf/crmf/internal/updater/bootstrap"
	"github.com/google/uuid"
)

func TestInstallationHTTPSPreflightAndUpdaterReceiptInteroperate(t *testing.T) {
	f := setup(t)
	reserved := reserveInstaller(t, f, 4)
	identity, e := httpapi.NewDeviceHandler(f.service, nil)
	if e != nil {
		t.Fatal(e)
	}
	operational, e := httpapi.NewDeviceOperationalHandler(f.service, nil)
	if e != nil {
		t.Fatal(e)
	}
	installation, e := httpapi.NewDeviceInstallationHandler(f.service, nil)
	if e != nil {
		t.Fatal(e)
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/v1/devices/updater/") || strings.HasPrefix(r.URL.Path, "/v1/devices/install/"):
			installation.ServeHTTP(w, r)
		case r.URL.Path == "/v1/devices/config" || r.URL.Path == "/v1/devices/heartbeat":
			operational.ServeHTTP(w, r)
		default:
			identity.ServeHTTP(w, r)
		}
	}))
	defer server.Close()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	preflight, e := deviceclient.New(deviceclient.Config{Origin: server.URL, RootCAs: roots})
	if e != nil {
		t.Fatal(e)
	}
	defer preflight.Close()
	destination, e := preflight.PrevalidateInstallation(f.ctx, f.code)
	if e != nil || destination.DeviceID != reserved {
		t.Fatal("real preflight contract failed", e)
	}
	p := f.pair(t)
	h := updaterSample(p)
	central, e := bootstrap.NewCentral(bootstrap.Profile{Origin: server.URL, Identity: h.Identity}, roots)
	if e != nil {
		t.Fatal(e)
	}
	defer central.Close()
	receipt, e := central.Publish(f.ctx, f.private, h)
	if e != nil || !receipt.Matches(h) {
		t.Fatal("real updater client could not confirm receipt", e)
	}
	saved, e := central.Lookup(f.ctx, f.private, h)
	if e != nil || saved != receipt {
		t.Fatal("original receipt not reconciled", e)
	}
	unknown := h
	unknown.ObservationID = uuid.New()
	unknown.Sequence++
	if _, e = central.Lookup(f.ctx, f.private, unknown); e != bootstrap.ErrNotReceived {
		t.Fatal("versioned authenticated absence not recognized", e)
	}
}
