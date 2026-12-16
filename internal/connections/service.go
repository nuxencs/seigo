package connections

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/nuxencs/seigo/internal/id"
	"github.com/nuxencs/seigo/internal/providers"
	"github.com/nuxencs/seigo/internal/secrets"
)

var (
	ErrNotFound                     = errors.New("connection not found")
	ErrCredentialMissing            = errors.New("remote account credential is not ready")
	ErrCredentialProvisioning       = errors.New("remote account does not support credential provisioning")
	ErrCredentialAlreadyProvisioned = errors.New("remote account credential is already ready")
	ErrLibraryNotFound              = errors.New("library not found")
	ErrLibraryUnsupported           = errors.New("library is not supported")
	ErrSyncDirectionInvalid         = errors.New("sync_direction must be send_only or send_receive")
	ErrAccountSendOnly              = errors.New("the destination account is send-only; create a new preview or select Send and receive")
)

type SyncDirection string

const (
	SendOnly       SyncDirection = "send_only"
	SendAndReceive SyncDirection = "send_receive"
)

func (direction SyncDirection) Valid() bool {
	return direction == SendOnly || direction == SendAndReceive
}

type Connection struct {
	ID             string                 `json:"id"`
	Kind           providers.Kind         `json:"kind"`
	Name           string                 `json:"name"`
	BaseURL        string                 `json:"base_url"`
	ServerID       string                 `json:"server_id"`
	ServerName     string                 `json:"server_name"`
	ServerVersion  string                 `json:"server_version"`
	Status         string                 `json:"status"`
	StorageGroup   string                 `json:"storage_group"`
	SyncDirection  SyncDirection          `json:"sync_direction"`
	LastCheckedAt  time.Time              `json:"last_checked_at"`
	CreatedAt      time.Time              `json:"created_at"`
	UpdatedAt      time.Time              `json:"updated_at"`
	EncryptedToken []byte                 `json:"-"`
	Accounts       []RemoteAccount        `json:"accounts"`
	Libraries      []Library              `json:"libraries"`
	Capabilities   providers.Capabilities `json:"capabilities"`
}

type RemoteAccount struct {
	ID                    string                    `json:"id"`
	ConnectionID          string                    `json:"connection_id"`
	ConnectionName        string                    `json:"connection_name,omitempty"`
	ProviderKind          providers.Kind            `json:"provider_kind,omitempty"`
	RemoteID              string                    `json:"remote_id"`
	Name                  string                    `json:"name"`
	IsAdministrator       bool                      `json:"is_administrator"`
	IsDisabled            bool                      `json:"is_disabled"`
	CredentialState       providers.CredentialState `json:"credential_state"`
	SyncDirection         SyncDirection             `json:"sync_direction"`
	SyncDirectionOverride *SyncDirection            `json:"sync_direction_override"`
	EncryptedToken        []byte                    `json:"-"`
	LastSeenAt            time.Time                 `json:"last_seen_at"`
}

type Library struct {
	ID             string `json:"id"`
	ConnectionID   string `json:"connection_id"`
	RemoteID       string `json:"remote_id"`
	Name           string `json:"name"`
	CollectionType string `json:"collection_type"`
	Supported      bool   `json:"supported"`
	Enabled        bool   `json:"enabled"`
}

type CreateInput struct {
	Kind          providers.Kind
	Name          string
	BaseURL       string
	Token         string
	StorageGroup  string
	SyncDirection SyncDirection
}

type UpdateInput struct {
	Name         string
	BaseURL      string
	Token        string
	StorageGroup string
}

type Repository interface {
	SaveConnectionSnapshot(context.Context, Connection) error
	Connection(context.Context, string) (Connection, error)
	ListConnections(context.Context) ([]Connection, error)
	DeleteConnection(context.Context, string) error
	RemoteAccount(context.Context, string) (RemoteAccount, error)
	UpdateRemoteAccountCredential(context.Context, string, providers.CredentialState, []byte) error
	UpdateRemoteAccountSyncDirection(context.Context, string, *SyncDirection) error
	UpdateConnectionSyncDirection(context.Context, string, SyncDirection) error
	UpdateLibraryEnabled(context.Context, string, string, bool) error
}

