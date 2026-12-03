package auth

import (
	"context"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"testing"
)

func TestInvitationInputShapeAndLocalOnlyConstructor(t *testing.T) {
	store := uuid.New()
	seller := "synthetic"
	for _, tc := range []struct {
		grants []NetworkUserGrant
		valid  bool
	}{
		{[]NetworkUserGrant{{Role: "network_admin"}}, true},
		{[]NetworkUserGrant{{Role: "store_manager", StoreID: &store}}, true},
		{[]NetworkUserGrant{{Role: "employee", StoreID: &store, SellerCode: &seller}}, true},
		{[]NetworkUserGrant{{Role: "platform_admin"}}, false},
		{[]NetworkUserGrant{{Role: "platform_support"}}, false},
		{[]NetworkUserGrant{{Role: "store_manager"}}, false},
		{[]NetworkUserGrant{{Role: "employee", StoreID: &store}}, false},
		{[]NetworkUserGrant{{Role: "network_admin", StoreID: &store}}, false},
		{[]NetworkUserGrant{{Role: "network_admin"}, {Role: "employee", StoreID: &store, SellerCode: &seller}}, false},
	} {
		in := InviteInput{Email: "synthetic@example.invalid", Name: "Synthetic", Grants: tc.grants}
		if got := validateInvite(in) == nil; got != tc.valid {
			t.Fatal("grant validation", tc)
		}
	}
	if _, err := NewLocalInvitations(&Engine{}, nil, true); err == nil {
		t.Fatal("missing quota admitted")
	}
	if _, err := NewLocalInvitations(&Engine{}, func(context.Context, pgx.Tx) (int, bool, error) { return 1, true, nil }, false); err == nil {
		t.Fatal("production local capture admitted")
	}
}
