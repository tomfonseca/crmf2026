package serviceproof

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestDecodeCanonicalBoundedPublicPlan(t *testing.T) {
	p := samplePlan()
	raw, _ := json.Marshal(p)
	got, e := DecodePlan(raw)
	if e != nil || got != p {
		t.Fatal("canonical plan refused", e)
	}
	var pretty strings.Builder
	pretty.WriteString(" \n ")
	pretty.Write(raw)
	pretty.WriteString(" \t")
	if got, e = DecodePlan([]byte(pretty.String())); e != nil || got != p {
		t.Fatal("surrounding whitespace refused")
	}
	for _, s := range []string{
		"null", string(raw) + " {}", strings.Repeat(" ", 4097),
		strings.Replace(string(raw), `"service":`, `"Service":`, 1),
		strings.Replace(string(raw), `"service":`, `"unknown":"x","service":`, 1),
		strings.Replace(string(raw), `"service":`, `"service":"CRMFAgent","service":`, 1),
		strings.Replace(string(raw), `"service":"CRMFAgent"`, `"service":null`, 1),
		strings.Replace(string(raw), `,"service_sid_type":1`, "", 1),
		strings.Replace(string(raw), `"service_sid_type":1`, `"service_sid_type":null`, 1),
	} {
		if _, e = DecodePlan([]byte(s)); !errors.Is(e, ErrPlan) {
			t.Fatal("ambiguous/invalid plan accepted")
		}
	}
}
func TestEvidenceBindsOriginalIntentAndDestinationWithoutReadinessAuthority(t *testing.T) {
	p := samplePlan()
	o, e := observe(context.Background(), p, fixture(p))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = o.DigestFor(fixtureEffectID, p); e != nil {
		t.Fatal(e)
	}
	if _, e = o.DigestFor(uuid.New(), p); !errors.Is(e, ErrUnconfirmed) {
		t.Fatal("evidence rebound to another attempt")
	}
	q := p
	q.StateRoot += "-different"
	if _, e = o.DigestFor(fixtureEffectID, q); !errors.Is(e, ErrUnconfirmed) {
		t.Fatal("evidence rebound to another destination")
	}
	o.Service = Updater
	if _, e = o.DigestFor(fixtureEffectID, p); !errors.Is(e, ErrUnconfirmed) {
		t.Fatal("evidence rebound to another service")
	}
	if _, e = Observe(context.Background(), uuid.Nil, p); !errors.Is(e, ErrPlan) {
		t.Fatal("native observation without original intent permitted")
	}
}
