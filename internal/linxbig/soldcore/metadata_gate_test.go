package soldcore_test

import (
	"testing"

	"github.com/crmf/crmf/internal/linxbig/soldcore"
)

func TestProjectorRequiresCheckedShapeAndCarriesItsDeclarationFingerprint(t *testing.T) {
	p, e := soldcore.New(101, "America/Sao_Paulo", soldcore.CheckedShape{})
	if p != nil || e != soldcore.ErrShape {
		t.Fatal("zero shape bypassed constructor", e)
	}
	shape := checkedShape(t)
	p, e = soldcore.New(101, "America/Sao_Paulo", shape)
	if e != nil {
		t.Fatal(e)
	}
	got, e := p.Project(raw())
	if e != nil || got.SourceShapeSHA256 != shape.SHA256() {
		t.Fatal("profile fingerprint not carried", e)
	}
}
