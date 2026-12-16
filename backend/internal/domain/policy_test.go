package domain_test

import (
	"math"
	"testing"

	"airnotes/backend/internal/domain"
)

func TestNoteAccessPolicies(t *testing.T) {
	const radius = 150.0

	tests := []struct {
		name string
		in   domain.NoteAccessInput
		want domain.NoteAccessDecision
	}{
		// --- Owner privileges (all 4 visibilities + sneaky, near or far, no location) ---
		{
			name: "owner PRIVATE_TOTAL sneaky with no location has full access and never records discovery/unlock",
			in: domain.NoteAccessInput{
				Visibility:            domain.VisibilityPrivateTotal,
				IsSneaky:              true,
				IsOwner:               true,
				HasViewerLocation:     false,
				ProximityRadiusMeters: radius,
			},
			want: domain.NoteAccessDecision{
				CanSeeOnMap:           true,
				CanSeeOnProfile:       true,
				CanReadContent:        true,
				CanEditOrDelete:       true,
				ShouldRecordDiscovery: false,
				ShouldRecordUnlock:    false,
			},
		},
		{
			name: "owner PUBLIC_ONSITE sneaky within proximity still never records discovery or unlock",
			in: domain.NoteAccessInput{
				Visibility:            domain.VisibilityPublicOnsite,
				IsSneaky:              true,
				IsOwner:               true,
				HasViewerLocation:     true,
				DistanceMeters:        10,
				ProximityRadiusMeters: radius,
			},
			want: domain.NoteAccessDecision{
				CanSeeOnMap:           true,
				CanSeeOnProfile:       true,
				CanReadContent:        true,
				CanEditOrDelete:       true,
				ShouldRecordDiscovery: false,
				ShouldRecordUnlock:    false,
			},
		},

		// --- Invalid visibility ---
		{
			name: "invalid visibility denies map/profile/content/recording even for owner, edit still follows IsOwner",
			in: domain.NoteAccessInput{
				Visibility:            domain.NoteVisibility("BOGUS"),
				IsOwner:               true,
				HasViewerLocation:     true,
				DistanceMeters:        0,
				ProximityRadiusMeters: radius,
			},
			want: domain.NoteAccessDecision{
				CanSeeOnMap:           false,
				CanSeeOnProfile:       false,
				CanReadContent:        false,
				CanEditOrDelete:       true,
				ShouldRecordDiscovery: false,
				ShouldRecordUnlock:    false,
			},
		},

		// --- PUBLIC_GLOBAL non-sneaky ---
		{
			name: "stranger PUBLIC_GLOBAL non-sneaky far away can see everywhere and read without unlock",
			in: domain.NoteAccessInput{
				Visibility:            domain.VisibilityPublicGlobal,
				IsSneaky:              false,
				HasViewerLocation:     true,
				DistanceMeters:        50000,
				ProximityRadiusMeters: radius,
			},
			want: domain.NoteAccessDecision{
				CanSeeOnMap:           true,
				CanSeeOnProfile:       true,
				CanReadContent:        true,
				CanEditOrDelete:       false,
				ShouldRecordDiscovery: false,
				ShouldRecordUnlock:    false,
			},
		},
		{
			name: "stranger PUBLIC_GLOBAL non-sneaky within proximity never records discovery or unlock",
			in: domain.NoteAccessInput{
				Visibility:            domain.VisibilityPublicGlobal,
				IsSneaky:              false,
				HasViewerLocation:     true,
				DistanceMeters:        10,
				ProximityRadiusMeters: radius,
			},
			want: domain.NoteAccessDecision{
				CanSeeOnMap:           true,
				CanSeeOnProfile:       true,
				CanReadContent:        true,
				CanEditOrDelete:       false,
				ShouldRecordDiscovery: false,
				ShouldRecordUnlock:    false,
			},
		},

		// --- PUBLIC_GLOBAL sneaky ---
		{
			name: "stranger PUBLIC_GLOBAL sneaky undiscovered far away is completely hidden",
			in: domain.NoteAccessInput{
				Visibility:            domain.VisibilityPublicGlobal,
				IsSneaky:              true,
				HasViewerLocation:     true,
				DistanceMeters:        500,
				ProximityRadiusMeters: radius,
			},
			want: domain.NoteAccessDecision{
				CanSeeOnMap:           false,
				CanSeeOnProfile:       false,
				CanReadContent:        false,
				CanEditOrDelete:       false,
				ShouldRecordDiscovery: false,
				ShouldRecordUnlock:    false,
			},
		},
		{
			name: "stranger PUBLIC_GLOBAL sneaky undiscovered within proximity records discovery only (not unlock)",
			in: domain.NoteAccessInput{
				Visibility:            domain.VisibilityPublicGlobal,
				IsSneaky:              true,
				HasViewerLocation:     true,
				DistanceMeters:        150, // exact inclusive boundary
				ProximityRadiusMeters: radius,
			},
			want: domain.NoteAccessDecision{
				CanSeeOnMap:           true,
				CanSeeOnProfile:       false,
				CanReadContent:        true,
				CanEditOrDelete:       false,
				ShouldRecordDiscovery: true,
				ShouldRecordUnlock:    false,
			},
		},
		{
			name: "stranger PUBLIC_GLOBAL sneaky previously discovered far away is readable on map, hidden on profile",
			in: domain.NoteAccessInput{
				Visibility:            domain.VisibilityPublicGlobal,
				IsSneaky:              true,
				HasDiscovered:         true,
				HasViewerLocation:     true,
				DistanceMeters:        10000,
				ProximityRadiusMeters: radius,
			},
			want: domain.NoteAccessDecision{
				CanSeeOnMap:           true,
				CanSeeOnProfile:       false,
				CanReadContent:        true,
				CanEditOrDelete:       false,
				ShouldRecordDiscovery: false,
				ShouldRecordUnlock:    false,
			},
		},

		// --- PUBLIC_ONSITE non-sneaky ---
		{
			name: "stranger PUBLIC_ONSITE non-sneaky far away sees pin on map and profile but content is locked",
			in: domain.NoteAccessInput{
				Visibility:            domain.VisibilityPublicOnsite,
				IsSneaky:              false,
				HasViewerLocation:     true,
				DistanceMeters:        150.01,
				ProximityRadiusMeters: radius,
			},
			want: domain.NoteAccessDecision{
				CanSeeOnMap:           true,
				CanSeeOnProfile:       true,
				CanReadContent:        false,
				CanEditOrDelete:       false,
				ShouldRecordDiscovery: false,
				ShouldRecordUnlock:    false,
			},
		},
		{
			name: "stranger PUBLIC_ONSITE non-sneaky within proximity unlocks and records unlock",
			in: domain.NoteAccessInput{
				Visibility:            domain.VisibilityPublicOnsite,
				IsSneaky:              false,
				HasViewerLocation:     true,
				DistanceMeters:        149.99,
				ProximityRadiusMeters: radius,
			},
			want: domain.NoteAccessDecision{
				CanSeeOnMap:           true,
				CanSeeOnProfile:       true,
				CanReadContent:        true,
				CanEditOrDelete:       false,
				ShouldRecordDiscovery: false,
				ShouldRecordUnlock:    true,
			},
		},
		{
			name: "stranger PUBLIC_ONSITE non-sneaky already unlocked far away stays readable without re-recording",
			in: domain.NoteAccessInput{
				Visibility:            domain.VisibilityPublicOnsite,
				IsSneaky:              false,
				HasUnlockedContent:    true,
				HasViewerLocation:     false,
				ProximityRadiusMeters: radius,
			},
			want: domain.NoteAccessDecision{
				CanSeeOnMap:           true,
				CanSeeOnProfile:       true,
				CanReadContent:        true,
				CanEditOrDelete:       false,
				ShouldRecordDiscovery: false,
				ShouldRecordUnlock:    false,
			},
		},

		// --- PUBLIC_ONSITE sneaky ---
		{
			name: "stranger PUBLIC_ONSITE sneaky undiscovered within proximity triggers both discovery and unlock",
			in: domain.NoteAccessInput{
				Visibility:            domain.VisibilityPublicOnsite,
				IsSneaky:              true,
				HasViewerLocation:     true,
				DistanceMeters:        20,
				ProximityRadiusMeters: radius,
			},
			want: domain.NoteAccessDecision{
				CanSeeOnMap:           true,
				CanSeeOnProfile:       false,
				CanReadContent:        true,
				CanEditOrDelete:       false,
				ShouldRecordDiscovery: true,
				ShouldRecordUnlock:    true,
			},
		},
		{
			name: "stranger PUBLIC_ONSITE sneaky discovered but NOT unlocked far away sees locked pin on map, hidden on profile",
			in: domain.NoteAccessInput{
				Visibility:            domain.VisibilityPublicOnsite,
				IsSneaky:              true,
				HasDiscovered:         true,
				HasUnlockedContent:    false,
				HasViewerLocation:     true,
				DistanceMeters:        5000,
				ProximityRadiusMeters: radius,
			},
			want: domain.NoteAccessDecision{
				CanSeeOnMap:           true,
				CanSeeOnProfile:       false,
				CanReadContent:        false,
				CanEditOrDelete:       false,
				ShouldRecordDiscovery: false,
				ShouldRecordUnlock:    false,
			},
		},
		{
			name: "stranger PUBLIC_ONSITE sneaky discovered AND unlocked far away can read on map, still hidden on profile",
			in: domain.NoteAccessInput{
				Visibility:            domain.VisibilityPublicOnsite,
				IsSneaky:              true,
				HasDiscovered:         true,
				HasUnlockedContent:    true,
				HasViewerLocation:     false,
				ProximityRadiusMeters: radius,
			},
			want: domain.NoteAccessDecision{
				CanSeeOnMap:           true,
				CanSeeOnProfile:       false,
				CanReadContent:        true,
				CanEditOrDelete:       false,
				ShouldRecordDiscovery: false,
				ShouldRecordUnlock:    false,
			},
		},

		// --- FRIENDS_ONLY ---
		{
			name: "stranger FRIENDS_ONLY denied everywhere even if previously discovered, unlocked, and currently near",
			in: domain.NoteAccessInput{
				Visibility:            domain.VisibilityFriendsOnly,
				IsSneaky:              false,
				IsFriend:              false,
				HasDiscovered:         true,
				HasUnlockedContent:    true,
				HasViewerLocation:     true,
				DistanceMeters:        0,
				ProximityRadiusMeters: radius,
			},
			want: domain.NoteAccessDecision{
				CanSeeOnMap:           false,
				CanSeeOnProfile:       false,
				CanReadContent:        false,
				CanEditOrDelete:       false,
				ShouldRecordDiscovery: false,
				ShouldRecordUnlock:    false,
			},
		},
		{
			name: "friend FRIENDS_ONLY non-sneaky far away sees locked pin on map and profile",
			in: domain.NoteAccessInput{
				Visibility:            domain.VisibilityFriendsOnly,
				IsSneaky:              false,
				IsFriend:              true,
				HasViewerLocation:     true,
				DistanceMeters:        500,
				ProximityRadiusMeters: radius,
			},
			want: domain.NoteAccessDecision{
				CanSeeOnMap:           true,
				CanSeeOnProfile:       true,
				CanReadContent:        false,
				CanEditOrDelete:       false,
				ShouldRecordDiscovery: false,
				ShouldRecordUnlock:    false,
			},
		},
		{
			name: "friend FRIENDS_ONLY sneaky within proximity can discover and unlock, hidden on profile",
			in: domain.NoteAccessInput{
				Visibility:            domain.VisibilityFriendsOnly,
				IsSneaky:              true,
				IsFriend:              true,
				HasViewerLocation:     true,
				DistanceMeters:        50,
				ProximityRadiusMeters: radius,
			},
			want: domain.NoteAccessDecision{
				CanSeeOnMap:           true,
				CanSeeOnProfile:       false,
				CanReadContent:        true,
				CanEditOrDelete:       false,
				ShouldRecordDiscovery: true,
				ShouldRecordUnlock:    true,
			},
		},
		{
			name: "friend FRIENDS_ONLY unlocked far away remains readable",
			in: domain.NoteAccessInput{
				Visibility:            domain.VisibilityFriendsOnly,
				IsSneaky:              false,
				IsFriend:              true,
				HasUnlockedContent:    true,
				HasViewerLocation:     false,
				ProximityRadiusMeters: radius,
			},
			want: domain.NoteAccessDecision{
				CanSeeOnMap:           true,
				CanSeeOnProfile:       true,
				CanReadContent:        true,
				CanEditOrDelete:       false,
				ShouldRecordDiscovery: false,
				ShouldRecordUnlock:    false,
			},
		},

		// --- PRIVATE_TOTAL ---
		{
			name: "non-owner friend PRIVATE_TOTAL denied even when discovered, unlocked, and 0m away",
			in: domain.NoteAccessInput{
				Visibility:            domain.VisibilityPrivateTotal,
				IsSneaky:              false,
				IsOwner:               false,
				IsFriend:              true,
				HasDiscovered:         true,
				HasUnlockedContent:    true,
				HasViewerLocation:     true,
				DistanceMeters:        0,
				ProximityRadiusMeters: radius,
			},
			want: domain.NoteAccessDecision{
				CanSeeOnMap:           false,
				CanSeeOnProfile:       false,
				CanReadContent:        false,
				CanEditOrDelete:       false,
				ShouldRecordDiscovery: false,
				ShouldRecordUnlock:    false,
			},
		},

		// --- Distance / Radius / HasViewerLocation edge cases ---
		{
			name: "HasViewerLocation=false ignores DistanceMeters=0",
			in: domain.NoteAccessInput{
				Visibility:            domain.VisibilityPublicOnsite,
				IsSneaky:              true,
				HasViewerLocation:     false,
				DistanceMeters:        0,
				ProximityRadiusMeters: radius,
			},
			want: domain.NoteAccessDecision{
				CanSeeOnMap:           false,
				CanSeeOnProfile:       false,
				CanReadContent:        false,
				CanEditOrDelete:       false,
				ShouldRecordDiscovery: false,
				ShouldRecordUnlock:    false,
			},
		},
		{
			name: "zero distance with zero radius is within proximity",
			in: domain.NoteAccessInput{
				Visibility:            domain.VisibilityPublicOnsite,
				IsSneaky:              false,
				HasViewerLocation:     true,
				DistanceMeters:        0,
				ProximityRadiusMeters: 0,
			},
			want: domain.NoteAccessDecision{
				CanSeeOnMap:           true,
				CanSeeOnProfile:       true,
				CanReadContent:        true,
				CanEditOrDelete:       false,
				ShouldRecordDiscovery: false,
				ShouldRecordUnlock:    true,
			},
		},
		{
			name: "negative distance is NOT within proximity",
			in: domain.NoteAccessInput{
				Visibility:            domain.VisibilityPublicOnsite,
				IsSneaky:              true,
				HasViewerLocation:     true,
				DistanceMeters:        -1,
				ProximityRadiusMeters: radius,
			},
			want: domain.NoteAccessDecision{},
		},
		{
			name: "NaN distance is NOT within proximity",
			in: domain.NoteAccessInput{
				Visibility:            domain.VisibilityPublicOnsite,
				IsSneaky:              true,
				HasViewerLocation:     true,
				DistanceMeters:        math.NaN(),
				ProximityRadiusMeters: radius,
			},
			want: domain.NoteAccessDecision{},
		},
		{
			name: "+Inf distance is NOT within proximity",
			in: domain.NoteAccessInput{
				Visibility:            domain.VisibilityPublicOnsite,
				IsSneaky:              true,
				HasViewerLocation:     true,
				DistanceMeters:        math.Inf(1),
				ProximityRadiusMeters: radius,
			},
			want: domain.NoteAccessDecision{},
		},
		{
			name: "-Inf distance is NOT within proximity",
			in: domain.NoteAccessInput{
				Visibility:            domain.VisibilityPublicOnsite,
				IsSneaky:              true,
				HasViewerLocation:     true,
				DistanceMeters:        math.Inf(-1),
				ProximityRadiusMeters: radius,
			},
			want: domain.NoteAccessDecision{},
		},
		{
			name: "negative radius is NOT within proximity",
			in: domain.NoteAccessInput{
				Visibility:            domain.VisibilityPublicOnsite,
				IsSneaky:              true,
				HasViewerLocation:     true,
				DistanceMeters:        0,
				ProximityRadiusMeters: -10,
			},
			want: domain.NoteAccessDecision{},
		},
		{
			name: "NaN radius is NOT within proximity",
			in: domain.NoteAccessInput{
				Visibility:            domain.VisibilityPublicOnsite,
				IsSneaky:              true,
				HasViewerLocation:     true,
				DistanceMeters:        0,
				ProximityRadiusMeters: math.NaN(),
			},
			want: domain.NoteAccessDecision{},
		},
		{
			name: "stranger PUBLIC_ONSITE sneaky undiscovered far away cannot read even if HasUnlockedContent flag were set",
			in: domain.NoteAccessInput{
				Visibility:            domain.VisibilityPublicOnsite,
				IsSneaky:              true,
				HasDiscovered:         false,
				HasUnlockedContent:    true,
				HasViewerLocation:     true,
				DistanceMeters:        5000,
				ProximityRadiusMeters: radius,
			},
			want: domain.NoteAccessDecision{},
		},
		{
			name: "friend FRIENDS_ONLY sneaky undiscovered far away is hidden everywhere",
			in: domain.NoteAccessInput{
				Visibility:            domain.VisibilityFriendsOnly,
				IsSneaky:              true,
				IsFriend:              true,
				HasDiscovered:         false,
				HasViewerLocation:     true,
				DistanceMeters:        500,
				ProximityRadiusMeters: radius,
			},
			want: domain.NoteAccessDecision{},
		},
		{
			name: "+Inf radius is NOT within proximity",
			in: domain.NoteAccessInput{
				Visibility:            domain.VisibilityPublicOnsite,
				IsSneaky:              true,
				HasViewerLocation:     true,
				DistanceMeters:        0,
				ProximityRadiusMeters: math.Inf(1),
			},
			want: domain.NoteAccessDecision{},
		},
		{
			name: "-Inf radius is NOT within proximity",
			in: domain.NoteAccessInput{
				Visibility:            domain.VisibilityPublicOnsite,
				IsSneaky:              true,
				HasViewerLocation:     true,
				DistanceMeters:        0,
				ProximityRadiusMeters: math.Inf(-1),
			},
			want: domain.NoteAccessDecision{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := domain.CanSeeOnMap(tc.in); got != tc.want.CanSeeOnMap {
				t.Errorf("CanSeeOnMap = %v, want %v", got, tc.want.CanSeeOnMap)
			}
			if got := domain.CanSeeOnProfile(tc.in); got != tc.want.CanSeeOnProfile {
				t.Errorf("CanSeeOnProfile = %v, want %v", got, tc.want.CanSeeOnProfile)
			}
			if got := domain.CanReadContent(tc.in); got != tc.want.CanReadContent {
				t.Errorf("CanReadContent = %v, want %v", got, tc.want.CanReadContent)
			}
			if got := domain.CanEditOrDelete(tc.in); got != tc.want.CanEditOrDelete {
				t.Errorf("CanEditOrDelete = %v, want %v", got, tc.want.CanEditOrDelete)
			}
			if got := domain.ShouldRecordDiscovery(tc.in); got != tc.want.ShouldRecordDiscovery {
				t.Errorf("ShouldRecordDiscovery = %v, want %v", got, tc.want.ShouldRecordDiscovery)
			}
			if got := domain.ShouldRecordUnlock(tc.in); got != tc.want.ShouldRecordUnlock {
				t.Errorf("ShouldRecordUnlock = %v, want %v", got, tc.want.ShouldRecordUnlock)
			}
			if got := domain.EvaluateNoteAccess(tc.in); got != tc.want {
				t.Errorf("EvaluateNoteAccess = %+v, want %+v", got, tc.want)
			}
		})
	}
}
