package httpapi

import (
	"context"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/server/app"
	"github.com/google/uuid"
)

func TestEnrollmentConflictMetadataFailsClosedWithoutPlatformPrincipal(t *testing.T) {
	owner := &app.SourceStoreTakenError{StoreID: uuid.New(), StoreCode: "secret-code", StoreName: "Private store name"}
	h := &handler{}
	for _, err := range []error{owner, fmt.Errorf("wrapped: %w", owner), app.ErrDeviceEnrollmentConflict, app.ErrStoreConflict, app.ErrStoreUnavailable} {
		w := httptest.NewRecorder()
		h.enrollmentCreationError(context.Background(), w, err)
		if strings.Contains(w.Body.String(), `"conflict"`) || strings.Contains(w.Body.String(), owner.StoreID.String()) || strings.Contains(w.Body.String(), owner.StoreCode) || strings.Contains(w.Body.String(), owner.StoreName) {
			t.Fatal("owner disclosed without a platform principal")
		}
	}
	w := httptest.NewRecorder()
	h.enrollmentError(w, owner)
	if w.Code != 409 || strings.Contains(w.Body.String(), `"conflict"`) {
		t.Fatal("generic handler exposed specialized metadata")
	}
}
