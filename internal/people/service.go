package people

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/id"
)

var (
	ErrNotFound           = errors.New("person not found")
	ErrAccountMapped      = errors.New("remote account is already mapped")
	ErrDuplicateProvider  = errors.New("person already has an account from this connection")
	ErrSuggestionNotFound = errors.New("account link suggestion not found")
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

type AccountLinkState struct {
	Account    connections.RemoteAccount
	PersonID   string
	PersonName string
}

type AccountLinkSuggestion struct {
	Fingerprint string                      `json:"fingerprint"`
	Name        string                      `json:"name"`
	PersonID    string                      `json:"person_id,omitempty"`
	PersonName  string                      `json:"person_name,omitempty"`
	Accounts    []connections.RemoteAccount `json:"accounts"`
	Dismissed   bool                        `json:"dismissed"`
}

type Repository interface {
	CreatePerson(context.Context, Person) error
	ListPeople(context.Context) ([]Person, error)
	DeletePerson(context.Context, string) error
	RemoteAccount(context.Context, string) (connections.RemoteAccount, error)
	CreateMapping(context.Context, Mapping) error
	DeleteMapping(context.Context, string, string, time.Time) error
	ListRemoteAccounts(context.Context) ([]connections.RemoteAccount, error)
	ListAccountLinkStates(context.Context) ([]AccountLinkState, error)
	SaveApprovedAccountLink(context.Context, *Person, []Mapping, string) error
	ListAccountLinkSuggestionDismissals(context.Context) (map[string]bool, error)
	SetAccountLinkSuggestionDismissed(context.Context, string, bool, time.Time) error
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
	return service.repository.DeleteMapping(ctx, personID, mappingID, service.now().UTC())
}

func (service *Service) AvailableAccounts(ctx context.Context) ([]connections.RemoteAccount, error) {
	return service.repository.ListRemoteAccounts(ctx)
}

func (service *Service) AccountLinkSuggestions(ctx context.Context, includeDismissed bool) ([]AccountLinkSuggestion, error) {
	states, err := service.repository.ListAccountLinkStates(ctx)
	if err != nil {
		return nil, err
	}
	dismissed, err := service.repository.ListAccountLinkSuggestionDismissals(ctx)
	if err != nil {
		return nil, err
	}
	byName := make(map[string][]AccountLinkState)
	for _, state := range states {
		if state.Account.IsDisabled {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(state.Account.Name))
		if key != "" {
			byName[key] = append(byName[key], state)
		}
	}
	suggestions := make([]AccountLinkSuggestion, 0)
	for _, group := range byName {
		connectionsSeen := make(map[string]bool)
		peopleSeen := make(map[string]string)
		valid := len(group) >= 2
		unmapped := 0
		for _, state := range group {
			if connectionsSeen[state.Account.ConnectionID] {
				valid = false
			}
			connectionsSeen[state.Account.ConnectionID] = true
			if state.PersonID == "" {
				unmapped++
			} else {
				peopleSeen[state.PersonID] = state.PersonName
			}
		}
		if !valid || len(connectionsSeen) < 2 || len(peopleSeen) > 1 || unmapped == 0 {
			continue
		}
		sort.Slice(group, func(left, right int) bool { return group[left].Account.ID < group[right].Account.ID })
		accountIDs := make([]string, 0, len(group))
		accounts := make([]connections.RemoteAccount, 0, len(group))
		for _, state := range group {
			accountIDs = append(accountIDs, state.Account.ID)
			accounts = append(accounts, state.Account)
		}
		fingerprint := id.Derive(append([]string{"account-link-suggestion"}, accountIDs...)...)
		suggestion := AccountLinkSuggestion{Fingerprint: fingerprint, Name: group[0].Account.Name, Accounts: accounts, Dismissed: dismissed[fingerprint]}
		for personID, personName := range peopleSeen {
			suggestion.PersonID, suggestion.PersonName = personID, personName
		}
		if includeDismissed || !suggestion.Dismissed {
			suggestions = append(suggestions, suggestion)
		}
	}
	sort.Slice(suggestions, func(left, right int) bool {
		return strings.ToLower(suggestions[left].Name) < strings.ToLower(suggestions[right].Name)
	})
	return suggestions, nil
}

func (service *Service) ApproveAccountLinkSuggestion(ctx context.Context, fingerprint, name string) (Person, error) {
	suggestions, err := service.AccountLinkSuggestions(ctx, true)
	if err != nil {
		return Person{}, err
	}
	var selected *AccountLinkSuggestion
	for index := range suggestions {
		if suggestions[index].Fingerprint == fingerprint {
			selected = &suggestions[index]
			break
		}
	}
	if selected == nil {
		return Person{}, ErrSuggestionNotFound
	}
	now := service.now().UTC()
	var person Person
	var personToCreate *Person
	if selected.PersonID == "" {
		name = strings.TrimSpace(name)
		if len([]rune(name)) < 1 || len([]rune(name)) > 80 {
			return Person{}, errors.New("person name must contain between 1 and 80 characters")
		}
		personID, err := id.New()
		if err != nil {
			return Person{}, fmt.Errorf("generate person ID: %w", err)
		}
		person = Person{ID: personID, Name: name, CreatedAt: now, UpdatedAt: now, Mappings: []Mapping{}}
		personToCreate = &person
	} else {
		person = Person{ID: selected.PersonID, Name: selected.PersonName}
	}
	mappings := make([]Mapping, 0, len(selected.Accounts))
	states, err := service.repository.ListAccountLinkStates(ctx)
	if err != nil {
		return Person{}, err
	}
	mapped := make(map[string]bool, len(states))
	for _, state := range states {
		mapped[state.Account.ID] = state.PersonID != ""
	}
	for _, account := range selected.Accounts {
		if mapped[account.ID] {
			continue
		}
		mappingID, err := id.New()
		if err != nil {
			return Person{}, fmt.Errorf("generate mapping ID: %w", err)
		}
		mappings = append(mappings, Mapping{ID: mappingID, PersonID: person.ID, Account: account, CreatedAt: now})
	}
	if len(mappings) == 0 {
		return Person{}, ErrSuggestionNotFound
	}
	if err := service.repository.SaveApprovedAccountLink(ctx, personToCreate, mappings, fingerprint); err != nil {
		return Person{}, err
	}
	person.Mappings = append(person.Mappings, mappings...)
	return person, nil
}

func (service *Service) DismissAccountLinkSuggestion(ctx context.Context, fingerprint string, dismissed bool) error {
	if fingerprint == "" {
		return ErrSuggestionNotFound
	}
	return service.repository.SetAccountLinkSuggestionDismissed(ctx, fingerprint, dismissed, service.now().UTC())
}
