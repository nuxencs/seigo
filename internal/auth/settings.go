package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"strings"

	"github.com/nuxencs/seigo/internal/secrets"
)

const oidcSecretPurpose = "administrator-oidc-configuration"

// Configure loads one policy without contacting the identity provider.
func (service *Service) Configure(ctx context.Context, manager *secrets.Manager, environment *LoginConfig) error {
	service.mu.Lock()
	defer service.mu.Unlock()
	stored, err := service.repository.AuthenticationSettings(ctx)
	if err != nil {
		return err
	}
	config := LoginConfig{PasswordEnabled: stored.PasswordEnabled}
	if environment != nil {
		config = *environment
	} else if len(stored.EncryptedOIDC) > 0 {
		plaintext, err := manager.Open(stored.EncryptedOIDC, oidcSecretPurpose)
		if err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(plaintext), &config.OIDC); err != nil {
			return errors.New("saved OIDC configuration is invalid")
		}
	}
	if config.OIDC != nil {
		copied := *config.OIDC
		config.OIDC = &copied
		if err := config.OIDC.Validate(true); err != nil {
			return err
		}
	} else if !config.PasswordEnabled {
		return errors.New("no login method is configured; stop seigo and run seigo auth recover")
	}
	configured, err := service.repository.HasOperator(ctx)
	if err != nil {
		return err
	}
	if configured && config.PasswordEnabled {
		operator, err := service.repository.Administrator(ctx)
		if err != nil {
			return err
		}
		if operator.PasswordHash == "" {
			return errors.New("no local password exists; stop seigo and run seigo auth recover")
		}
	}
	if err := service.repository.ApplyAuthenticationPolicy(ctx, policyFingerprint(config), !config.PasswordEnabled); err != nil {
		return err
	}
	service.config, service.secrets, service.environment = config, manager, environment != nil
	service.revision++
	clear(service.transactions)
	return nil
}

type LoginMethods struct {
	PasswordEnabled bool   `json:"password_enabled"`
	OIDCEnabled     bool   `json:"oidc_enabled"`
	ProviderName    string `json:"provider_name"`
}

func (service *Service) LoginMethods() LoginMethods {
	service.mu.RLock()
	defer service.mu.RUnlock()
	methods := LoginMethods{PasswordEnabled: service.config.PasswordEnabled, OIDCEnabled: service.config.OIDC != nil}
	if service.config.OIDC != nil {
		methods.ProviderName = service.config.OIDC.Name
	}
	return methods
}

func (service *Service) RequiresSecureCookie() bool {
	service.mu.RLock()
	defer service.mu.RUnlock()
	return service.config.OIDC != nil && strings.HasPrefix(service.config.OIDC.PublicURL, "https://")
}

var ErrEnvironmentManaged = errors.New("authentication is managed by environment variables")

type OIDCSettingsView struct {
	Name             string `json:"name"`
	IssuerURL        string `json:"issuer_url"`
	ClientID         string `json:"client_id"`
	Subject          string `json:"subject"`
	PublicURL        string `json:"public_url"`
	CallbackURL      string `json:"callback_url"`
	SecretConfigured bool   `json:"secret_configured"`
}

type SettingsView struct {
	Source             string            `json:"source"`
	PasswordEnabled    bool              `json:"password_enabled"`
	PasswordConfigured bool              `json:"password_configured"`
	SessionMethod      string            `json:"session_method"`
	OIDC               *OIDCSettingsView `json:"oidc"`
}

func (service *Service) Settings(ctx context.Context, session Session) (SettingsView, error) {
	service.mu.RLock()
	defer service.mu.RUnlock()
	operator, err := service.repository.Administrator(ctx)
	if err != nil {
		return SettingsView{}, err
	}
	view := SettingsView{Source: "settings", PasswordEnabled: service.config.PasswordEnabled, PasswordConfigured: operator.PasswordHash != "", SessionMethod: session.Method}
	if service.environment {
		view.Source = "environment"
	}
	if config := service.config.OIDC; config != nil {
		view.OIDC = &OIDCSettingsView{Name: config.Name, IssuerURL: config.IssuerURL, ClientID: config.ClientID, Subject: config.Subject, PublicURL: config.PublicURL, CallbackURL: config.CallbackURL(), SecretConfigured: config.ClientSecret != ""}
	}
	return view, nil
}

func (service *Service) SetPasswordLogin(ctx context.Context, sessionToken string, enabled bool) error {
	service.mu.Lock()
	defer service.mu.Unlock()
	if service.environment {
		return ErrEnvironmentManaged
	}
	session, err := service.repository.SessionByDigest(ctx, digestToken(sessionToken), service.now())
	if err != nil {
		return ErrInvalidSession
	}
	if !enabled && (session.Method != "oidc" || service.config.OIDC == nil) {
		return errors.New("sign in with OIDC before disabling password login")
	}
	operator, err := service.repository.Administrator(ctx)
	if err != nil {
		return err
	}
	if enabled && operator.PasswordHash == "" {
		return errors.New("create a local password with seigo auth recover first")
	}
	if service.config.PasswordEnabled == enabled {
		return nil
	}
	config := service.config
	config.PasswordEnabled = enabled
	return service.commitConfiguration(ctx, config, "password", nil)
}

// commitConfiguration is called with the service lock held after authentication.
func (service *Service) commitConfiguration(ctx context.Context, config LoginConfig, revokeMethod string, session *SessionRecord) error {
	stored := StoredSettings{PasswordEnabled: config.PasswordEnabled}
	if config.OIDC != nil {
		payload, err := json.Marshal(config.OIDC)
		if err != nil {
			return err
		}
		stored.EncryptedOIDC, err = service.secrets.Seal(string(payload), oidcSecretPurpose)
		if err != nil {
			return err
		}
	}
	if err := service.repository.CommitAuthentication(ctx, AuthenticationChange{Settings: stored, Policy: policyFingerprint(config), RevokeMethod: revokeMethod, Session: session}); err != nil {
		return err
	}
	service.config = config
	service.revision++
	clear(service.transactions)
	return nil
}

func policyFingerprint(config LoginConfig) string {
	if config.OIDC == nil && config.PasswordEnabled {
		return "local"
	}
	identity := struct {
		Password        bool
		Issuer, Subject string
	}{Password: config.PasswordEnabled}
	if config.OIDC != nil {
		identity.Issuer, identity.Subject = config.OIDC.IssuerURL, config.OIDC.Subject
	}
	payload, _ := json.Marshal(identity)
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:])
}
