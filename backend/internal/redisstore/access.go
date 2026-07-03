package redisstore

import (
	"context"
	"time"
)

func (s *RedisStore) accessTokenKey(tokenHash string) string {
	return s.key("auth", "access", tokenHash)
}

func (s *RedisStore) accessUserKey(userID string) string {
	return s.key("auth", "access_by_user", userID)
}

func (s *RedisStore) SetAccessToken(ctx context.Context, token AccessToken, ttl time.Duration) error {
	pipe := s.client.TxPipeline()
	rawKey := s.accessTokenKey(token.TokenHash)
	userKey := s.accessUserKey(token.UserID)
	data, err := encodeJSON(token)
	if err != nil {
		return err
	}
	pipe.Set(ctx, rawKey, data, ttl)
	pipe.SAdd(ctx, userKey, token.TokenHash)
	pipe.Expire(ctx, userKey, ttl)
	_, err = pipe.Exec(ctx)
	return err
}

func (s *RedisStore) GetAccessToken(ctx context.Context, tokenHash string) (AccessToken, error) {
	var out AccessToken
	if err := s.getJSON(ctx, s.accessTokenKey(tokenHash), &out); err != nil {
		return AccessToken{}, err
	}
	return out, nil
}

func (s *RedisStore) DeleteAccessToken(ctx context.Context, tokenHash string) error {
	return s.client.Del(ctx, s.accessTokenKey(tokenHash)).Err()
}

func (s *RedisStore) DeleteAccessTokensByUser(ctx context.Context, userID string) error {
	return s.deleteAccessTokensByUser(ctx, userID, "")
}

func (s *RedisStore) DeleteAccessTokensByUserExcept(ctx context.Context, userID string, keepTokenHash string) error {
	return s.deleteAccessTokensByUser(ctx, userID, keepTokenHash)
}

func (s *RedisStore) deleteAccessTokensByUser(ctx context.Context, userID string, keepTokenHash string) error {
	userKey := s.accessUserKey(userID)
	hashes, err := s.client.SMembers(ctx, userKey).Result()
	if err != nil {
		return err
	}
	var keys []string
	for _, hash := range hashes {
		if keepTokenHash != "" && hash == keepTokenHash {
			continue
		}
		keys = append(keys, s.accessTokenKey(hash))
	}
	if keepTokenHash == "" {
		keys = append(keys, userKey)
	} else if len(hashes) > 0 {
		remove := hashesExcept(hashes, keepTokenHash)
		if len(remove) > 0 {
			if err := s.client.SRem(ctx, userKey, remove...).Err(); err != nil {
				return err
			}
		}
	}
	if len(keys) == 0 {
		return nil
	}
	return s.client.Del(ctx, keys...).Err()
}

func hashesExcept(hashes []string, keep string) []any {
	out := make([]any, 0, len(hashes))
	for _, hash := range hashes {
		if hash != keep {
			out = append(out, hash)
		}
	}
	return out
}
