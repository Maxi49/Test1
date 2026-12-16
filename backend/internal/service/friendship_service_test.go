package service_test

import (
	"context"
	"errors"
	"testing"

	"airnotes/backend/internal/domain"
	"airnotes/backend/internal/service"
	"github.com/google/uuid"
)

func TestFriendshipService_FullLifecycleAndGuards(t *testing.T) {
	ctx := context.Background()
	users := newFakeUserRepo()
	friendships := newFakeFriendshipRepo(users)
	svc := service.NewFriendshipService(users, friendships)

	alice := &domain.User{Username: "alice", Email: "alice@example.com", PasswordHash: "h", DisplayName: "Alice"}
	bob := &domain.User{Username: "bob", Email: "bob@example.com", PasswordHash: "h", DisplayName: "Bob"}
	carol := &domain.User{Username: "carol", Email: "carol@example.com", PasswordHash: "h", DisplayName: "Carol"}
	for _, u := range []*domain.User{alice, bob, carol} {
		_ = users.Create(ctx, u)
	}

	// Self-request -> ErrInvalidInput
	if _, err := svc.SendRequest(ctx, alice.ID, alice.ID); !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("self request err = %v, want ErrInvalidInput", err)
	}

	// Nonexistent addressee -> ErrNotFound
	if _, err := svc.SendRequest(ctx, alice.ID, uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("missing addressee err = %v, want ErrNotFound", err)
	}

	// Empty lists return non-nil slices
	initFriends, err := svc.ListFriends(ctx, alice.ID)
	if err != nil || initFriends == nil || len(initFriends) != 0 {
		t.Errorf("ListFriends empty = (%#v, %v), want non-nil empty slice", initFriends, err)
	}
	initPending, err := svc.ListPendingRequests(ctx, alice.ID)
	if err != nil || initPending.Incoming == nil || initPending.Outgoing == nil {
		t.Errorf("ListPendingRequests empty slices should be non-nil: %#v (err=%v)", initPending, err)
	}

	// Alice -> Bob request
	reqAB, err := svc.SendRequest(ctx, alice.ID, bob.ID)
	if err != nil {
		t.Fatalf("SendRequest(A->B) failed: %v", err)
	}
	if reqAB.Status != domain.FriendshipStatusPending || reqAB.User.ID != bob.ID {
		t.Errorf("unexpected reqAB: %+v", reqAB)
	}

	// Duplicate A -> B and inverse B -> A return ErrFriendRequestExists
	if _, err := svc.SendRequest(ctx, alice.ID, bob.ID); !errors.Is(err, domain.ErrFriendRequestExists) {
		t.Errorf("duplicate A->B err = %v, want ErrFriendRequestExists", err)
	}
	if _, err := svc.SendRequest(ctx, bob.ID, alice.ID); !errors.Is(err, domain.ErrFriendRequestExists) {
		t.Errorf("inverse B->A err = %v, want ErrFriendRequestExists", err)
	}

	// ListPendingRequests splits Incoming vs Outgoing accurately
	alicePending, err := svc.ListPendingRequests(ctx, alice.ID)
	if err != nil || len(alicePending.Outgoing) != 1 || len(alicePending.Incoming) != 0 {
		t.Errorf("alice pending = %+v (err=%v), want 1 outgoing, 0 incoming", alicePending, err)
	}
	bobPending, err := svc.ListPendingRequests(ctx, bob.ID)
	if err != nil || len(bobPending.Incoming) != 1 || len(bobPending.Outgoing) != 0 {
		t.Errorf("bob pending = %+v (err=%v), want 1 incoming, 0 outgoing", bobPending, err)
	}

	// Requester (Alice) and third party (Carol) cannot accept
	if _, err := svc.AcceptRequest(ctx, alice.ID, reqAB.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("requester AcceptRequest err = %v, want ErrForbidden", err)
	}
	if _, err := svc.AcceptRequest(ctx, carol.ID, reqAB.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("third-party AcceptRequest err = %v, want ErrForbidden", err)
	}
	if _, err := svc.AcceptRequest(ctx, bob.ID, uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("missing AcceptRequest err = %v, want ErrNotFound", err)
	}

	// Third party cannot reject
	if err := svc.RejectRequest(ctx, carol.ID, reqAB.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("third-party RejectRequest err = %v, want ErrForbidden", err)
	}

	// RemoveFriend while still pending returns ErrNotFound
	if err := svc.RemoveFriend(ctx, alice.ID, bob.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("RemoveFriend while pending err = %v, want ErrNotFound", err)
	}

	// Bob accepts
	accepted, err := svc.AcceptRequest(ctx, bob.ID, reqAB.ID)
	if err != nil {
		t.Fatalf("AcceptRequest failed: %v", err)
	}
	if accepted.Status != domain.FriendshipStatusAccepted || accepted.User.ID != alice.ID {
		t.Errorf("accepted = %+v, want status=accepted user=alice", accepted)
	}

	// Accepting or rejecting an already-accepted friendship -> ErrConflict
	if _, err := svc.AcceptRequest(ctx, bob.ID, reqAB.ID); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("re-accept err = %v, want ErrConflict", err)
	}
	if err := svc.RejectRequest(ctx, bob.ID, reqAB.ID); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("reject accepted err = %v, want ErrConflict", err)
	}

	// Sending request while already friends -> ErrAlreadyFriends
	if _, err := svc.SendRequest(ctx, alice.ID, bob.ID); !errors.Is(err, domain.ErrAlreadyFriends) {
		t.Errorf("send while friends err = %v, want ErrAlreadyFriends", err)
	}

	// ListFriends shows mutual friendship
	aliceFriends, err := svc.ListFriends(ctx, alice.ID)
	if err != nil || len(aliceFriends) != 1 || aliceFriends[0].ID != bob.ID {
		t.Errorf("alice friends = %+v (err=%v), want [bob]", aliceFriends, err)
	}

	// RemoveFriend self -> ErrInvalidInput
	if err := svc.RemoveFriend(ctx, alice.ID, alice.ID); !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("RemoveFriend self err = %v, want ErrInvalidInput", err)
	}

	// RemoveFriend succeeds
	if err := svc.RemoveFriend(ctx, alice.ID, bob.ID); err != nil {
		t.Fatalf("RemoveFriend failed: %v", err)
	}
	if err := svc.RemoveFriend(ctx, alice.ID, bob.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("RemoveFriend twice err = %v, want ErrNotFound", err)
	}

	// Requester cancel & addressee reject flows
	reqAC, err := svc.SendRequest(ctx, alice.ID, carol.ID)
	if err != nil {
		t.Fatalf("SendRequest(A->C) failed: %v", err)
	}
	if err := svc.RejectRequest(ctx, alice.ID, reqAC.ID); err != nil {
		t.Errorf("requester cancel RejectRequest failed: %v", err)
	}

	reqAC2, err := svc.SendRequest(ctx, alice.ID, carol.ID)
	if err != nil {
		t.Fatalf("SendRequest(A->C #2) failed: %v", err)
	}
	if err := svc.RejectRequest(ctx, carol.ID, reqAC2.ID); err != nil {
		t.Errorf("addressee RejectRequest failed: %v", err)
	}
	if err := svc.RejectRequest(ctx, carol.ID, reqAC2.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("RejectRequest missing err = %v, want ErrNotFound", err)
	}
}