type Service struct {
	repository     Repository
	providers      *providers.Registry
	secrets        *secrets.Manager
	now            func() time.Time
	directionMu    sync.RWMutex
	accountCacheMu sync.RWMutex
	accountCache   map[string]RemoteAccount
}

func NewService(repository Repository, registry *providers.Registry, secretManager *secrets.Manager) *Service {
	return &Service{
		repository: repository, providers: registry, secrets: secretManager,
		now: time.Now, accountCache: make(map[string]RemoteAccount),
	}
}

func (service *Service) Create(ctx context.Context, input CreateInput) (Connection, error) {
	direction := cmp.Or(input.SyncDirection, SendAndReceive)
	if !direction.Valid() {
		return Connection{}, ErrSyncDirectionInvalid
	}
	name := strings.TrimSpace(input.Name)
	if len([]rune(name)) < 2 || len([]rune(name)) > 80 {
		return Connection{}, errors.New("connection name must contain between 2 and 80 characters")
	}
	baseURL, err := providers.NormalizeBaseURL(input.BaseURL)
	if err != nil {
		return Connection{}, err
	}
	token := strings.TrimSpace(input.Token)
	if token == "" {
		return Connection{}, errors.New("access token is required")
	}
	if len(token) > 4096 {
		return Connection{}, errors.New("access token is too long")
	}
	storageGroup, err := normalizeStorageGroup(input.StorageGroup)
	if err != nil {
		return Connection{}, err
	}
	connectionID, err := id.New()
	if err != nil {
		return Connection{}, fmt.Errorf("generate connection ID: %w", err)
	}

	return service.buildSnapshot(ctx, Connection{
		ID:            connectionID,
		Kind:          input.Kind,
		Name:          name,
		BaseURL:       baseURL,
		StorageGroup:  storageGroup,
		SyncDirection: direction,
		CreatedAt:     service.now().UTC(),
	}, token)
}

func (service *Service) Refresh(ctx context.Context, connectionID string) (Connection, error) {
	connection, err := service.repository.Connection(ctx, connectionID)
	if err != nil {
		return Connection{}, err
	}
	token, err := service.secrets.Open(connection.EncryptedToken, connectionPurpose(connection.ID))
	if err != nil {
		return Connection{}, fmt.Errorf("open connection credential: %w", err)
	}
	return service.buildSnapshot(ctx, connection, token)
}

func (service *Service) Update(ctx context.Context, connectionID string, input UpdateInput) (Connection, error) {
	connection, err := service.repository.Connection(ctx, connectionID)
	if err != nil {
		return Connection{}, err
	}
	name := strings.TrimSpace(input.Name)
	if len([]rune(name)) < 2 || len([]rune(name)) > 80 {
		return Connection{}, errors.New("connection name must contain between 2 and 80 characters")
	}
	baseURL, err := providers.NormalizeBaseURL(input.BaseURL)
	if err != nil {
		return Connection{}, err
	}
	storageGroup, err := normalizeStorageGroup(input.StorageGroup)
	if err != nil {
		return Connection{}, err
	}
	token := strings.TrimSpace(input.Token)
	if token == "" {
		token, err = service.secrets.Open(connection.EncryptedToken, connectionPurpose(connection.ID))
		if err != nil {
			return Connection{}, fmt.Errorf("open connection credential: %w", err)
		}
	} else {
		if len(token) > 4096 {
			return Connection{}, errors.New("access token is too long")
		}
		connection.EncryptedToken = nil
	}
	connection.Name = name
	connection.BaseURL = baseURL
	connection.StorageGroup = storageGroup
	return service.buildSnapshot(ctx, connection, token)
}

func normalizeStorageGroup(value string) (string, error) {
	value = strings.Join(strings.Fields(value), " ")
	if len([]rune(value)) > 80 {
		return "", errors.New("shared storage group must contain 80 characters or fewer")
	}
	return value, nil
}

