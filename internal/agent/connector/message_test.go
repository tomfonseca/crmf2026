package connector

import "testing"

func TestSignaturePreimageBindsEveryFieldAndDomain(t *testing.T) {
	f := candidate(t)
	want := "CRMF/connector-candidate/v1\x00" +
		"1\nlinx_big\nlinxbig-sold-subset/v1\n2026.11.1\n1.2.3\n" +
		"3506\nf1be2377d17a82d4c2631615583852b46b9c3990e5d33d4ed9472ae8d54049fe\n" +
		"270\nc190bea4fa0c1e7ba22966a486cb1adbc82d7af327ff66c5a257697419e106ae\n" +
		"330\n74355a730ca1036e3a5531758abad16fae72f9619d8c90a7c16b0aef02675003\n" +
		"false\nfalse\nfalse\n"
	if string(message(f.d)) != want {
		t.Fatal("signature domain/field ordering changed")
	}
}
