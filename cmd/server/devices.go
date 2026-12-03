package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"time"

	"github.com/crmf/crmf/internal/devicesigning"
	"github.com/crmf/crmf/internal/server/app"
	"github.com/crmf/crmf/internal/server/config"
	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/crmf/crmf/internal/server/httpapi"
	"github.com/google/uuid"
)

// Device runtime is an explicit process, not an implicit widening of human API
// profiles. Deployment must provide the original independent signing projection.
func runDevices(ctx context.Context, logger *slog.Logger) error {
	signing, e := config.LoadDeviceSigning(os.Getenv)
	if e != nil {
		return e
	}
	address := os.Getenv("DEVICE_HTTP_ADDR")
	if address == "" {
		return errors.New("explicit private device listener required")
	}
	if _, _, e = net.SplitHostPort(address); e != nil {
		return errors.New("invalid device listener")
	}
	startup, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	pool, e := openRuntimePool(startup, os.Getenv("CONTROL_DATABASE_URL"), config.ProfilePilotControl)
	if e != nil {
		return errors.New("device control pool unavailable")
	}
	defer pool.Close()
	if _, e = pool.Exec(startup, "SELECT id FROM core.device_enrollments LIMIT 0"); e != nil {
		return errors.New("device enrollment schema unavailable")
	}
	key, e := devicesigning.LoadRuntime(startup, pool, signing)
	if e != nil {
		return e
	}
	defer clear(key)
	kid, e := uuid.Parse(signing.Version)
	if e != nil {
		return config.ErrDeviceSigning
	}
	signer, e := deviceauth.NewSigner(key, kid)
	if e != nil {
		return e
	}
	clear(key)
	service, e := deviceauth.New(pool, signer)
	if e != nil {
		return e
	}
	var trusted []netip.Prefix
	for _, raw := range strings.Split(os.Getenv("DEVICE_TRUSTED_PROXIES"), ",") {
		if raw == "" {
			continue
		}
		p, e := netip.ParsePrefix(raw)
		if e != nil || p.Bits() == 0 || p != p.Masked() {
			return errors.New("invalid device proxy")
		}
		trusted = append(trusted, p)
	}
	identity, e := httpapi.NewDeviceHandler(service, trusted)
	if e != nil {
		return e
	}
	observations, e := httpapi.NewDeviceOperationalHandler(service, trusted)
	if e != nil {
		return e
	}
	installerFlag := os.Getenv("DEVICE_INSTALLER_V1")
	if installerFlag != "" && installerFlag != "1" {
		return errors.New("invalid installer capability flag")
	}
	var installation *httpapi.DeviceIngress
	if installerFlag == "1" {
		if _, e = pool.Exec(startup, "SELECT device_id FROM core.device_installations LIMIT 0; SELECT device_id FROM core.device_installation_receipts LIMIT 0"); e != nil {
			return errors.New("installation presence schema unavailable")
		}
		installation, e = httpapi.NewDeviceInstallationHandler(service, trusted)
		if e != nil {
			return e
		}
	}
	pipeline, closePipeline, e := devicePipeline(startup, pool, service, trusted)
	if e != nil {
		return e
	}
	defer closePipeline()
	routes := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if installation != nil && (strings.HasPrefix(r.URL.Path, "/v1/devices/updater/") || strings.HasPrefix(r.URL.Path, "/v1/devices/install/")) {
			installation.ServeHTTP(w, r)
			return
		}
		if pipeline != nil && (r.URL.Path == "/v1/devices/capture-authorization" || r.URL.Path == "/v1/batches" || strings.HasPrefix(r.URL.Path, "/v1/batches/")) {
			pipeline.ServeHTTP(w, r)
			return
		}
		if (r.URL.Path == "/healthz" || r.URL.Path == "/readyz") && r.Method == http.MethodGet {
			if pool.Ping(r.Context()) != nil {
				http.Error(w, "not ready", http.StatusServiceUnavailable)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"ok"}`))
			return
		}
		if r.URL.Path == "/v1/devices/config" || r.URL.Path == "/v1/devices/heartbeat" {
			observations.ServeHTTP(w, r)
			return
		}
		identity.ServeHTTP(w, r)
	})
	ingress, e := httpapi.NewDeviceIngress(routes, trusted, httpapi.DefaultDeviceIngressLimits())
	if installation != nil {
		ingress, e = httpapi.NewDeviceInstallationIngress(routes, trusted)
	}
	if pipeline != nil {
		ingress, e = httpapi.NewDevicePipelineIngress(routes, trusted)
	}
	if e != nil {
		return e
	}
	server, e := httpapi.NewDeviceServer(ingress)
	if e != nil {
		return e
	}
	listener, e := net.Listen("tcp", address)
	if e != nil {
		return errors.New("device listener unavailable")
	}
	defer func() { _ = listener.Close() }()
	stopped := make(chan error, 1)
	go func() { stopped <- server.Serve(listener) }()
	logger.Info("device listener started", "version", version, "batch_pipeline_enabled", pipeline != nil)
	select {
	case e := <-stopped:
		return e
	case <-ctx.Done():
		shutdown, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		return server.Shutdown(shutdown)
	}
}
func deviceEnrollmentOptions(lookup func(string) string) (*app.DeviceEnrollmentOptions, error) {
	origin, download := lookup("CRMF_DEVICE_SETUP_ORIGIN"), lookup("CRMF_DEVICE_SETUP_DOWNLOAD_URL")
	if origin == "" && download == "" {
		return nil, nil
	}
	if origin == "" {
		return nil, errors.New("device setup origin is required")
	}
	return &app.DeviceEnrollmentOptions{Origin: origin, DownloadURL: download}, nil
}
