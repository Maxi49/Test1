package storage

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"airnotes/backend/internal/domain"
)

// MediaStorage abstracts binary media persistence so disk storage can be swapped for S3/GCS later.
type MediaStorage interface {
	// Save persists bytes from r under key and returns the number of bytes written.
	Save(ctx context.Context, key string, r io.Reader) (int64, error)
	// Open returns a reader for the stored object at key, or domain.ErrNotFound if it does not exist.
	Open(ctx context.Context, key string) (io.ReadCloser, error)
	// Delete removes the stored object at key. Deleting a non-existent key is idempotent (returns nil).
	Delete(ctx context.Context, key string) error
}

// LocalStorage implements MediaStorage on the local filesystem rooted at baseDir.
type LocalStorage struct {
	baseDir string
}

// NewLocalStorage creates a LocalStorage rooted at baseDir.
func NewLocalStorage(baseDir string) *LocalStorage {
	return &LocalStorage{baseDir: baseDir}
}

// resolvePath validates key against path traversal and resolves it strictly inside baseDir.
func (s *LocalStorage) resolvePath(key string) (string, error) {
	if strings.TrimSpace(key) == "" ||
		strings.ContainsRune(key, '\x00') ||
		strings.ContainsRune(key, '\\') ||
		strings.HasPrefix(key, "/") ||
		strings.HasSuffix(key, "/") ||
		filepath.IsAbs(key) {
		return "", domain.ErrInvalidInput
	}

	// Reject any explicit parent-traversal segment even if Clean would collapse it inside baseDir.
	for _, seg := range strings.Split(key, "/") {
		if seg == ".." {
			return "", domain.ErrInvalidInput
		}
	}

	cleanedKey := filepath.Clean(key)
	if cleanedKey == "" || cleanedKey == "." || cleanedKey == ".." ||
		strings.HasPrefix(cleanedKey, ".."+string(filepath.Separator)) ||
		filepath.IsAbs(cleanedKey) {
		return "", domain.ErrInvalidInput
	}

	base := filepath.Clean(s.baseDir)
	full := filepath.Join(base, cleanedKey)

	rel, err := filepath.Rel(base, full)
	if err != nil || rel == "." || rel == ".." ||
		strings.HasPrefix(rel, ".."+string(filepath.Separator)) ||
		filepath.IsAbs(rel) {
		return "", domain.ErrInvalidInput
	}

	return full, nil
}

// Save writes r to baseDir/key atomically after validating that key cannot escape baseDir.
func (s *LocalStorage) Save(ctx context.Context, key string, r io.Reader) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if r == nil {
		return 0, domain.ErrInvalidInput
	}

	fullPath, err := s.resolvePath(key)
	if err != nil {
		return 0, err
	}

	dir := filepath.Dir(fullPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}

	// Write to a sibling temp file and rename atomically so concurrent readers never observe partial files.
	tmpFile, err := os.CreateTemp(dir, ".airnotes-tmp-*")
	if err != nil {
		return 0, err
	}
	tmpPath := tmpFile.Name()
	committed := false
	defer func() {
		if !committed {
			_ = tmpFile.Close()
			_ = os.Remove(tmpPath)
		}
	}()

	written, err := io.Copy(tmpFile, r)
	if err != nil {
		return 0, err
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if err := tmpFile.Close(); err != nil {
		return 0, err
	}
	if err := os.Rename(tmpPath, fullPath); err != nil {
		return 0, err
	}

	committed = true
	return written, nil
}

// Open opens baseDir/key for reading after validating that key cannot escape baseDir.
func (s *LocalStorage) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	fullPath, err := s.resolvePath(key)
	if err != nil {
		return nil, err
	}

	f, err := os.Open(fullPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}

	if info, statErr := f.Stat(); statErr == nil && info.IsDir() {
		_ = f.Close()
		return nil, domain.ErrNotFound
	}

	return f, nil
}

// Delete removes baseDir/key if present after validating that key cannot escape baseDir.
func (s *LocalStorage) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	fullPath, err := s.resolvePath(key)
	if err != nil {
		return err
	}

	if err := os.Remove(fullPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
