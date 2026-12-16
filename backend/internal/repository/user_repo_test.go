package repository_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"airnotes/backend/internal/domain"
	"airnotes/backend/internal/repository"
	"github.com/google/uuid"
)

func TestPGUserRepository_CreateAndGet(t *testing.T) {
	resetDB(t)
	ctx := context.Background()
	repo := repository.NewPGUserRepository(testDB)

	user := &domain.User{
		Username:     "Alice_01",
		Email:        "alice@example.com",
		PasswordHash: "$2a$10$hashedpasswordvalue000000000000000000000000000000000",
		DisplayName:  "Alice Wonderland",
		Bio:          "Explorer",
	}

	if err := repo.Create(ctx, user); err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if user.ID == uuid.Nil {
		t.Fatalf("expected Create to generate non-nil UUID")
	}
	if user.CreatedAt.IsZero() || user.UpdatedAt.IsZero() {
		t.Errorf("expected CreatedAt and UpdatedAt to be populated, got created=%v updated=%v", user.CreatedAt, user.UpdatedAt)
	}

	t.Run("GetByID returns persisted user", func(t *testing.T) {
		got, err := repo.GetByID(ctx, user.ID)
		if err != nil {
			t.Fatalf("GetByID failed: %v", err)
		}
		if got.Username != user.Username || got.Email != user.Email || got.DisplayName != user.DisplayName || got.Bio != user.Bio {
			t.Errorf("got user %+v, want %+v", got, user)
		}
	})

	t.Run("GetByID missing returns ErrNotFound", func(t *testing.T) {
		_, err := repo.GetByID(ctx, uuid.New())
		if !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("err = %v, want ErrNotFound", err)
		}
	})

	t.Run("GetByUsernameOrEmail matches case-insensitively", func(t *testing.T) {
		for _, identifier := range []string{"Alice_01", "alice_01", "ALICE_01", "alice@example.com", "ALICE@EXAMPLE.COM"} {
			got, err := repo.GetByUsernameOrEmail(ctx, identifier)
			if err != nil {
				t.Fatalf("GetByUsernameOrEmail(%q) failed: %v", identifier, err)
			}
			if got.ID != user.ID {
				t.Errorf("GetByUsernameOrEmail(%q) id = %v, want %v", identifier, got.ID, user.ID)
			}
		}

		if _, err := repo.GetByUsernameOrEmail(ctx, "nobody"); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("GetByUsernameOrEmail(missing) err = %v, want ErrNotFound", err)
		}
	})

	t.Run("case-insensitive duplicate username returns ErrConflict", func(t *testing.T) {
		dup := &domain.User{
			Username:     "alice_01",
			Email:        "other@example.com",
			PasswordHash: "$2a$10$hashed",
			DisplayName:  "Other",
		}
		if err := repo.Create(ctx, dup); !errors.Is(err, domain.ErrConflict) {
			t.Errorf("Create duplicate username err = %v, want ErrConflict", err)
		}
	})

	t.Run("case-insensitive duplicate email returns ErrConflict", func(t *testing.T) {
		dup := &domain.User{
			Username:     "other_user",
			Email:        "ALICE@EXAMPLE.COM",
			PasswordHash: "$2a$10$hashed",
			DisplayName:  "Other",
		}
		if err := repo.Create(ctx, dup); !errors.Is(err, domain.ErrConflict) {
			t.Errorf("Create duplicate email err = %v, want ErrConflict", err)
		}
	})
}

func TestPGUserRepository_UpdateProfile(t *testing.T) {
	resetDB(t)
	ctx := context.Background()
	repo := repository.NewPGUserRepository(testDB)

	u := seedUser(t, "bob", "bob@example.com", "Bob Old")
	time.Sleep(5 * time.Millisecond)

	updated, err := repo.UpdateProfile(ctx, u.ID, "Bob New", "Updated bio")
	if err != nil {
		t.Fatalf("UpdateProfile failed: %v", err)
	}
	if updated.DisplayName != "Bob New" || updated.Bio != "Updated bio" {
		t.Errorf("got (%q, %q), want (%q, %q)", updated.DisplayName, updated.Bio, "Bob New", "Updated bio")
	}
	if !updated.UpdatedAt.After(u.UpdatedAt) {
		t.Errorf("expected UpdatedAt to advance: before=%v after=%v", u.UpdatedAt, updated.UpdatedAt)
	}

	if _, err := repo.UpdateProfile(ctx, uuid.New(), "Ghost", "Bio"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("UpdateProfile missing user err = %v, want ErrNotFound", err)
	}
}

