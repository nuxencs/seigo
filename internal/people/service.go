package people

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/id"
)

var (
	ErrNotFound          = errors.New("person not found")
	ErrAccountMapped     = errors.New("remote account is already mapped")
	ErrDuplicateProvider = errors.New("person already has an account from this connection")
)

type Person struct {
	ID                string     `json:"id"`
	Name              string     `json:"name"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
	BaselineAccountID string     `json:"baseline_account_id,omitempty"`
	InitializedAt     *time.Time `json:"initialized_at,omitempty"`
	Mappings          []Mapping  `json:"mappings"`
}

type Mapping struct {
	ID        string                    `json:"id"`
	PersonID  string                    `json:"person_id"`
	Account   connections.RemoteAccount `json:"account"`
	CreatedAt time.Time                 `json:"created_at"`
}

type Repository interface {
	CreatePerson(context.Context, Person) error
	ListPeople(context.Context) ([]Person, error)
	DeletePerson(context.Context, string) error
	RemoteAccount(context.Context, string) (connections.RemoteAccount, error)
	CreateMapping(context.Context, Mapping) error
	DeleteMapping(context.Context, string, string) error
	ListRemoteAccounts(context.Context) ([]connections.RemoteAccount, error)
}

type Service struct {
	repository Repository
	now        func() time.Time
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository, now: time.Now}
}

func (service *Service) Create(ctx context.Context, name string) (Person, error) {
	name = strings.TrimSpace(name)
	if len([]rune(name)) < 1 || len([]rune(name)) > 80 {
		return Person{}, errors.New("person name must contain between 1 and 80 characters")
	}
	personID, err := id.New()
	if err != nil {
		return Person{}, fmt.Errorf("generate person ID: %w", err)
	}
	now := service.now().UTC()
	person := Person{ID: personID, Name: name, CreatedAt: now, UpdatedAt: now, Mappings: []Mapping{}}
	if err := service.repository.CreatePerson(ctx, person); err != nil {
		return Person{}, err
	}
	return person, nil
}

func (service *Service) List(ctx context.Context) ([]Person, error) {
	return service.repository.ListPeople(ctx)
}

func (service *Service) Delete(ctx context.Context, personID string) error {
	return service.repository.DeletePerson(ctx, personID)
}

func (service *Service) MapAccount(ctx context.Context, personID, remoteAccountID string) (Mapping, error) {
	account, err := service.repository.RemoteAccount(ctx, remoteAccountID)
	if err != nil {
		return Mapping{}, err
	}
	mappingID, err := id.New()
	if err != nil {
		return Mapping{}, fmt.Errorf("generate mapping ID: %w", err)
	}
	mapping := Mapping{
		ID:        mappingID,
		PersonID:  personID,
		Account:   account,
		CreatedAt: service.now().UTC(),
	}
	if err := service.repository.CreateMapping(ctx, mapping); err != nil {
		return Mapping{}, err
	}
	return mapping, nil
}

func (service *Service) UnmapAccount(ctx context.Context, personID, mappingID string) error {
	return service.repository.DeleteMapping(ctx, personID, mappingID)
}

func (service *Service) AvailableAccounts(ctx context.Context) ([]connections.RemoteAccount, error) {
	return service.repository.ListRemoteAccounts(ctx)
}
