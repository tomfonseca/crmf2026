package deviceinstructions

import (
	"bytes"
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"strings"
	"testing"
)

func TestManualInstructionsDoNotInventInstallerAndSupportBoundProfile(t *testing.T) {
	in := instructions()
	source := int32(17)
	in.Profile.Schema = 2
	in.Profile.SourceStore = &source
	in.Profile.DownloadURL = ""
	raw, err := body(in, "sender@synthetic.invalid", []string{"store@synthetic.invalid"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	message, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	_, params, err := mime.ParseMediaType(message.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	part, err := multipart.NewReader(message.Body, params["boundary"]).NextPart()
	if err != nil {
		t.Fatal(err)
	}
	text, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, part))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(text), "Instalacao assistida") || strings.Contains(string(text), "Instalador:") || !strings.Contains(string(text), "nao confirma instalacao nem coleta") {
		t.Fatal("manual flow fabricated distribution")
	}
	for _, invalid := range []int32{0, -1} {
		in.Profile.SourceStore = &invalid
		if _, err = body(in, "sender@synthetic.invalid", []string{"store@synthetic.invalid"}, nil); err == nil {
			t.Fatal("invalid source binding accepted")
		}
	}
	in.Profile.Schema = 1
	if _, err = body(in, "sender@synthetic.invalid", []string{"store@synthetic.invalid"}, nil); err == nil {
		t.Fatal("source binding on legacy schema accepted")
	}
}