func (service *Service) List(ctx context.Context) ([]Connection, error) {
	items, err := service.repository.ListConnections(ctx)
	if err != nil {
		return nil, err
	}
	for index := range items {
		items[index].Capabilities, _ = providers.CapabilitiesFor(items[index].Kind)
	}
	return items, nil
}

func (service *Service) Delete(ctx context.Context, connectionID string) error {
	service.directionMu.Lock()
	defer service.directionMu.Unlock()
	err := service.repository.DeleteConnection(ctx, connectionID)
	service.accountCacheMu.Lock()
	clear(service.accountCache)
	service.accountCacheMu.Unlock()
	return err
}

// SetAccountSyncDirection clears the override when direction is nil.
func (service *Service) SetAccountSyncDirection(ctx context.Context, accountID string, direction *SyncDirection) (RemoteAccount, error) {
	if direction != nil && !direction.Valid() {
		return RemoteAccount{}, ErrSyncDirectionInvalid
	}
	// Complete existing provider writes before confirming a sync direction change.
	service.directionMu.Lock()
	defer service.directionMu.Unlock()
	if err := service.repository.UpdateRemoteAccountSyncDirection(ctx, accountID, direction); err != nil {
		return RemoteAccount{}, err
	}
	account, err := service.repository.RemoteAccount(ctx, accountID)
	service.accountCacheMu.Lock()
	if err == nil {
		if service.accountCache == nil {
			service.accountCache = make(map[string]RemoteAccount)
		}
		service.accountCache[accountID] = account
	} else {
		delete(service.accountCache, accountID)
	}
	service.accountCacheMu.Unlock()
	return account, err
}

func (service *Service) SetConnectionSyncDirection(ctx context.Context, connectionID string, direction SyncDirection) (Connection, error) {
	if !direction.Valid() {
		return Connection{}, ErrSyncDirectionInvalid
	}
	service.directionMu.Lock()
	defer service.directionMu.Unlock()
	if err := service.repository.UpdateConnectionSyncDirection(ctx, connectionID, direction); err != nil {
		return Connection{}, err
	}
	service.accountCacheMu.Lock()
	clear(service.accountCache)
	service.accountCacheMu.Unlock()
	connection, err := service.repository.Connection(ctx, connectionID)
	if err != nil {
		return Connection{}, err
	}
	connection.Capabilities, _ = providers.CapabilitiesFor(connection.Kind)
	return connection, nil
}

// WritePlaybackState checks the current sync direction, including when callers cache credentials.
func (service *Service) WritePlaybackState(ctx context.Context, accountID string, request providers.StateWriteRequest) error {
	service.directionMu.RLock()
	defer service.directionMu.RUnlock()
	service.accountCacheMu.RLock()
	account, cached := service.accountCache[accountID]
	service.accountCacheMu.RUnlock()
	if !cached {
		loaded, err := service.repository.RemoteAccount(ctx, accountID)
		if err != nil {
			return err
		}
		service.accountCacheMu.Lock()
		if service.accountCache == nil {
			service.accountCache = make(map[string]RemoteAccount)
		}
		service.accountCache[accountID] = loaded
		service.accountCacheMu.Unlock()
		account = loaded
	}
	if account.SyncDirection != SendAndReceive {
		return ErrAccountSendOnly
	}
	writer, err := service.providers.StateWriter(account.ProviderKind)
	if err != nil {
		return err
	}
	request.AccountRemoteID = account.RemoteID
	return writer.WritePlaybackState(ctx, request)
}

func (service *Service) SetLibraryEnabled(ctx context.Context, connectionID, libraryID string, enabled bool) (Connection, error) {
	connection, err := service.repository.Connection(ctx, connectionID)
	if err != nil {
		return Connection{}, err
	}
	found := false
	for _, library := range connection.Libraries {
		if library.ID != libraryID {
			continue
		}
		found = true
		if enabled && !library.Supported {
			return Connection{}, ErrLibraryUnsupported
		}
		break
	}
	if !found {
		return Connection{}, ErrLibraryNotFound
	}
	if err := service.repository.UpdateLibraryEnabled(ctx, connectionID, libraryID, enabled); err != nil {
		return Connection{}, err
	}
	connection, err = service.repository.Connection(ctx, connectionID)
	if err != nil {
		return Connection{}, err
	}
	connection.Capabilities, _ = providers.CapabilitiesFor(connection.Kind)
	return connection, nil
}

