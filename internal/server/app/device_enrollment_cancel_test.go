package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/server/auth"
	"github.com/google/uuid"
)

func TestCancelEnrollmentRequiresPlatformBeforeStorage(t *testing.T) {
	s := &StoreCatalog{}
	if e := s.CancelDeviceEnrollment(context.Background(), uuid.New(), uuid.New()); !errors.Is(e, auth.ErrForbidden) {
		t.Fatal(e)
	}
	if e := sourceStoreConflict(context.Background(), nil, uuid.New(), uuid.New(), nil); e != nil {
		t.Fatal("absent branch is not a conflict", e)
	}
}
func TestSourceStoreTakenErrorPreservesGenericClassification(t *testing.T) {
	e := &SourceStoreTakenError{StoreID: uuid.New(), StoreCode: "synthetic-code", StoreName: "Synthetic store name"}
	wrapped := fmt.Errorf("enrollment: %w", e)
	var got *SourceStoreTakenError
	if !errors.Is(wrapped, ErrDeviceEnrollmentConflict) || !errors.As(wrapped, &got) || got.StoreID != e.StoreID {
		t.Fatal("classification lost")
	}
	if strings.Contains(e.Error(), e.StoreName) || strings.Contains(e.Error(), e.StoreCode) || strings.Contains(e.Error(), e.StoreID.String()) {
		t.Fatal("metadata in error log")
	}
}
