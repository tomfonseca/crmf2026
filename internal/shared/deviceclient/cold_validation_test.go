package deviceclient

import "testing"

func TestColdValidationReceiptStrictAndLegacy(t *testing.T) {
	for _, body := range []string{
		`{"state":"rejected","reason":"invalid"}`,
		`{"state":"rejected","reason":"invalid","validation":{"code":"canonical_int32","field":"produto_id","part":1,"row":2}}`,
	} {
		if !decodeCold([]byte(body), false) {
			t.Fatal("valid receipt refused")
		}
	}
	for _, body := range []string{
		`{"state":"rejected","reason":"invalid","validation":null}`,
		`{"state":"rejected","reason":"invalid","validation":{"code":"x","field":"produto_id","part":1,"row":2,"row":3}}`,
		`{"state":"rejected","reason":"invalid","validation":{"code":"raw secret text","field":"produto_id","part":1,"row":2}}`,
		`{"state":"rejected","reason":"invalid","validation":{"code":"x","field":"produto_id","part":1,"row":5001}}`,
		`{"state":"applied","validation":{"code":"x","field":"produto_id","part":1,"row":2}}`,
	} {
		if decodeCold([]byte(body), false) {
			t.Fatal("unsafe receipt accepted")
		}
	}
}
