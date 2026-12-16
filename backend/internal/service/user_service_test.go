package service_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"airnotes/backend/internal/domain"
	"airnotes/backend/internal/service"
	"github.com/google/uuid"
)

func TestUserService_ProfileAndSearch(t *testing.T) {
	ctx := context.Background()
	users := newFakeUserRepo()
	friendships := newFakeFriendshipRepo(users)
	notes := newFakeNoteRepo(users, friendships)
	svc := service.NewUserService(users, friendships, notes)

	alice := &domain.User{Username: "alice", Email: "alice@example.com", PasswordHash: "h", DisplayName: "Alice", Bio: "Hi"}
	bob := &domain.User{Username: "bob", Email: "bob@example.com", PasswordHash: "h", DisplayName: "Bob Match", Bio: ""}
	carol := &domain.User{Username: "carol", Email: "carol@example.com", PasswordHash: "h", DisplayName: "Carol Match", Bio: ""}
	dave := &domain.User{Username: "dave", Email: "dave@example.com", PasswordHash: "h", DisplayName: "Dave Match", Bio: ""}
	eve := &domain.User{Username: "eve", Email: "eve@example.com", PasswordHash: "h", DisplayName: "Eve Match", Bio: ""}
	for _, u := range []*domain.User{alice, bob, carol, dave, eve} {
		if err := users.Create(ctx, u); err != nil {
			t.Fatalf("create user %s: %v", u.Username, err)
		}
	}

	// Alice and Bob are accepted friends; Alice sent pending to Carol; Dave sent pending to Alice
	fAB, _ := friendships.CreateRequest(ctx, alice.ID, bob.ID)
	_, _ = friendships.Accept(ctx, fAB.ID)
	_, _ = friendships.CreateRequest(ctx, alice.ID, carol.ID)
	_, _ = friendships.CreateRequest(ctx, dave.ID, alice.ID)

	// Alice has 4 notes: 1 PUBLIC_GLOBAL, 1 FRIENDS_ONLY, 1 PRIVATE_TOTAL, 1 PUBLIC_GLOBAL sneaky
	for _, n := range []*domain.Note{
		{AuthorID: alice.ID, Title: "g", Description: "d", Visibility: domain.VisibilityPublicGlobal, IsSneaky: false},
		{AuthorID: alice.ID, Title: "f", Description: "d", Visibility: domain.VisibilityFriendsOnly, IsSneaky: false},
		{AuthorID: alice.ID, Title: "p", Description: "d", Visibility: domain.VisibilityPrivateTotal, IsSneaky: false},
		{AuthorID: alice.ID, Title: "s", Description: "d", Visibility: domain.VisibilityPublicGlobal, IsSneaky: true},
	} {
		_ = notes.Create(ctx, n, nil)
	}

	t.Run("GetProfile self includes all own notes, accepted friends count, IsSelf=true, status=none", func(t *testing.T) {
		p, err := svc.GetProfile(ctx, alice.ID, alice.ID)
		if err != nil {
			t.Fatalf("GetProfile(self) failed: %v", err)
		}
		if !p.IsSelf || p.FriendshipStatus != domain.ProfileFriendshipNone {
			t.Errorf("IsSelf=%v status=%q, want true/none", p.IsSelf, p.FriendshipStatus)
		}
		if p.NotesCount != 4 || p.FriendsCount != 1 {
			t.Errorf("NotesCount=%d FriendsCount=%d, want 4/1", p.NotesCount, p.FriendsCount)
		}
	})

	t.Run("GetProfile friend sees non-sneaky public+friends notes and accepted status", func(t *testing.T) {
		p, err := svc.GetProfile(ctx, bob.ID, alice.ID)
		if err != nil {
			t.Fatalf("GetProfile(friend) failed: %v", err)
		}
		if p.IsSelf || p.FriendshipStatus != domain.ProfileFriendshipAccepted {
			t.Errorf("IsSelf=%v status=%q, want false/accepted", p.IsSelf, p.FriendshipStatus)
		}
		if p.NotesCount != 2 {
			t.Errorf("NotesCount=%d, want 2 (excludes sneaky and PRIVATE_TOTAL)", p.NotesCount)
		}
	})

	t.Run("GetProfile pending_sent, pending_received, and true stranger", func(t *testing.T) {
		pSent, err := svc.GetProfile(ctx, alice.ID, carol.ID)
		if err != nil || pSent.FriendshipStatus != domain.ProfileFriendshipPendingSent {
			t.Errorf("alice->carol got (%+v, %v), want pending_sent", pSent, err)
		}
		pRecv, err := svc.GetProfile(ctx, alice.ID, dave.ID)
		if err != nil || pRecv.FriendshipStatus != domain.ProfileFriendshipPendingReceived {
			t.Errorf("alice->dave got (%+v, %v), want pending_received", pRecv, err)
		}
		pPendingTarget, err := svc.GetProfile(ctx, carol.ID, alice.ID)
		if err != nil || pPendingTarget.NotesCount != 1 || pPendingTarget.FriendshipStatus != domain.ProfileFriendshipPendingReceived {
			t.Errorf("carol->alice got (%+v, %v), want NotesCount=1 pending_received", pPendingTarget, err)
		}
		pStranger, err := svc.GetProfile(ctx, eve.ID, alice.ID)
		if err != nil || pStranger.IsSelf || pStranger.NotesCount != 1 || pStranger.FriendshipStatus != domain.ProfileFriendshipNone {
			t.Errorf("eve->alice got (%+v, %v), want IsSelf=false NotesCount=1 status=none", pStranger, err)
		}
	})

	t.Run("GetProfile missing user returns ErrNotFound", func(t *testing.T) {
		if _, err := svc.GetProfile(ctx, alice.ID, uuid.New()); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("err = %v, want ErrNotFound", err)
		}
	})

	t.Run("UpdateProfile trims fields and validates bounds", func(t *testing.T) {
		updated, err := svc.UpdateProfile(ctx, alice.ID, service.UpdateProfileInput{
			DisplayName: "  Alice Updated  ",
			Bio:         "  New Bio  ",
		})
		if err != nil {
			t.Fatalf("UpdateProfile failed: %v", err)
		}
		if updated.DisplayName != "Alice Updated" || updated.Bio != "New Bio" {
			t.Errorf("got (%q, %q), want trimmed", updated.DisplayName, updated.Bio)
		}

		if _, err := svc.UpdateProfile(ctx, alice.ID, service.UpdateProfileInput{DisplayName: "   ", Bio: "ok"}); !errors.Is(err, domain.ErrInvalidInput) {
			t.Errorf("empty display_name err = %v, want ErrInvalidInput", err)
		}
		if _, err := svc.UpdateProfile(ctx, alice.ID, service.UpdateProfileInput{DisplayName: strings.Repeat("a", 81), Bio: "ok"}); !errors.Is(err, domain.ErrInvalidInput) {
			t.Errorf("overlong display_name err = %v, want ErrInvalidInput", err)
		}
		if _, err := svc.UpdateProfile(ctx, alice.ID, service.UpdateProfileInput{DisplayName: "Valid", Bio: strings.Repeat("b", 501)}); !errors.Is(err, domain.ErrInvalidInput) {
			t.Errorf("overlong bio err = %v, want ErrInvalidInput", err)
		}
	})

	t.Run("SearchUsers handles empty query, excludes self, and maps friendship statuses", func(t *testing.T) {
		empty, err := svc.SearchUsers(ctx, alice.ID, "   ")
		if err != nil {
			t.Fatalf("SearchUsers empty failed: %v", err)
		}
		if empty == nil || len(empty) != 0 {
			t.Errorf("expected non-nil empty slice, got %#v", empty)
		}

		res, err := svc.SearchUsers(ctx, alice.ID, "Match")
		if err != nil {
			t.Fatalf("SearchUsers('Match') failed: %v", err)
		}
		if len(res) != 4 {
			t.Fatalf("SearchUsers('Match') len=%d, want 4 (%+v)", len(res), res)
		}
		wantStatuses := map[uuid.UUID]domain.ProfileFriendshipStatus{
			bob.ID:   domain.ProfileFriendshipAccepted,
			carol.ID: domain.ProfileFriendshipPendingSent,
			dave.ID:  domain.ProfileFriendshipPendingReceived,
			eve.ID:   domain.ProfileFriendshipNone, // missing key from GetStatusesWithUsers MUST default to "none", not ""
		}
		for _, item := range res {
			want := wantStatuses[item.ID]
			if item.FriendshipStatus != want {
				t.Errorf("user %s FriendshipStatus = %q, want %q", item.Username, item.FriendshipStatus, want)
			}
		}

		noMatch, err := svc.SearchUsers(ctx, alice.ID, "zzzzzz")
		if err != nil || noMatch == nil || len(noMatch) != 0 {
			t.Errorf("expected non-nil empty slice on no match, got (%#v, %v)", noMatch, err)
		}
	})
}
