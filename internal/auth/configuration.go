package auth

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

const OIDCCallbackPath = "/api/v1/oidc/callback"

// LoginConfig is a complete authentication policy from one configuration source.
type LoginConfig struct {
	PasswordEnabled bool        `json:"password_enabled"`
	OIDC            *OIDCConfig `json:"oidc"`
}

// StoredSettings keeps the UI configuration separate from environment overrides.
type StoredSettings struct {
	PasswordEnabled bool
	EncryptedOIDC   []byte
}

type SessionRecord struct {
	Digest     []byte
	OperatorID int64
	Method     string
	CreatedAt  time.Time
	ExpiresAt  time.Time
}

// AuthenticationChange commits policy, revocation, and an optional replacement session atomically.
type AuthenticationChange struct {
	Settings     StoredSettings
	Policy       string
	RevokeMethod string
	Session      *SessionRecord
}

// OIDCConfig contains credentials; use SettingsView for browser responses.
type OIDCConfig struct {
	Name         string `json:"name"`
	IssuerURL    string `json:"issuer_url"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	Subject      string `json:"subject"`
	PublicURL    string `json:"public_url"`
}

func (config OIDCConfig) CallbackURL() string {
	return strings.TrimSuffix(config.PublicURL, "/") + OIDCCallbackPath
}

func (config OIDCConfig) Validate(requireSubject bool) error {
	if strings.TrimSpace(config.ClientID) == "" || config.ClientSecret == "" {
		return errors.New("OIDC client ID and client secret are required")
	}
	if requireSubject && strings.TrimSpace(config.Subject) == "" {
		return errors.New("OIDC administrator subject is required")
	}
	if utf8.RuneCountInString(config.Name) > 80 {
		return errors.New("OIDC provider name must be at most 80 characters")
	}
	for _, field := range []struct{ name, value string }{{"issuer", config.IssuerURL}, {"public application", config.PublicURL}} {
		parsed, err := url.Parse(field.value)
		if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
			return fmt.Errorf("OIDC %s URL must be an absolute URL without credentials, query, or fragment", field.name)
		}
		if parsed.Scheme != "https" && !(parsed.Scheme == "http" && isLoopback(parsed.Hostname())) {
			return fmt.Errorf("OIDC %s URL requires HTTPS except on loopback", field.name)
		}
		if field.name == "public application" && parsed.Path != "" && parsed.Path != "/" {
			return errors.New("OIDC public application URL must not contain a path")
		}
	}
	return nil
}

func isLoopback(host string) bool {
	return host == "localhost" || net.ParseIP(host).IsLoopback()
}
