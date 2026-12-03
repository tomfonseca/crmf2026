package managed

import (
	"github.com/crmf/crmf/internal/shared/paircode"
	"strconv"
	"strings"
	"testing"
)

const profileJSON = `{"expected_tenant_id":"22222222-2222-4222-8222-222222222222","expected_store_id":"33333333-3333-4333-8333-333333333333","origin":"https://example.invalid","source":{"host":"127.0.0.1","port":3306,"database":"gerente","user":"crmf_reader","source_store":4,"timezone":"America/Sao_Paulo"},"interval_seconds":5400}`

const invalidCodeFixture = "IIIIIIII"

func TestInvalidCodeFixtureCannotReachEnrollment(t *testing.T) {
	if paircode.Valid(invalidCodeFixture) {
		t.Fatal("invalid-code fixture is inside the real pairing alphabet")
	}
}

func TestProfileIntervalBoundsAndLegacy(t *testing.T) {
	for _, seconds := range []int{10, 59, 60, 5400, 86400, -1, 0, 9, 86401} {
		t.Run(strconv.Itoa(seconds), func(t *testing.T) {
			p, e := ReadProfile(strings.NewReader(strings.Replace(profileJSON, `5400`, strconv.Itoa(seconds), 1)))
			valid := seconds >= 10 && seconds <= 86400
			if (e == nil) != valid || valid && p.IntervalSeconds != seconds {
				t.Fatalf("interval %d: profile=%+v err=%v", seconds, p, e)
			}
		})
	}
}

func TestProfileStrict(t *testing.T) {
	if _, e := ReadProfile(strings.NewReader(profileJSON)); e != nil {
		t.Fatal(e)
	}
	for _, bad := range []string{
		strings.Replace(profileJSON, `"origin":`, `"Origin":`, 1),
		strings.Replace(profileJSON, `"origin":`, `"origin":"https://wrong.invalid","origin":`, 1),
		strings.Replace(profileJSON, `"source":`, `"password":"secret","source":`, 1),
		strings.Replace(profileJSON, `"host":`, `"Host":`, 1),
		strings.Replace(profileJSON, `"source_store":4`, `"source_store":null`, 1),
		strings.Replace(profileJSON, `5400`, `9`, 1),
		strings.Replace(profileJSON, `https://example.invalid`, `http://example.invalid`, 1),
		profileJSON + `{}`, strings.Repeat(" ", 4097) + profileJSON,
	} {
		if _, e := ReadProfile(strings.NewReader(bad)); e == nil {
			t.Fatal("accepted invalid profile")
		}
	}
}
