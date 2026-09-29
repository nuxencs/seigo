package auth

import (
	"errors"
	"testing"
	"time"
)

func TestOIDCExpiredTransactionCannotReachProvider(t *testing.T) {
	now := time.Now()
	service := NewService(nil, time.Hour)
	service.now = func() time.Time { return now }
	service.transactions["state"] = oidcTransaction{browserToken: "browser", expires: now}
	if _, err := service.CompleteOIDC(t.Context(), "state", "browser", "code"); !errors.Is(err, ErrOIDCTransaction) {
		t.Fatalf("expired transaction error = %v", err)
	}
	if _, err := service.CompleteOIDC(t.Context(), "state", "browser", "code"); !errors.Is(err, ErrOIDCTransaction) {
		t.Fatalf("expired transaction replay error = %v", err)
	}
}
