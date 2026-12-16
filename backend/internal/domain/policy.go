package domain

import "math"

// NoteAccessInput captures all inputs required to evaluate visibility, unlock, and persistence rules for a note.
type NoteAccessInput struct {
	Visibility            NoteVisibility
	IsSneaky              bool
	IsOwner               bool
	IsFriend              bool
	HasDiscovered         bool
	HasUnlockedContent    bool
	HasViewerLocation     bool
	DistanceMeters        float64
	ProximityRadiusMeters float64
}

// NoteAccessDecision is the combined authorization evaluation for a viewer looking at a note.
type NoteAccessDecision struct {
	CanSeeOnMap           bool
	CanSeeOnProfile       bool
	CanReadContent        bool
	CanEditOrDelete       bool
	ShouldRecordDiscovery bool
	ShouldRecordUnlock    bool
}

func isFiniteNonNegative(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0
}

func isWithinProximityInput(in NoteAccessInput) bool {
	return in.HasViewerLocation &&
		isFiniteNonNegative(in.DistanceMeters) &&
		isFiniteNonNegative(in.ProximityRadiusMeters) &&
		in.DistanceMeters <= in.ProximityRadiusMeters
}

func isAudienceAllowed(in NoteAccessInput) bool {
	if in.IsOwner {
		return true
	}
	switch in.Visibility {
	case VisibilityPublicGlobal, VisibilityPublicOnsite:
		return true
	case VisibilityFriendsOnly:
		return in.IsFriend
	default:
		return false
	}
}

// CanSeeOnMap reports whether the viewer is authorized to see this note's pin on the map.
func CanSeeOnMap(in NoteAccessInput) bool {
	if !in.Visibility.IsValid() {
		return false
	}
	if in.IsOwner {
		return true
	}
	if !isAudienceAllowed(in) {
		return false
	}
	if in.IsSneaky {
		return in.HasDiscovered || isWithinProximityInput(in)
	}
	return true
}

// CanSeeOnProfile reports whether the viewer is authorized to see this note on the author's profile.
func CanSeeOnProfile(in NoteAccessInput) bool {
	if !in.Visibility.IsValid() {
		return false
	}
	if in.IsOwner {
		return true
	}
	// Sneaky notes are never revealed on another user's profile, even after discovery.
	if in.IsSneaky {
		return false
	}
	return isAudienceAllowed(in)
}

// CanReadContent reports whether the viewer is authorized to read the note's title, description, images, and audio.
func CanReadContent(in NoteAccessInput) bool {
	if !in.Visibility.IsValid() {
		return false
	}
	if in.IsOwner {
		return true
	}
	if !isAudienceAllowed(in) {
		return false
	}
	withinProximity := isWithinProximityInput(in)
	if in.IsSneaky && !in.HasDiscovered && !withinProximity {
		return false
	}
	if in.Visibility == VisibilityPublicGlobal {
		return true
	}
	if in.Visibility == VisibilityPublicOnsite || in.Visibility == VisibilityFriendsOnly {
		return in.HasUnlockedContent || withinProximity
	}
	return false
}

// CanEditOrDelete reports whether the viewer is authorized to edit or delete the note (owner only, location-independent).
func CanEditOrDelete(in NoteAccessInput) bool {
	return in.IsOwner
}

// ShouldRecordDiscovery reports whether viewing the note from the viewer's current location should persist sneaky discovery.
func ShouldRecordDiscovery(in NoteAccessInput) bool {
	return !in.IsOwner &&
		in.Visibility.IsValid() &&
		isAudienceAllowed(in) &&
		in.IsSneaky &&
		!in.HasDiscovered &&
		isWithinProximityInput(in)
}

// ShouldRecordUnlock reports whether reading a location-restricted note from the viewer's current location should persist content unlock.
func ShouldRecordUnlock(in NoteAccessInput) bool {
	return !in.IsOwner &&
		in.Visibility.IsValid() &&
		isAudienceAllowed(in) &&
		(in.Visibility == VisibilityPublicOnsite || in.Visibility == VisibilityFriendsOnly) &&
		!in.HasUnlockedContent &&
		isWithinProximityInput(in)
}

// EvaluateNoteAccess computes the complete NoteAccessDecision in one call.
func EvaluateNoteAccess(in NoteAccessInput) NoteAccessDecision {
	return NoteAccessDecision{
		CanSeeOnMap:           CanSeeOnMap(in),
		CanSeeOnProfile:       CanSeeOnProfile(in),
		CanReadContent:        CanReadContent(in),
		CanEditOrDelete:       CanEditOrDelete(in),
		ShouldRecordDiscovery: ShouldRecordDiscovery(in),
		ShouldRecordUnlock:    ShouldRecordUnlock(in),
	}
}
