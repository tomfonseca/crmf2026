package deviceinstructions

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/server/app"
	"github.com/google/uuid"
)

func instructions() app.DeviceInstructions {
	return app.DeviceInstructions{Profile: app.DeviceSetupProfile{Schema: 1, DeviceID: uuid.New(), TenantID: uuid.New(), StoreID: uuid.New(), DeviceName: "Servidor sintético", StoreName: "Loja sintética", NetworkName: "Rede sintética", Origin: "https://ingest.synthetic.invalid", DownloadURL: "https://qg.synthetic.invalid/setup.exe", Timezone: "America/Sao_Paulo", ERP: "linx_big", Interval: 5400}, Code: "ABCDEFGH", ExpiresAt: time.Date(2026, 11, 29, 12, 15, 0, 0, time.UTC)}
}
func TestInstructionsAttachNonsecretBoundProfileAndDoNotClaimInboxDelivery(t *testing.T) {
	in := instructions()
	raw, e := body(in, "sender@synthetic.invalid", []string{"store@synthetic.invalid"}, []string{"network@synthetic.invalid"})
	if e != nil {
		t.Fatal(e)
	}
	message, e := mail.ReadMessage(bytes.NewReader(raw))
	if e != nil {
		t.Fatal(e)
	}
	if message.Header.Get("Cc") != "network@synthetic.invalid" || strings.Contains(message.Header.Get("Subject"), in.Code) {
		t.Fatal("invalid envelope metadata")
	}
	_, params, e := mime.ParseMediaType(message.Header.Get("Content-Type"))
	if e != nil {
		t.Fatal(e)
	}
	reader := multipart.NewReader(message.Body, params["boundary"])
	text, e := reader.NextPart()
	if e != nil {
		t.Fatal(e)
	}
	content, e := io.ReadAll(base64.NewDecoder(base64.StdEncoding, text))
	if e != nil || !strings.Contains(string(content), in.Code) || !strings.Contains(string(content), "nao confirma instalacao nem coleta") {
		t.Fatal("instructions missing")
	}
	attachment, e := reader.NextPart()
	if e != nil {
		t.Fatal(e)
	}
	profile, e := io.ReadAll(base64.NewDecoder(base64.StdEncoding, attachment))
	if e != nil || bytes.Contains(profile, []byte(in.Code)) {
		t.Fatal("attachment contains pairing secret")
	}
	var decoded app.DeviceSetupProfile
	if json.Unmarshal(profile, &decoded) != nil || decoded.DeviceID != in.Profile.DeviceID || decoded.Interval != 5400 {
		t.Fatal("attachment binding changed")
	}
	if _, e = reader.NextPart(); e != io.EOF {
		t.Fatal("unexpected attachment")
	}
}
func TestNoArbitraryRecipientsOrHeaderInjection(t *testing.T) {
	in := instructions()
	for _, email := range []string{"arbitrary@example.invalid\r\nBcc: attacker@example.invalid", "Display Name <store@example.invalid>", ""} {
		if _, e := body(in, "sender@synthetic.invalid", []string{email}, nil); e == nil {
			t.Fatal("header injection accepted")
		}
	}
	if _, e := body(in, "sender@synthetic.invalid", nil, nil); e == nil {
		t.Fatal("absence of administrator fabricated as delivery")
	}
	in.Profile.DeviceName = "Unsafe\r\nheader"
	if _, e := body(in, "sender@synthetic.invalid", []string{"store@synthetic.invalid"}, nil); e == nil {
		t.Fatal("untrusted multiline profile accepted")
	}
}
