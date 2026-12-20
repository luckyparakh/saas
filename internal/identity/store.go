package identity

import (
	"context"
	"errors"
	"sync"
	"time"
	"uuid"
)

var (
	ErrNotFound  = errors.New("org not found")
	ErrSlugTaken = errors.New("slug taken")
)

type Organization struct {
	ID        uuid.UUID
	Name      string
	Slug      string
	CreatedAt time.Time
}
type Store interface {
	GetOrganization(context.Context, uuid.UUID) (Organization, error)
	CreateOrganization(context.Context, Organization) error
}

type MemoryStore struct {
	mu    sync.Mutex
	slugs map[string]bool
	orgs  map[uuid.UUID]Organization
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{ 
		slugs: map[string]bool{},
		orgs:  map[uuid.UUID]Organization{},
	}
}

func (s *MemoryStore) CreateOrganization(ctx context.Context, o Organization) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.slugs[o.Slug] {
		return ErrSlugTaken
	}
	s.orgs[o.ID], s.slugs[o.Slug] = o, true
	return nil
}

func (s *MemoryStore) GetOrganization(ctx context.Context, id uuid.UUID) (Organization, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	org, ok := s.orgs[id]
	if !ok {
		return Organization{}, ErrNotFound
	}
	return org, nil
}
