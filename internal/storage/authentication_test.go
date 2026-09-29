package storage

import (
	"testing"
	"time"

	"github.com/nuxencs/seigo/internal/auth"
)

func TestAdministratorRecoveryRevokesSessions(t *testing.T) {
	testDatabases(t, func(t *testing.T, databaseURL string) {
		store, err := Open(t.Context(), databaseURL)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = store.Close() })
		now := time.Now()
		if _, err := store.CreateOperator(t.Context(), "administrator", "old-hash", now); err != nil {
			t.Fatal(err)
		}
		digest := []byte("01234567890123456789012345678901")
		if err := store.CreateSession(t.Context(), auth.SessionRecord{Digest: digest, OperatorID: 1, CreatedAt: now, ExpiresAt: now.Add(time.Hour), Method: "password"}); err != nil {
			t.Fatal(err)
		}
		operator, err := store.RecoverAdministrator(t.Context(), "new-hash", true)
		if err != nil {
			t.Fatal(err)
		}
		if operator.Username != "administrator" || operator.PasswordHash != "new-hash" {
			t.Fatal("recovery must retain the administrator and replace the credential")
		}
		if _, err := store.SessionByDigest(t.Context(), digest, now); err == nil {
			t.Fatal("recovery left an old session active")
		}
		settings, err := store.AuthenticationSettings(t.Context())
		if err != nil || !settings.PasswordEnabled {
			t.Fatalf("recovery must enable local login: %v", err)
		}
	})
}

func TestAuthenticationReplacementIsAtomic(t *testing.T) {
	testDatabases(t, func(t *testing.T, databaseURL string) {
		store, err := Open(t.Context(), databaseURL)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = store.Close() })
		now := time.Now()
		if _, err := store.CreateOperator(t.Context(), "administrator", "hash", now); err != nil {
			t.Fatal(err)
		}
		oldDigest := []byte("old-session")
		if err := store.CreateSession(t.Context(), auth.SessionRecord{Digest: oldDigest, OperatorID: 1, CreatedAt: now, ExpiresAt: now.Add(time.Hour), Method: "password"}); err != nil {
			t.Fatal(err)
		}
		change := auth.AuthenticationChange{Settings: auth.StoredSettings{PasswordEnabled: false, EncryptedOIDC: []byte("encrypted-config")}, Policy: "new-identity", Session: &auth.SessionRecord{Digest: []byte("new-session"), OperatorID: 999, Method: "oidc", CreatedAt: now, ExpiresAt: now.Add(time.Hour)}}
		if err := store.CommitAuthentication(t.Context(), change); err == nil {
			t.Fatal("invalid session insert succeeded")
		}
		settings, err := store.AuthenticationSettings(t.Context())
		if err != nil || !settings.PasswordEnabled || len(settings.EncryptedOIDC) != 0 {
			t.Fatalf("failed replacement changed settings: %v", err)
		}
		if _, err := store.SessionByDigest(t.Context(), oldDigest, now); err != nil {
			t.Fatalf("failed replacement revoked old session: %v", err)
		}
		change.Session.OperatorID = 1
		if err := store.CommitAuthentication(t.Context(), change); err != nil {
			t.Fatal(err)
		}
		if _, err := store.SessionByDigest(t.Context(), oldDigest, now); err == nil {
			t.Fatal("old session survived replacement")
		}
		session, err := store.SessionByDigest(t.Context(), change.Session.Digest, now)
		if err != nil || session.Method != "oidc" {
			t.Fatalf("replacement session missing: %v", err)
		}
		if err := store.ApplyAuthenticationPolicy(t.Context(), "new-identity", false); err != nil {
			t.Fatal(err)
		}
		if _, err := store.SessionByDigest(t.Context(), change.Session.Digest, now); err != nil {
			t.Fatal("unchanged policy revoked session")
		}
		if err := store.ApplyAuthenticationPolicy(t.Context(), "changed-identity", false); err != nil {
			t.Fatal(err)
		}
		if _, err := store.SessionByDigest(t.Context(), change.Session.Digest, now); err == nil {
			t.Fatal("changed policy retained session")
		}
	})
}

func TestPasswordDisablementAndEnvironmentRecovery(t *testing.T) {
	testDatabases(t, func(t *testing.T, databaseURL string) {
		store, err := Open(t.Context(), databaseURL)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = store.Close() })
		if err := store.ApplyAuthenticationPolicy(t.Context(), "oidc-only", true); err != nil {
			t.Fatal(err)
		}
		now := time.Now()
		for _, method := range []string{"password", "oidc"} {
			if err := store.CreateSession(t.Context(), auth.SessionRecord{Digest: []byte(method), OperatorID: 1, CreatedAt: now, ExpiresAt: now.Add(time.Hour), Method: method}); err != nil {
				t.Fatal(err)
			}
		}
		if err := store.CommitAuthentication(t.Context(), auth.AuthenticationChange{Settings: auth.StoredSettings{PasswordEnabled: false}, Policy: "oidc-only", RevokeMethod: "password"}); err != nil {
			t.Fatal(err)
		}
		if _, err := store.SessionByDigest(t.Context(), []byte("password"), now); err == nil {
			t.Fatal("password session survived disablement")
		}
		if _, err := store.SessionByDigest(t.Context(), []byte("oidc"), now); err != nil {
			t.Fatal("OIDC session was revoked")
		}
		if _, err := store.RecoverAdministrator(t.Context(), "new-hash", false); err != nil {
			t.Fatal(err)
		}
		settings, err := store.AuthenticationSettings(t.Context())
		if err != nil || settings.PasswordEnabled {
			t.Fatal("environment recovery enabled saved password login")
		}
		if _, err := store.SessionByDigest(t.Context(), []byte("oidc"), now); err == nil {
			t.Fatal("recovery retained OIDC session")
		}
	})
}
