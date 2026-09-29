package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

const OIDCTransactionTTL = 10 * time.Minute

var (
	ErrOIDCUnavailable = errors.New("the identity provider is unavailable; try signing in again")
	ErrOIDCTransaction = errors.New("the sign-in request is invalid or expired; start again")
	ErrOIDCIdentity    = errors.New("this identity is not the configured administrator")
)

type oidcTransaction struct {
	config       OIDCConfig
	oauth        oauth2.Config
	provider     *oidc.Provider
	browserToken string
	nonce        string
	verifier     string
	expires      time.Time
	revision     uint64
	initiator    []byte
}

type Authorization struct {
	URL          string
	State        string
	BrowserToken string
	Secure       bool
}

func oidcContext(ctx context.Context) context.Context {
	return oidc.ClientContext(ctx, &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(request *http.Request, via []*http.Request) error {
		if len(via) >= 10 || !secureProviderURL(request.URL.String()) {
			return ErrOIDCUnavailable
		}
		return nil
	}})
}

func secureProviderURL(raw string) bool {
	parsed, err := url.Parse(raw)
	return err == nil && parsed.Host != "" && parsed.User == nil && parsed.Fragment == "" &&
		(parsed.Scheme == "https" || (parsed.Scheme == "http" && isLoopback(parsed.Hostname())))
}

func (service *Service) BeginOIDC(ctx context.Context) (Authorization, error) {
	return service.beginOIDC(ctx, nil, "")
}

func (service *Service) BeginOIDCLink(ctx context.Context, sessionToken string, config OIDCConfig) (Authorization, error) {
	return service.beginOIDC(ctx, &config, sessionToken)
}

func (service *Service) beginOIDC(ctx context.Context, candidate *OIDCConfig, sessionToken string) (Authorization, error) {
	service.mu.Lock()
	for state, transaction := range service.transactions {
		if !service.now().Before(transaction.expires) {
			delete(service.transactions, state)
		}
	}
	if (candidate == nil && service.config.OIDC == nil) || len(service.transactions) >= 128 {
		service.mu.Unlock()
		return Authorization{}, ErrOIDCUnavailable
	}
	var config OIDCConfig
	var initiator []byte
	if candidate != nil {
		if service.environment {
			service.mu.Unlock()
			return Authorization{}, ErrEnvironmentManaged
		}
		initiator = digestToken(sessionToken)
		if _, err := service.repository.SessionByDigest(ctx, initiator, service.now()); err != nil {
			service.mu.Unlock()
			return Authorization{}, ErrInvalidSession
		}
		config = *candidate
		config.Subject = ""
		if config.Name == "" {
			config.Name = "OpenID Connect"
		}
		if current := service.config.OIDC; config.ClientSecret == "" && current != nil && config.IssuerURL == current.IssuerURL && config.ClientID == current.ClientID {
			config.ClientSecret = current.ClientSecret
		}
		if err := config.Validate(false); err != nil {
			service.mu.Unlock()
			return Authorization{}, err
		}
	} else {
		config = *service.config.OIDC
	}
	revision := service.revision
	service.mu.Unlock()
	provider, err := oidc.NewProvider(oidcContext(ctx), config.IssuerURL)
	if err != nil {
		return Authorization{}, ErrOIDCUnavailable
	}
	endpoint := provider.Endpoint()
	var metadata struct {
		JWKSURL string `json:"jwks_uri"`
	}
	if err := provider.Claims(&metadata); err != nil || !secureProviderURL(endpoint.AuthURL) || !secureProviderURL(endpoint.TokenURL) || !secureProviderURL(metadata.JWKSURL) {
		return Authorization{}, ErrOIDCUnavailable
	}
	oauth := oauth2.Config{ClientID: config.ClientID, ClientSecret: config.ClientSecret, Endpoint: endpoint, RedirectURL: config.CallbackURL(), Scopes: []string{oidc.ScopeOpenID, "profile", "email"}}
	state, browserToken, nonce, verifier := rand.Text(), rand.Text(), rand.Text(), oauth2.GenerateVerifier()
	service.mu.Lock()
	defer service.mu.Unlock()
	if service.revision != revision || len(service.transactions) >= 128 {
		return Authorization{}, ErrOIDCTransaction
	}
	service.transactions[state] = oidcTransaction{config: config, oauth: oauth, provider: provider, browserToken: browserToken, nonce: nonce, verifier: verifier, expires: service.now().Add(OIDCTransactionTTL), revision: revision, initiator: initiator}
	return Authorization{URL: oauth.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)), State: state, BrowserToken: browserToken, Secure: strings.HasPrefix(config.PublicURL, "https://")}, nil
}

