package redisstore

import (
	"context"
	"time"
)

func (s *MemoryStore) authUserKey(userID string) string {
	return s.key("auth", "user", userID)
}

func (s *MemoryStore) SetAuthUser(_ context.Context, user AuthUser, ttl time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.set(s.authUserKey(user.ID), user, ttl)
}

func (s *MemoryStore) GetAuthUser(_ context.Context, userID string) (AuthUser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := s.get(s.authUserKey(userID))
	if err != nil {
		return AuthUser{}, err
	}
	return clone[AuthUser](raw)
}

func (s *MemoryStore) InvalidateAuthUser(_ context.Context, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return s.Err
	}
	delete(s.items, s.authUserKey(userID))
	return nil
}
