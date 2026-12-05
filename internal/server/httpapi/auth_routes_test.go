package httpapi

import (
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/server/auth"
	"github.com/getkin/kin-openapi/openapi3"
)

// Read the source contract, not a second hand-maintained route list or the
// generated snapshot: adding any application endpoint must update CORS policy.
func TestAuthRoutesCoverApplicationOpenAPI(t *testing.T) {
	_, here, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("locate application contract")
	}
	spec, err := openapi3.NewLoader().LoadFromFile(filepath.Join(filepath.Dir(here), "../../../api/app.openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	parameter := regexp.MustCompile(`\{[^}]+\}`)
	counts := map[auth.Realm]int{}
	for template, item := range spec.Paths.Map() {
		if !strings.HasPrefix(template, "/v1/") {
			continue
		}
		t.Run(template, func(t *testing.T) {
			expectedRealm := auth.Tenant
			if strings.HasPrefix(template, "/v1/hq/") {
				expectedRealm = auth.Platform
			}
			counts[expectedRealm]++
			path := parameter.ReplaceAllString(template, "00000000-0000-7000-8000-000000000001")
			realm, methods, found := authRoute(path)
			if !found {
				t.Fatalf("authRoute missing %s (%s)", template, expectedRealm)
			}
			if realm != expectedRealm {
				t.Errorf("realm=%s, want %s", realm, expectedRealm)
			}
			expected := make([]string, 0, len(item.Operations()))
			for method := range item.Operations() {
				expected = append(expected, strings.ToUpper(method))
			}
			actual := strings.Split(methods, ",")
			for i := range actual {
				actual[i] = strings.TrimSpace(actual[i])
			}
			slices.Sort(expected)
			slices.Sort(actual)
			if !slices.Equal(actual, expected) {
				t.Errorf("authRoute methods=%v, OpenAPI methods=%v", actual, expected)
			}
		})
	}
	if counts[auth.Platform] == 0 || counts[auth.Tenant] == 0 {
		t.Fatal("both application realms must be checked")
	}
}