func (service *Service) ProvisionAccountCredential(ctx context.Context, accountID, pin string) (RemoteAccount, error) {
	account, err := service.repository.RemoteAccount(ctx, accountID)
	if err != nil {
		return RemoteAccount{}, err
	}
	if account.CredentialState != providers.CredentialRequiresPIN && account.CredentialState != providers.CredentialAccount {
		return RemoteAccount{}, ErrCredentialAlreadyProvisioned
	}
	connection, err := service.repository.Connection(ctx, account.ConnectionID)
	if err != nil {
		return RemoteAccount{}, err
	}
	provisioner, err := service.providers.AccountCredentialProvisioner(connection.Kind)
	if err != nil {
		return RemoteAccount{}, ErrCredentialProvisioning
	}
	adminToken, err := service.secrets.Open(connection.EncryptedToken, connectionPurpose(connection.ID))
	if err != nil {
		return RemoteAccount{}, fmt.Errorf("open connection credential: %w", err)
	}
	accountToken, err := provisioner.ProvisionAccountCredential(ctx, providers.AccountCredentialRequest{
		Endpoint: providers.Endpoint{BaseURL: connection.BaseURL, Token: adminToken}, ServerID: connection.ServerID,
		AccountRemoteID: account.RemoteID, PIN: pin,
	})
	if err != nil {
		return RemoteAccount{}, err
	}
	encrypted, err := service.secrets.Seal(accountToken, accountPurpose(account.ID))
	if err != nil {
		return RemoteAccount{}, fmt.Errorf("seal account credential: %w", err)
	}
	if err := service.repository.UpdateRemoteAccountCredential(ctx, account.ID, providers.CredentialAccount, encrypted); err != nil {
		return RemoteAccount{}, fmt.Errorf("save account credential: %w", err)
	}
	account.CredentialState = providers.CredentialAccount
	account.EncryptedToken = encrypted
	return account, nil
}

func (service *Service) InventoryAccess(ctx context.Context, accountID string) (Connection, RemoteAccount, providers.Endpoint, error) {
	account, err := service.repository.RemoteAccount(ctx, accountID)
	if err != nil {
		return Connection{}, RemoteAccount{}, providers.Endpoint{}, err
	}
	connection, err := service.repository.Connection(ctx, account.ConnectionID)
	if err != nil {
		return Connection{}, RemoteAccount{}, providers.Endpoint{}, err
	}
	var encrypted []byte
	var purpose string
	switch account.CredentialState {
	case providers.CredentialAccount:
		encrypted = account.EncryptedToken
		purpose = accountPurpose(account.ID)
	case providers.CredentialConnection:
		encrypted = connection.EncryptedToken
		purpose = connectionPurpose(connection.ID)
	default:
		return Connection{}, RemoteAccount{}, providers.Endpoint{}, ErrCredentialMissing
	}
	if len(encrypted) == 0 {
		return Connection{}, RemoteAccount{}, providers.Endpoint{}, ErrCredentialMissing
	}
	token, err := service.secrets.Open(encrypted, purpose)
	if err != nil {
		return Connection{}, RemoteAccount{}, providers.Endpoint{}, fmt.Errorf("open inventory credential: %w", err)
	}
	return connection, account, providers.Endpoint{BaseURL: connection.BaseURL, Token: token}, nil
}

// ConnectionAccess returns the connection credential. Account-specific
// credentials must not be used for server-wide operations such as session
// discovery because they can expose only that account's sessions.
func (service *Service) ConnectionAccess(ctx context.Context, connectionID string) (Connection, providers.Endpoint, error) {
	connection, err := service.repository.Connection(ctx, connectionID)
	if err != nil {
		return Connection{}, providers.Endpoint{}, err
	}
	if len(connection.EncryptedToken) == 0 {
		return Connection{}, providers.Endpoint{}, ErrCredentialMissing
	}
	token, err := service.secrets.Open(connection.EncryptedToken, connectionPurpose(connection.ID))
	if err != nil {
		return Connection{}, providers.Endpoint{}, fmt.Errorf("open connection credential: %w", err)
	}
	return connection, providers.Endpoint{BaseURL: connection.BaseURL, Token: token}, nil
}

