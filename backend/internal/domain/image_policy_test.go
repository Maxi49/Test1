package domain_test

import (
	"errors"
	"testing"

	"airnotes/backend/internal/domain"
	"github.com/google/uuid"
)

func intPtr(v int) *int { return &v }

func TestResolvePrimaryImageOnCreate(t *testing.T) {
	id1, id2, id3 := uuid.New(), uuid.New(), uuid.New()

	tests := []struct {
		name       string
		candidates []domain.ImageCandidate
		explicit   *int
		wantIdx    int
		wantErr    error
	}{
		{
			name:       "zero images with nil explicit returns -1 and nil error",
			candidates: nil,
			explicit:   nil,
			wantIdx:    -1,
		},
		{
			name:       "zero images with explicit index 0 returns ErrInvalidInput",
			candidates: []domain.ImageCandidate{},
			explicit:   intPtr(0),
			wantIdx:    -1,
			wantErr:    domain.ErrInvalidInput,
		},
		{
			name: "negative explicit index returns ErrInvalidInput",
			candidates: []domain.ImageCandidate{
				{ID: id1, Origin: domain.ImageOriginGallery, SortOrder: 0},
			},
			explicit: intPtr(-1),
			wantIdx:  -1,
			wantErr:  domain.ErrInvalidInput,
		},
		{
			name: "out-of-bounds explicit index returns ErrInvalidInput",
			candidates: []domain.ImageCandidate{
				{ID: id1, Origin: domain.ImageOriginGallery, SortOrder: 0},
			},
			explicit: intPtr(1),
			wantIdx:  -1,
			wantErr:  domain.ErrInvalidInput,
		},
		{
			name: "in_app wins over gallery by default even when gallery has lower sort order",
			candidates: []domain.ImageCandidate{
				{ID: id1, Origin: domain.ImageOriginGallery, SortOrder: 0},
				{ID: id2, Origin: domain.ImageOriginInApp, SortOrder: 5},
				{ID: id3, Origin: domain.ImageOriginGallery, SortOrder: 1},
			},
			explicit: nil,
			wantIdx:  1,
		},
		{
			name: "multiple in_app picks lowest sort order with earliest index tie-breaker",
			candidates: []domain.ImageCandidate{
				{ID: id1, Origin: domain.ImageOriginInApp, SortOrder: 3},
				{ID: id2, Origin: domain.ImageOriginInApp, SortOrder: 1},
				{ID: id3, Origin: domain.ImageOriginInApp, SortOrder: 1},
			},
			explicit: nil,
			wantIdx:  1,
		},
		{
			name: "gallery-only picks lowest sort order with earliest index tie-breaker",
			candidates: []domain.ImageCandidate{
				{ID: id1, Origin: domain.ImageOriginGallery, SortOrder: 2},
				{ID: id2, Origin: domain.ImageOriginGallery, SortOrder: 0},
				{ID: id3, Origin: domain.ImageOriginGallery, SortOrder: 0},
			},
			explicit: nil,
			wantIdx:  1,
		},
		{
			name: "explicit index overrides in_app default to pick gallery photo",
			candidates: []domain.ImageCandidate{
				{ID: id1, Origin: domain.ImageOriginInApp, SortOrder: 0},
				{ID: id2, Origin: domain.ImageOriginGallery, SortOrder: 1},
				{ID: id3, Origin: domain.ImageOriginGallery, SortOrder: 2},
			},
			explicit: intPtr(2),
			wantIdx:  2,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := domain.ResolvePrimaryImageOnCreate(tc.candidates, tc.explicit)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want %v", err, tc.wantErr)
				}
				if got != tc.wantIdx {
					t.Errorf("idx = %d, want %d", got, tc.wantIdx)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.wantIdx {
				t.Errorf("idx = %d, want %d", got, tc.wantIdx)
			}
		})
	}
}

func TestPickNextPrimaryImage(t *testing.T) {
	id1, id2, id3 := uuid.New(), uuid.New(), uuid.New()

	t.Run("empty returns nil", func(t *testing.T) {
		if got := domain.PickNextPrimaryImage(nil); got != nil {
			t.Errorf("got %v, want nil", got)
		}
		if got := domain.PickNextPrimaryImage([]domain.ImageCandidate{}); got != nil {
			t.Errorf("got %v, want nil", got)
		}
	})

	t.Run("prefers lowest sort_order in_app over gallery", func(t *testing.T) {
		candidates := []domain.ImageCandidate{
			{ID: id1, Origin: domain.ImageOriginGallery, SortOrder: 0},
			{ID: id2, Origin: domain.ImageOriginInApp, SortOrder: 10},
			{ID: id3, Origin: domain.ImageOriginInApp, SortOrder: 4},
		}
		got := domain.PickNextPrimaryImage(candidates)
		if got == nil || *got != id3 {
			t.Fatalf("got %v, want %v", got, id3)
		}
		// Ensure returned pointer is a copy, not aliasing candidates[2].ID
		*got = uuid.New()
		if candidates[2].ID != id3 {
			t.Errorf("mutating returned UUID mutated input slice")
		}
	})

	t.Run("gallery-only picks lowest sort_order with earliest index tie-breaker", func(t *testing.T) {
		candidates := []domain.ImageCandidate{
			{ID: id1, Origin: domain.ImageOriginGallery, SortOrder: 5},
			{ID: id2, Origin: domain.ImageOriginGallery, SortOrder: 2},
			{ID: id3, Origin: domain.ImageOriginGallery, SortOrder: 2},
		}
		got := domain.PickNextPrimaryImage(candidates)
		if got == nil || *got != id2 {
			t.Fatalf("got %v, want %v", got, id2)
		}
	})
}