func TestPGUserRepository_Search(t *testing.T) {
	resetDB(t)
	ctx := context.Background()
	repo := repository.NewPGUserRepository(testDB)

	self := seedUser(t, "maria_self", "self@example.com", "Maria Self")
	seedUser(t, "charlie_z", "c@example.com", "Maria Display")
	seedUser(t, "amaria_a", "a@example.com", "Alpha User")
	seedUser(t, "bmaria_b", "b@example.com", "Beta User")
	seedUser(t, "under_score", "u@example.com", "Has_Underscore")
	seedUser(t, "underXscore", "ux@example.com", "HasXUnderscore")
	seedUser(t, "plainuser", "p@example.com", "Plain Name")

	t.Run("matches username and display_name case-insensitively, excludes self, ordered by username ASC", func(t *testing.T) {
		results, err := repo.Search(ctx, "MARIA", self.ID, 10)
		if err != nil {
			t.Fatalf("Search failed: %v", err)
		}
		if len(results) != 3 {
			t.Fatalf("len(results) = %d, want 3 (%+v)", len(results), results)
		}
		wantUsernames := []string{"amaria_a", "bmaria_b", "charlie_z"}
		for i, want := range wantUsernames {
			if results[i].Username != want {
				t.Errorf("results[%d].Username = %q, want %q", i, results[i].Username, want)
			}
		}
	})

	t.Run("respects explicit limit", func(t *testing.T) {
		results, err := repo.Search(ctx, "maria", self.ID, 2)
		if err != nil {
			t.Fatalf("Search failed: %v", err)
		}
		if len(results) != 2 {
			t.Fatalf("len(results) = %d, want 2", len(results))
		}
		if results[0].Username != "amaria_a" || results[1].Username != "bmaria_b" {
			t.Errorf("unexpected order: %q, %q", results[0].Username, results[1].Username)
		}
	})

	t.Run("escapes SQL LIKE wildcards %, _, and backslash", func(t *testing.T) {
		pctResults, err := repo.Search(ctx, "%", self.ID, 20)
		if err != nil {
			t.Fatalf("Search(%%) failed: %v", err)
		}
		if len(pctResults) != 0 {
			t.Errorf("Search('%%') matched %d users, want 0", len(pctResults))
		}

		// Must match ONLY literal "under_score" and NOT "underXscore" (proving '_' is escaped)
		usResults, err := repo.Search(ctx, "under_score", self.ID, 20)
		if err != nil {
			t.Fatalf("Search(under_score) failed: %v", err)
		}
		if len(usResults) != 1 || usResults[0].Username != "under_score" {
			t.Errorf("Search('under_score') got %+v, want only under_score (must not match underXscore)", usResults)
		}

		// Trailing backslash must be escaped safely without causing a Postgres LIKE syntax error
		bsResults, err := repo.Search(ctx, `\`, self.ID, 20)
		if err != nil {
			t.Fatalf("Search(\\) failed: %v", err)
		}
		if len(bsResults) != 0 {
			t.Errorf("Search('\\\\') matched %d users, want 0", len(bsResults))
		}
	})

	t.Run("defaults limit to 20 when limit <= 0", func(t *testing.T) {
		resetDB(t)
		viewer := seedUser(t, "viewer00", "viewer@example.com", "Viewer")
		for i := 0; i < 25; i++ {
			seedUser(t, fmt.Sprintf("bulk_%02d", i), fmt.Sprintf("bulk_%02d@example.com", i), "Bulk User")
		}
		results, err := repo.Search(ctx, "bulk_", viewer.ID, 0)
		if err != nil {
			t.Fatalf("Search with limit=0 failed: %v", err)
		}
		if len(results) != 20 {
			t.Errorf("len(results) = %d, want default limit 20", len(results))
		}
	})
}
