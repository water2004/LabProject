package util

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

// DefaultPageSize is used when a client omits `limit`.
const DefaultPageSize = 20

// MaxPageSize caps abuse; callers can lower it further.
const MaxPageSize = 100

// ParsePageSize reads the `limit` query parameter and clamps it to
// [1, MaxPageSize], falling back to DefaultPageSize when absent or invalid.
func ParsePageSize(req *http.Request) int {
	raw := req.URL.Query().Get("limit")
	if raw == "" {
		return DefaultPageSize
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return DefaultPageSize
	}
	if n > MaxPageSize {
		return MaxPageSize
	}
	return n
}

// EncodeCursor packs a cursor payload into a URL-safe base64 JSON string.
// Callers pass whatever struct they want as a cursor; the client treats it
// as opaque.
func EncodeCursor(v any) (string, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(data), nil
}

// DecodeCursor unpacks a cursor string into the target struct. Empty input
// leaves the target untouched and returns (false, nil).
func DecodeCursor(raw string, out any) (bool, error) {
	if raw == "" {
		return false, nil
	}
	data, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(raw))
	if err != nil {
		return false, HTTPError{Status: http.StatusBadRequest, Detail: "invalid cursor"}
	}
	if err := json.Unmarshal(data, out); err != nil {
		return false, HTTPError{Status: http.StatusBadRequest, Detail: "invalid cursor"}
	}
	return true, nil
}

// PageJSON returns the standard response envelope. Pass a non-nil slice as
// items even when empty so JSON serializes as [] not null.
func PageJSON(items any, nextCursor string, pageSize int) map[string]any {
	return map[string]any{
		"items":       items,
		"has_next":    nextCursor != "",
		"next_cursor": nextCursor,
		"page_size":   pageSize,
	}
}
