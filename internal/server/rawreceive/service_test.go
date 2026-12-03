package rawreceive

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/server/deviceauth"
)

func TestPolicyRejectsV2Announcement(t *testing.T) {
	const base = `{"schema_version":2,"stream":"sales_items","track":"cold","sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","size_bytes":128,"row_count":0,"window_from":"2026-01-01","window_to":"2026-01-02","connector_version":"synthetic-1"`
	for name, fields := range map[string]string{
		"snapshot": `,"mode":"snapshot","watermark_from":0,"watermark_to":0}`,
		"delta":    `,"mode":"delta","watermark_from":7,"watermark_to":8}`,
	} {
		t.Run(name, func(t *testing.T) {
			a, err := batchmeta.Decode(strings.NewReader(base + fields))
			if err != nil {
				t.Fatal("test requires a valid v2 announcement", err)
			}
			// A nil transaction ensures rejection precedes all database work.
			s := &Service{}
			if err = s.policy(context.Background(), nil, deviceauth.Principal{}, a); !errors.Is(err, ErrInvalid) {
				t.Fatalf("receiver must still accept only v1: %v", err)
			}
		})
	}
}
