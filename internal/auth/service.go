package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/nuxencs/seigo/internal/secrets"
)

var (
	ErrAlreadyConfigured  = errors.New("operator account is already configured")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrInvalidSession     = errors.New("invalid session")
)

type Operator struct {
	ID           int64
	Username     string
	PasswordHash string
	CreatedAt    time.Time
}

type Session struct {
	OperatorID int64
	Username   string
	ExpiresAt  time.Time
	Method     string
}

type Repository interface {
	HasOperator(context.Context) (bool, error)
	CreateOperator(context.Context, string, string, time.Time) (Operator, error)
	OperatorByUsername(context.Context, string) (Operator, error)
	CreateSession(context.Context, SessionRecord) error
	SessionByDigest(context.Context, []byte, time.Time) (Session, error)
	DeleteSession(context.Context, []byte) error
	Administrator(context.Context) (Operator, error)
	AuthenticationSettings(context.Context) (StoredSettings, error)
	ApplyAuthenticationPolicy(context.Context, string, bool) error
	CommitAuthentication(context.Context, AuthenticationChange) error
}

type Service struct {
	repository   Repository
	ttl          time.Duration
	now          func() time.Time
	mu           sync.RWMutex
	config       LoginConfig
	environment  bool
	secrets      *secrets.Manager
	transactions map[string]oidcTransaction
	revision     uint64
}

func NewService(repository Repository, ttl time.Duration) *Service {
	return &Service{repository: repository, ttl: ttl, now: time.Now, config: LoginConfig{PasswordEnabled: true}, transactions: make(map[string]oidcTransaction)}
}

func (service *Service) Setup(ctx context.Context, username, password string) (string, Session, error) {
	service.mu.Lock()
	defer service.mu.Unlock()
	if !service.config.PasswordEnabled {
		return "", Session{}, ErrAlreadyConfigured
	}
	username, err := normalizeUsername(username)
	if err != nil {
		return "", Session{}, err
	}

	hasOperator, err := service.repository.HasOperator(ctx)
	if err != nil {
		return "", Session{}, fmt.Errorf("check operator: %w", err)
	}
	if hasOperator {
		return "", Session{}, ErrAlreadyConfigured
	}

	passwordHash, err := HashPassword(password)
	if err != nil {
		return "", Session{}, err
	}
	now := service.now().UTC()
	operator, err := service.repository.CreateOperator(ctx, username, passwordHash, now)
	if err != nil {
		return "", Session{}, fmt.Errorf("create operator: %w", err)
	}
	return service.newSession(ctx, operator, now, "password")
}

func (service *Service) Login(ctx context.Context, username, password string) (string, Session, error) {
	service.mu.RLock()
	defer service.mu.RUnlock()
	if !service.config.PasswordEnabled {
		return "", Session{}, ErrInvalidCredentials
	}
	username = strings.TrimSpace(username)
	operator, err := service.repository.OperatorByUsername(ctx, username)
	if err != nil {
		return "", Session{}, ErrInvalidCredentials
	}

	valid, err := VerifyPassword(password, operator.PasswordHash)
	if err != nil || !valid {
		return "", Session{}, ErrInvalidCredentials
	}

	return service.newSession(ctx, operator, service.now().UTC(), "password")
}

func (service *Service) Authenticate(ctx context.Context, token string) (Session, error) {
	if token == "" {
		return Session{}, ErrInvalidSession
	}
	session, err := service.repository.SessionByDigest(ctx, digestToken(token), service.now().UTC())
	if err != nil {
		return Session{}, ErrInvalidSession
	}
	return session, nil
}

func (service *Service) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	return service.repository.DeleteSession(ctx, digestToken(token))
}

func (service *Service) IsConfigured(ctx context.Context) (bool, error) {
	return service.repository.HasOperator(ctx)
}

func (service *Service) newSession(ctx context.Context, operator Operator, now time.Time, method string) (string, Session, error) {
	token, session, record, err := prepareSession(operator, now, service.ttl, method)
	if err != nil {
		return "", Session{}, err
	}
	if err := service.repository.CreateSession(ctx, record); err != nil {
		return "", Session{}, fmt.Errorf("store session: %w", err)
	}
	return token, session, nil
}

func prepareSession(operator Operator, now time.Time, ttl time.Duration, method string) (string, Session, SessionRecord, error) {
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return "", Session{}, SessionRecord{}, fmt.Errorf("generate session token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(tokenBytes)
	expiresAt := now.Add(ttl)
	session := Session{OperatorID: operator.ID, Username: operator.Username, ExpiresAt: expiresAt, Method: method}
	record := SessionRecord{Digest: digestToken(token), OperatorID: operator.ID, CreatedAt: now, ExpiresAt: expiresAt, Method: method}
	return token, session, record, nil
}

func digestToken(token string) []byte {
	digest := sha256.Sum256([]byte(token))
	return digest[:]
}

func normalizeUsername(username string) (string, error) {
	username = strings.TrimSpace(username)
	length := len([]rune(username))
	if length < 3 || length > 64 {
		return "", errors.New("username must contain between 3 and 64 characters")
	}
	return username, nil
}