func (service *Service) buildSnapshot(ctx context.Context, connection Connection, token string) (Connection, error) {
	adapter, err := service.providers.Adapter(connection.Kind)
	if err != nil {
		return Connection{}, err
	}
	endpoint := providers.Endpoint{BaseURL: connection.BaseURL, Token: token}
	server, err := adapter.Inspect(ctx, endpoint)
	if err != nil {
		return Connection{}, fmt.Errorf("test %s connection: %w", connection.Kind, err)
	}
	if server.ID == "" || server.Name == "" {
		return Connection{}, errors.New("provider returned an incomplete server identity")
	}
	accounts, err := adapter.DiscoverAccounts(ctx, endpoint, server)
	if err != nil {
		return Connection{}, fmt.Errorf("discover %s accounts: %w", connection.Kind, err)
	}
	libraries, err := adapter.DiscoverLibraries(ctx, endpoint)
	if err != nil {
		return Connection{}, fmt.Errorf("discover %s libraries: %w", connection.Kind, err)
	}

	now := service.now().UTC()
	connection.ServerID = server.ID
	connection.ServerName = server.Name
	connection.ServerVersion = server.Version
	connection.Status = "available"
	connection.LastCheckedAt = now
	connection.UpdatedAt = now
	connection.Capabilities, _ = providers.CapabilitiesFor(connection.Kind)
	if connection.CreatedAt.IsZero() {
		connection.CreatedAt = now
	}
	if len(connection.EncryptedToken) == 0 {
		connection.EncryptedToken, err = service.secrets.Seal(token, connectionPurpose(connection.ID))
		if err != nil {
			return Connection{}, fmt.Errorf("seal connection credential: %w", err)
		}
	}

	connection.Accounts = make([]RemoteAccount, 0, len(accounts))
	for _, account := range accounts {
		remoteAccount := RemoteAccount{
			ID:              id.Derive("remote-account", connection.ID, account.RemoteID),
			ConnectionID:    connection.ID,
			RemoteID:        account.RemoteID,
			Name:            account.Name,
			IsAdministrator: account.IsAdministrator,
			IsDisabled:      account.IsDisabled,
			CredentialState: account.CredentialState,
			LastSeenAt:      now,
		}
		if account.Token != "" {
			remoteAccount.EncryptedToken, err = service.secrets.Seal(account.Token, accountPurpose(remoteAccount.ID))
			if err != nil {
				return Connection{}, fmt.Errorf("seal account credential: %w", err)
			}
		}
		connection.Accounts = append(connection.Accounts, remoteAccount)
	}

	connection.Libraries = make([]Library, 0, len(libraries))
	for _, library := range libraries {
		connection.Libraries = append(connection.Libraries, Library{
			ID:             id.Derive("library", connection.ID, library.RemoteID),
			ConnectionID:   connection.ID,
			RemoteID:       library.RemoteID,
			Name:           library.Name,
			CollectionType: library.CollectionType,
			Supported:      library.Supported,
			Enabled:        library.Supported,
		})
	}

	if err := service.repository.SaveConnectionSnapshot(ctx, connection); err != nil {
		return Connection{}, fmt.Errorf("save connection: %w", err)
	}
	service.accountCacheMu.Lock()
	clear(service.accountCache)
	service.accountCacheMu.Unlock()
	saved, err := service.repository.Connection(ctx, connection.ID)
	if err != nil {
		return Connection{}, fmt.Errorf("reload connection: %w", err)
	}
	saved.Capabilities, _ = providers.CapabilitiesFor(saved.Kind)
	return saved, nil
}

func connectionPurpose(connectionID string) string {
	return "connection:" + connectionID
}

func accountPurpose(accountID string) string {
	return "remote-account:" + accountID
}
