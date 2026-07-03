package redisstore

import (
	"context"
	"time"
)

func (s *MemoryStore) accessTokenKey(tokenHash string) string {
	return s.key("auth", "access", tokenHash)
}

func (s *MemoryStore) accessUserKey(userID string) string {
	return s.key("auth", "access_by_user", userID)
}

func (s *MemoryStore) SetAccessToken(_ context.Context, token AccessToken, ttl time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.set(s.accessTokenKey(token.TokenHash), token, ttl); err != nil {
		return err
	}
	userKey := s.accessUserKey(token.UserID)
	raw, err := s.get(userKey)
	hashes := map[string]bool{}
	if err == nil {
		if existing, ok := raw.(map[string]bool); ok {
			hashes = existing
		}
	}
	hashes[token.TokenHash] = true
	return s.set(userKey, hashes, ttl)
}

func (s *MemoryStore) GetAccessToken(_ context.Context, tokenHash string) (AccessToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := s.get(s.accessTokenKey(tokenHash))
	if err != nil {
		return AccessToken{}, err
	}
	return clone[AccessToken](raw)
}

func (s *MemoryStore) DeleteAccessToken(_ context.Context, tokenHash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return s.Err
	}
	delete(s.items, s.accessTokenKey(tokenHash))
	return nil
}

func (s *MemoryStore) DeleteAccessTokensByUser(ctx context.Context, userID string) error {
	return s.deleteAccessTokensByUser(ctx, userID, "")
}

func (s *MemoryStore) DeleteAccessTokensByUserExcept(ctx context.Context, userID string, keepTokenHash string) error {
	return s.deleteAccessTokensByUser(ctx, userID, keepTokenHash)
}

func (s *MemoryStore) deleteAccessTokensByUser(_ context.Context, userID string, keepTokenHash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return s.Err
	}
	userKey := s.accessUserKey(userID)
	raw, err := s.get(userKey)
	if err != nil {
		return nil
	}
	hashes, _ := raw.(map[string]bool)
	for hash := range hashes {
		if keepTokenHash != "" && hash == keepTokenHash {
			continue
		}
		delete(s.items, s.accessTokenKey(hash))
		delete(hashes, hash)
	}
	if keepTokenHash == "" || len(hashes) == 0 {
		delete(s.items, userKey)
		return nil
	}
	s.items[userKey] = memoryItem{value: hashes, expiresAt: s.items[userKey].expiresAt}
	return nil
}
