package domain

import "github.com/google/uuid"

// ImageCandidate represents a candidate image participating in primary-image selection.
type ImageCandidate struct {
	ID        uuid.UUID
	Origin    ImageOrigin
	SortOrder int
	IsPrimary bool
}

// pickBestImageIndex picks the lowest SortOrder among in_app candidates if any exist,
// otherwise the lowest SortOrder across all candidates (tie-breaker: earliest slice index).
func pickBestImageIndex(candidates []ImageCandidate) int {
	if len(candidates) == 0 {
		return -1
	}

	bestInApp := -1
	bestOverall := 0
	for i, c := range candidates {
		if c.SortOrder < candidates[bestOverall].SortOrder {
			bestOverall = i
		}
		if c.Origin == ImageOriginInApp {
			if bestInApp == -1 || c.SortOrder < candidates[bestInApp].SortOrder {
				bestInApp = i
			}
		}
	}

	if bestInApp != -1 {
		return bestInApp
	}
	return bestOverall
}

// ResolvePrimaryImageOnCreate selects the 0-based index of the primary image when creating a note.
// Returns (-1, nil) if candidates is empty and explicitPrimaryIndex is nil.
// Returns ErrInvalidInput if explicitPrimaryIndex is out of bounds.
func ResolvePrimaryImageOnCreate(candidates []ImageCandidate, explicitPrimaryIndex *int) (int, error) {
	if explicitPrimaryIndex != nil {
		idx := *explicitPrimaryIndex
		if len(candidates) == 0 || idx < 0 || idx >= len(candidates) {
			return -1, ErrInvalidInput
		}
		return idx, nil
	}
	if len(candidates) == 0 {
		return -1, nil
	}
	return pickBestImageIndex(candidates), nil
}

// ResolvePrimaryImageOnUpdate determines the primary image UUID after applying image additions and removals on note update.
// Returns (nil, nil) if remaining is empty and explicitPrimaryID is nil.
// Returns ErrInvalidInput if explicitPrimaryID is not present in remaining.
func ResolvePrimaryImageOnUpdate(remaining []ImageCandidate, explicitPrimaryID *uuid.UUID) (*uuid.UUID, error) {
	if len(remaining) == 0 {
		if explicitPrimaryID != nil {
			return nil, ErrInvalidInput
		}
		return nil, nil
	}

	if explicitPrimaryID != nil {
		for _, c := range remaining {
			if c.ID == *explicitPrimaryID {
				id := *explicitPrimaryID
				return &id, nil
			}
		}
		return nil, ErrInvalidInput
	}

	// Preserve existing primary selection if it survived the update.
	for _, c := range remaining {
		if c.IsPrimary {
			id := c.ID
			return &id, nil
		}
	}

	return PickNextPrimaryImage(remaining), nil
}

// PickNextPrimaryImage deterministically chooses the fallback primary image from non-empty candidates:
// lowest SortOrder among in_app images if any exist; otherwise lowest SortOrder overall (tie-breaker: earliest slice index).
func PickNextPrimaryImage(candidates []ImageCandidate) *uuid.UUID {
	idx := pickBestImageIndex(candidates)
	if idx < 0 {
		return nil
	}
	id := candidates[idx].ID
	return &id
}
