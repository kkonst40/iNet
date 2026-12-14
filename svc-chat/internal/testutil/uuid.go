package testutil

import (
	"testing"
	"uuid"
)

var (
	UserID      = uuid.MustParse("018f95a6-8d28-7000-8000-000000000001")
	OtherUserID = uuid.MustParse("018f95a6-8d28-7000-8000-000000000002")
	AdminID     = uuid.MustParse("018f95a6-8d28-7000-8000-000000000003")
	ChatID      = uuid.MustParse("018f95a6-8d28-7000-8000-000000000004")
	OtherChatID = uuid.MustParse("018f95a6-8d28-7000-8000-000000000005")
	MessageID   = uuid.MustParse("018f95a6-8d28-7000-8000-000000000006")
	SessionID   = uuid.MustParse("018f95a6-8d28-7000-8000-000000000007")
)

func MustUUID(t *testing.T, value string) uuid.UUID {
	t.Helper()

	id, err := uuid.Parse(value)
	if err != nil {
		t.Fatalf("parse UUID %q: %v", value, err)
	}

	return id
}

func NewUUID(t *testing.T) uuid.UUID {
	t.Helper()

	return uuid.NewV7()
}
