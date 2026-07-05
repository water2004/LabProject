package user

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"labproject/backend/internal/util"
)

// maxAvatarBytes caps avatar uploads. Avatars are small square images; 5 MiB
// is generous and keeps a single request from buffering something huge.
const maxAvatarBytes = 5 << 20

// avatarMimeExt maps the image content types we accept to the extension we
// store them under. Anything not in this map is rejected — we never trust a
// client-supplied filename or Content-Type for the extension.
var avatarMimeExt = map[string]string{
	"image/png":  "png",
	"image/jpeg": "jpg",
	"image/webp": "webp",
	"image/gif":  "gif",
}

// SetAvatar validates and stores a new avatar for the user, returning the
// storage-relative path written to the DB. The image type is sniffed from the
// bytes (not the client header) so a mislabeled upload can't slip through.
//
// The reader is capped at maxAvatarBytes; a larger body is rejected without
// being fully buffered.
func (s Service) SetAvatar(ctx context.Context, userID string, reader io.Reader) (string, error) {
	// Read one byte past the cap so we can distinguish "exactly at cap" from
	// "over cap".
	limited := io.LimitReader(reader, maxAvatarBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return "", err
	}
	if len(data) == 0 {
		return "", util.HTTPError{Status: http.StatusBadRequest, Detail: "empty file"}
	}
	if len(data) > maxAvatarBytes {
		return "", util.HTTPError{Status: http.StatusRequestEntityTooLarge, Detail: "avatar must be 5 MiB or smaller"}
	}
	// http.DetectContentType only needs the first 512 bytes.
	sniffed := http.DetectContentType(data)
	ext, ok := avatarMimeExt[sniffed]
	if !ok {
		return "", util.HTTPError{Status: http.StatusBadRequest, Detail: "avatar must be a PNG, JPEG, WebP, or GIF image"}
	}

	fileID := util.NewID("ava")
	// Per-user directory keeps things tidy and makes cleanup obvious.
	relDir := filepath.ToSlash(filepath.Join("avatars", userID))
	storedName := fileID + "." + ext
	relPath := filepath.ToSlash(filepath.Join(relDir, storedName))
	absDir := filepath.Join(s.StorageDir, filepath.FromSlash(relDir))
	if err := os.MkdirAll(absDir, 0o755); err != nil {
		return "", err
	}
	absPath := filepath.Join(absDir, storedName)
	tmpPath := absPath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(tmpPath, absPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}

	oldPath, err := s.DB.SetAvatarPath(ctx, userID, relPath)
	if err != nil {
		// Roll back the file we just wrote so we don't leave an orphan.
		_ = os.Remove(absPath)
		return "", err
	}
	// Best-effort delete of the previous avatar file now that the DB points
	// at the new one. A leftover file is harmless; a failed request isn't.
	s.removeAvatarFile(oldPath)
	if err := s.Auth.InvalidateAuthUser(ctx, userID); err != nil {
		return "", err
	}
	return relPath, nil
}

// DeleteAvatar clears the user's custom avatar (reverting to the generated
// initials) and removes the stored file. No-op-safe if none is set.
func (s Service) DeleteAvatar(ctx context.Context, userID string) error {
	oldPath, err := s.DB.SetAvatarPath(ctx, userID, "")
	if err != nil {
		return err
	}
	s.removeAvatarFile(oldPath)
	return s.Auth.InvalidateAuthUser(ctx, userID)
}

// AvatarFile resolves the on-disk path of a user's avatar for serving. Returns
// ("", nil) when the user has no custom avatar so the handler can 404 cleanly.
func (s Service) AvatarFile(ctx context.Context, userID string) (string, error) {
	relPath, err := s.DB.AvatarPathForUser(ctx, userID)
	if err != nil || relPath == "" {
		return "", err
	}
	return filepath.Join(s.StorageDir, filepath.FromSlash(relPath)), nil
}

// removeAvatarFile deletes a stored avatar by its DB-relative path. Empty path
// or a missing file are both fine — this is best-effort cleanup.
func (s Service) removeAvatarFile(relPath string) {
	if relPath == "" {
		return
	}
	_ = os.Remove(filepath.Join(s.StorageDir, filepath.FromSlash(relPath)))
}