func TestResolvePrimaryImageOnUpdate(t *testing.T) {
	id1, id2, id3, missingID := uuid.New(), uuid.New(), uuid.New(), uuid.New()

	t.Run("empty remaining with nil explicit returns nil, nil", func(t *testing.T) {
		got, err := domain.ResolvePrimaryImageOnUpdate(nil, nil)
		if err != nil || got != nil {
			t.Fatalf("got (%v, %v), want (nil, nil)", got, err)
		}
	})

	t.Run("empty remaining with explicit ID returns ErrInvalidInput", func(t *testing.T) {
		got, err := domain.ResolvePrimaryImageOnUpdate([]domain.ImageCandidate{}, &id1)
		if !errors.Is(err, domain.ErrInvalidInput) || got != nil {
			t.Fatalf("got (%v, %v), want (nil, ErrInvalidInput)", got, err)
		}
	})

	t.Run("explicit ID not in remaining returns ErrInvalidInput", func(t *testing.T) {
		remaining := []domain.ImageCandidate{
			{ID: id1, Origin: domain.ImageOriginInApp, SortOrder: 0, IsPrimary: true},
		}
		got, err := domain.ResolvePrimaryImageOnUpdate(remaining, &missingID)
		if !errors.Is(err, domain.ErrInvalidInput) || got != nil {
			t.Fatalf("got (%v, %v), want (nil, ErrInvalidInput)", got, err)
		}
	})

	t.Run("explicit ID switches primary regardless of origin", func(t *testing.T) {
		remaining := []domain.ImageCandidate{
			{ID: id1, Origin: domain.ImageOriginInApp, SortOrder: 0, IsPrimary: true},
			{ID: id2, Origin: domain.ImageOriginGallery, SortOrder: 1, IsPrimary: false},
		}
		got, err := domain.ResolvePrimaryImageOnUpdate(remaining, &id2)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if got == nil || *got != id2 {
			t.Fatalf("got %v, want %v", got, id2)
		}
	})

	t.Run("nil explicit preserves existing primary even when new in_app is added", func(t *testing.T) {
		remaining := []domain.ImageCandidate{
			{ID: id1, Origin: domain.ImageOriginGallery, SortOrder: 1, IsPrimary: true},
			{ID: id2, Origin: domain.ImageOriginInApp, SortOrder: 2, IsPrimary: false},
		}
		got, err := domain.ResolvePrimaryImageOnUpdate(remaining, nil)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if got == nil || *got != id1 {
			t.Fatalf("got %v, want %v", got, id1)
		}
	})

	t.Run("nil explicit promotes next eligible image when previous primary was deleted", func(t *testing.T) {
		remaining := []domain.ImageCandidate{
			{ID: id1, Origin: domain.ImageOriginGallery, SortOrder: 1, IsPrimary: false},
			{ID: id2, Origin: domain.ImageOriginInApp, SortOrder: 3, IsPrimary: false},
			{ID: id3, Origin: domain.ImageOriginGallery, SortOrder: 0, IsPrimary: false},
		}
		got, err := domain.ResolvePrimaryImageOnUpdate(remaining, nil)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if got == nil || *got != id2 {
			t.Fatalf("got %v, want %v (in_app fallback)", got, id2)
		}
	})

	t.Run("nil explicit promotes lowest sort_order gallery when only gallery images remain", func(t *testing.T) {
		remaining := []domain.ImageCandidate{
			{ID: id1, Origin: domain.ImageOriginGallery, SortOrder: 4, IsPrimary: false},
			{ID: id2, Origin: domain.ImageOriginGallery, SortOrder: 1, IsPrimary: false},
			{ID: id3, Origin: domain.ImageOriginGallery, SortOrder: 2, IsPrimary: false},
		}
		got, err := domain.ResolvePrimaryImageOnUpdate(remaining, nil)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if got == nil || *got != id2 {
			t.Fatalf("got %v, want %v", got, id2)
		}
	})
}
