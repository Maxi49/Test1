package storage_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"

	"airnotes/backend/internal/domain"
	"airnotes/backend/internal/storage"
)

func TestLocalStorage_CRUD(t *testing.T) {
	ctx := context.Background()
	st := storage.NewLocalStorage(t.TempDir())

	key := "notes/11111111-1111-1111-1111-111111111111/images/photo.png"
	payload := []byte("binary-image-content-1234567890")

	t.Run("Save creates nested dirs and returns bytes written", func(t *testing.T) {
		n, err := st.Save(ctx, key, bytes.NewReader(payload))
		if err != nil {
			t.Fatalf("Save failed: %v", err)
		}
		if n != int64(len(payload)) {
			t.Errorf("written bytes = %d, want %d", n, len(payload))
		}
	})

	t.Run("Open returns exact saved bytes", func(t *testing.T) {
		rc, err := st.Open(ctx, key)
		if err != nil {
			t.Fatalf("Open failed: %v", err)
		}
		defer rc.Close()

		got, err := io.ReadAll(rc)
		if err != nil {
			t.Fatalf("ReadAll failed: %v", err)
		}
		if !bytes.Equal(got, payload) {
			t.Errorf("got %q, want %q", got, payload)
		}
	})

	t.Run("Save overwrites existing key cleanly", func(t *testing.T) {
		updated := []byte("shorter")
		n, err := st.Save(ctx, key, bytes.NewReader(updated))
		if err != nil {
			t.Fatalf("Save overwrite failed: %v", err)
		}
		if n != int64(len(updated)) {
			t.Errorf("written bytes = %d, want %d", n, len(updated))
		}

		rc, err := st.Open(ctx, key)
		if err != nil {
			t.Fatalf("Open after overwrite failed: %v", err)
		}
		defer rc.Close()

		got, err := io.ReadAll(rc)
		if err != nil {
			t.Fatalf("ReadAll failed: %v", err)
		}
		if !bytes.Equal(got, updated) {
			t.Errorf("got %q, want %q", got, updated)
		}
	})

	t.Run("Delete removes file and subsequent Open returns ErrNotFound", func(t *testing.T) {
		if err := st.Delete(ctx, key); err != nil {
			t.Fatalf("Delete failed: %v", err)
		}

		rc, err := st.Open(ctx, key)
		if rc != nil {
			_ = rc.Close()
		}
		if !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("Open after Delete err = %v, want ErrNotFound", err)
		}
	})

	t.Run("Delete on missing key is idempotent", func(t *testing.T) {
		if err := st.Delete(ctx, "notes/does/not/exist.bin"); err != nil {
			t.Errorf("Delete missing key err = %v, want nil", err)
		}
	})

	t.Run("Open on missing key returns ErrNotFound", func(t *testing.T) {
		rc, err := st.Open(ctx, "notes/missing.bin")
		if rc != nil {
			_ = rc.Close()
		}
		if !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("Open missing key err = %v, want ErrNotFound", err)
		}
	})
}

func TestLocalStorage_KeyValidationAndPathTraversal(t *testing.T) {
	ctx := context.Background()
	st := storage.NewLocalStorage(t.TempDir())

	badKeys := []struct {
		name string
		key  string
	}{
		{"empty key", ""},
		{"whitespace only", "   \t\n  "},
		{"dot", "."},
		{"dot slash", "./"},
		{"parent dir", ".."},
		{"parent traversal", "../escape.txt"},
		{"nested traversal escaping root", "a/b/../../../escape.txt"},
		{"nested traversal segment even staying inside", "a/../b.txt"},
		{"absolute unix path", "/etc/passwd"},
		{"nul byte in key", "notes/file\x00.png"},
	}

	for _, tc := range badKeys {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := st.Save(ctx, tc.key, bytes.NewReader([]byte("x"))); !errors.Is(err, domain.ErrInvalidInput) {
				t.Errorf("Save(%q) err = %v, want ErrInvalidInput", tc.key, err)
			}
			if rc, err := st.Open(ctx, tc.key); !errors.Is(err, domain.ErrInvalidInput) {
				if rc != nil {
					_ = rc.Close()
				}
				t.Errorf("Open(%q) err = %v, want ErrInvalidInput", tc.key, err)
			}
			if err := st.Delete(ctx, tc.key); !errors.Is(err, domain.ErrInvalidInput) {
				t.Errorf("Delete(%q) err = %v, want ErrInvalidInput", tc.key, err)
			}
		})
	}
}

func TestLocalStorage_RespectsCancelledContext(t *testing.T) {
	st := storage.NewLocalStorage(t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := st.Save(ctx, "notes/file.bin", bytes.NewReader([]byte("data"))); !errors.Is(err, context.Canceled) {
		t.Errorf("Save with cancelled ctx err = %v, want context.Canceled", err)
	}
	if rc, err := st.Open(ctx, "notes/file.bin"); !errors.Is(err, context.Canceled) {
		if rc != nil {
			_ = rc.Close()
		}
		t.Errorf("Open with cancelled ctx err = %v, want context.Canceled", err)
	}
	if err := st.Delete(ctx, "notes/file.bin"); !errors.Is(err, context.Canceled) {
		t.Errorf("Delete with cancelled ctx err = %v, want context.Canceled", err)
	}
}
