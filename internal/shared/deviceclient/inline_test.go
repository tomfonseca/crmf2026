package deviceclient

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/google/uuid"
)

func TestInlineHeaderRestrictedAndLocalBounds(t *testing.T) {
	calls := 0
	server, roots := tlsFixture(t, func(_ http.ResponseWriter, _ *http.Request) { calls++ })
	defer server.Close()
	client, e := NewRaw(Config{Origin: server.URL, RootCAs: roots}, observationFixture().Identity)
	if e != nil {
		t.Fatal(e)
	}
	defer client.Close()
	body := []byte("x")
	sum := sha256.Sum256(body)
	a := batchmeta.Announcement{Version: 2, Stream: "sales_items", Track: "hot", Size: 1, SHA256: hex.EncodeToString(sum[:]), WindowFrom: "2026-04-01", WindowTo: "2026-04-01", ConnectorVersion: "synthetic", Mode: "snapshot"}
	b, _ := json.Marshal(a)
	header := base64.RawURLEncoding.EncodeToString(b)
	if !validInlineHeader(header) || validInlineHeader(header+"=") {
		t.Fatal("canonical header")
	}
	for _, path := range []string{"/v1/batches", "/v1/batches/" + uuid.NewString() + "/content", "/v1/devices/capture-authorization"} {
		method := "POST"
		if strings.HasSuffix(path, "/content") {
			method = "PUT"
		}
		if strings.Contains(path, "capture") {
			method = "GET"
		}
		req, _ := http.NewRequestWithContext(t.Context(), method, server.URL+path, bytes.NewReader(nil))
		req.Header.Set("Authorization", "Bearer synthetic")
		req.Header.Set("X-CRMF-Announcement", header)
		if _, e = client.wire.Do(req); e == nil {
			t.Fatal("announcement leaked to other route")
		}
	}
	for _, invalid := range []struct {
		a    batchmeta.Announcement
		data []byte
		key  uuid.UUID
	}{
		{a, nil, uuid.New()}, {a, bytes.Repeat([]byte("x"), MaxInlineBytes+1), uuid.New()}, {a, []byte("y"), uuid.New()}, {a, body, uuid.Nil},
	} {
		if _, e = client.Inline(t.Context(), "synthetic", invalid.key, invalid.a, invalid.data); e == nil {
			t.Fatal("invalid payload accepted")
		}
	}
	a.Version = 1
	if _, e = client.Inline(t.Context(), "synthetic", uuid.New(), a, body); e == nil {
		t.Fatal("v1 inline accepted")
	}
	if calls != 0 {
		t.Fatal("local rejection sent request", calls)
	}
}