type OIDCLoginResult struct {
	Token   string
	Session Session
	Linked  bool
}

func (service *Service) CompleteOIDC(ctx context.Context, state, browserToken, code string) (OIDCLoginResult, error) {
	service.mu.Lock()
	transaction, found := service.transactions[state]
	if !found || subtle.ConstantTimeCompare([]byte(transaction.browserToken), []byte(browserToken)) != 1 {
		service.mu.Unlock()
		return OIDCLoginResult{}, ErrOIDCTransaction
	}
	delete(service.transactions, state)
	service.mu.Unlock()
	if !service.now().Before(transaction.expires) || code == "" {
		return OIDCLoginResult{}, ErrOIDCTransaction
	}
	ctx = oidcContext(ctx)
	token, err := transaction.oauth.Exchange(ctx, code, oauth2.VerifierOption(transaction.verifier))
	if err != nil {
		return OIDCLoginResult{}, ErrOIDCUnavailable
	}
	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok {
		return OIDCLoginResult{}, ErrOIDCIdentity
	}
	idToken, err := transaction.provider.Verifier(&oidc.Config{ClientID: transaction.config.ClientID}).Verify(ctx, rawIDToken)
	if err != nil || idToken.Issuer != transaction.config.IssuerURL || idToken.Subject == "" || (transaction.initiator == nil && idToken.Subject != transaction.config.Subject) || idToken.Nonce != transaction.nonce {
		return OIDCLoginResult{}, ErrOIDCIdentity
	}
	var claims struct {
		AuthorizedParty string `json:"azp"`
	}
	if err := idToken.Claims(&claims); err != nil ||
		(len(idToken.Audience) > 1 && claims.AuthorizedParty != transaction.config.ClientID) ||
		(claims.AuthorizedParty != "" && claims.AuthorizedParty != transaction.config.ClientID) {
		return OIDCLoginResult{}, ErrOIDCIdentity
	}
	service.mu.Lock()
	defer service.mu.Unlock()
	if transaction.revision != service.revision {
		return OIDCLoginResult{}, ErrOIDCTransaction
	}
	if transaction.initiator != nil {
		if _, err := service.repository.SessionByDigest(ctx, transaction.initiator, service.now()); err != nil {
			return OIDCLoginResult{}, ErrOIDCTransaction
		}
	}
	operator, err := service.repository.Administrator(ctx)
	if err != nil {
		return OIDCLoginResult{}, ErrOIDCIdentity
	}
	if transaction.initiator != nil {
		config := service.config
		transaction.config.Subject = idToken.Subject
		config.OIDC = &transaction.config
		token, session, record, err := prepareSession(operator, service.now().UTC(), service.ttl, "oidc")
		if err != nil {
			return OIDCLoginResult{}, err
		}
		if err := service.commitConfiguration(ctx, config, "", &record); err != nil {
			return OIDCLoginResult{}, err
		}
		return OIDCLoginResult{Token: token, Session: session, Linked: true}, nil
	}
	sessionToken, session, err := service.newSession(ctx, operator, service.now().UTC(), "oidc")
	return OIDCLoginResult{Token: sessionToken, Session: session}, err
}
