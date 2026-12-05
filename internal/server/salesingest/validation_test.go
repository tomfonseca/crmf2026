package salesingest

import (
	"encoding/json"
	"errors"
	"github.com/crmf/crmf/internal/shared/rawsales"
	"strings"
	"testing"
)

func TestDecodeValidationIdentifiesRowWithoutSourceValue(t *testing.T) {
	bad := sourceRow("123456789")
	bad.Product = text("SECRET-NOT-A-PRODUCT")
	a, b := wire(t, []rawsales.Row{sourceRow("1"), bad})
	_, e := Decode(t.Context(), 4, a, b)
	if !errors.Is(e, ErrBatch) {
		t.Fatal(e)
	}
	issue := validationIssue(e, 1, 0)
	if issue.Row != 2 || issue.Part != 1 || issue.Field != "produto_id" || issue.Code != "canonical_int32" {
		t.Fatalf("%+v", issue)
	}
	encoded, _ := json.Marshal(issue)
	if strings.Contains(string(encoded), "SECRET") || strings.Contains(string(encoded), "123456789") {
		t.Fatal("source value leaked")
	}
}
