package redisstore

import (
	"encoding/json"
	"sync"
	"time"
)

type memoryItem struct {
	value     any
	expiresAt time.Time
}

type MemoryStore struct {
	mu    sync.Mutex
	items map[string]memoryItem
	Err   error
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{items: map[string]memoryItem{}}
}

func (s *MemoryStore) Close() error {
	return nil
}

func (s *MemoryStore) key(parts ...string) string {
	out := ""
	for i, part := range parts {
		if i > 0 {
			out += ":"
		}
		out += part
	}
	return out
}

func (s *MemoryStore) get(key string) (any, error) {
	if s.Err != nil {
		return nil, s.Err
	}
	item, ok := s.items[key]
	if !ok {
		return nil, ErrCacheMiss
	}
	if !item.expiresAt.IsZero() && time.Now().After(item.expiresAt) {
		delete(s.items, key)
		return nil, ErrCacheMiss
	}
	return item.value, nil
}

func (s *MemoryStore) set(key string, value any, ttl time.Duration) error {
	if s.Err != nil {
		return s.Err
	}
	item := memoryItem{value: value}
	if ttl > 0 {
		item.expiresAt = time.Now().Add(ttl)
	}
	s.items[key] = item
	return nil
}

func clone[T any](value any) (T, error) {
	var out T
	raw, err := json.Marshal(value)
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return out, err
	}
	return out, nil
}
