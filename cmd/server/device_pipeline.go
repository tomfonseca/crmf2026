package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/crmf/crmf/internal/rawbatch"
	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/crmf/crmf/internal/server/httpapi"
	"github.com/crmf/crmf/internal/server/rawreceive"
	"github.com/crmf/crmf/internal/server/salesingest"
	"github.com/crmf/crmf/internal/server/tenancy"
	"github.com/jackc/pgx/v5/pgxpool"
	"io"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
)

// Enabling ingestion is all-or-nothing and separate from enrollment/presence.
// No directory creation, migrations, secret generation or fallback at startup.
func devicePipeline(ctx context.Context, core *pgxpool.Pool, auth *deviceauth.Service, trusted []netip.Prefix) (http.Handler, func(), error) {
	none := func() {}
	root, projection, analytics := os.Getenv("DEVICE_RAW_ROOT"), os.Getenv("DEVICE_TENANT_CREDENTIALS_FILE"), os.Getenv("DEVICE_ANALYTICS_DATABASE_URL")
	windowFile := os.Getenv("DEVICE_CAPTURE_WINDOW_FILE")
	if root == "" && projection == "" && analytics == "" && windowFile == "" {
		return nil, none, nil
	}
	if root == "" || projection == "" || analytics == "" {
		return nil, none, errors.New("complete device pipeline configuration required")
	}
	raw, e := rawbatch.NewStore(root, rawreceive.MaxBytes)
	if e != nil {
		return nil, none, e
	}
	credentials, e := tenancy.NewProjectedCredentials(projection)
	if e != nil {
		return nil, none, e
	}
	manager, e := tenancy.NewManager(ctx, core, analytics, credentials)
	if e != nil {
		return nil, none, e
	}
	fail := func(e error) (http.Handler, func(), error) { manager.Close(); return nil, none, e }
	receiver, e := rawreceive.New(auth, raw, "linxbig-sold-map-v1")
	if e != nil {
		return fail(e)
	}
	if windowFile != "" {
		w, e := readDeviceWindow(windowFile)
		if e != nil {
			return fail(e)
		}
		receiver, e = receiver.WithWindow(w)
		if e != nil {
			return fail(e)
		}
	}
	processor, e := salesingest.NewReceiver(receiver, manager.ResolveDeviceIngest)
	if e != nil {
		return fail(e)
	}
	handler, e := httpapi.NewSalesReceiverHandler(receiver, processor, trusted)
	if e != nil {
		return fail(e)
	}
	cold, e := rawreceive.NewCold(receiver, core)
	if e != nil {
		return fail(e)
	}
	if _, e = core.Exec(ctx, "SELECT device_id FROM core.cold_generations LIMIT 0; SELECT device_id FROM core.cold_parts LIMIT 0"); e != nil {
		return fail(e)
	}
	processor.EnableCold(cold)
	auth.EnableHistoryCold()
	worker, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); processor.RunCold(worker) }()
	return handler, func() { stop(); <-done; manager.Close() }, nil
}
func readDeviceWindow(path string) (rawreceive.Window, error) {
	var w rawreceive.Window
	if !filepath.IsAbs(path) {
		return w, rawreceive.ErrInvalid
	}
	st, e := os.Lstat(path)
	if e != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Size() > 4096 {
		return w, rawreceive.ErrInvalid
	}
	f, e := os.Open(path)
	if e != nil {
		return w, rawreceive.ErrInvalid
	}
	defer func() { _ = f.Close() }()
	opened, e := f.Stat()
	if e != nil || !os.SameFile(st, opened) {
		return w, rawreceive.ErrInvalid
	}
	data, e := io.ReadAll(io.LimitReader(f, 4097))
	if e != nil || len(data) > 4096 {
		return w, rawreceive.ErrInvalid
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(&w) != nil {
		return w, rawreceive.ErrInvalid
	}
	if _, e = d.Token(); e != io.EOF {
		return w, rawreceive.ErrInvalid
	}
	// Canonical local projection also excludes duplicate/case-variant fields.
	canonical, e := json.Marshal(w)
	if e != nil || !bytes.Equal(bytes.TrimSpace(data), canonical) {
		return w, rawreceive.ErrInvalid
	}
	return w, nil
}
