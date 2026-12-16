package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"airnotes/backend/internal/domain"
	"airnotes/backend/internal/repository"
	"github.com/google/uuid"
)

func TestPGFriendshipRepository_LifecycleAndCanonicalUniqueness(t *testing.T) {
	resetDB(t)
	ctx := context.Background()
	repo := repository.NewPGFriendshipRepository(testDB)

	alice := seedUser(t, "alice", "alice@example.com", "Alice")
	bob := seedUser(t, "bob", "bob@example.com", "Bob")

	// Create pending request A -> B
	req, err := repo.CreateRequest(ctx, alice.ID, bob.ID)
	if err != nil {
		t.Fatalf("CreateRequest failed: %v", err)
	}
	if req.ID == uuid.Nil || req.RequesterID != alice.ID || req.AddresseeID != bob.ID || req.Status != domain.FriendshipStatusPending {
		t.Fatalf("unexpected request row: %+v", req)
	}

	// Duplicate A -> B returns ErrConflict
	if _, err := repo.CreateRequest(ctx, alice.ID, bob.ID); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("duplicate (A,B) err = %v, want ErrConflict", err)
	}

	// Inverted B -> A also returns ErrConflict due to uq_friendships_pair
	if _, err := repo.CreateRequest(ctx, bob.ID, alice.ID); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("inverted (B,A) err = %v, want ErrConflict", err)
	}

	// GetByID & GetBetween in both directions
	gotByID, err := repo.GetByID(ctx, req.ID)
	if err != nil || gotByID.ID != req.ID {
		t.Fatalf("GetByID got (%+v, %v), want %v", gotByID, err, req.ID)
	}
	if _, err := repo.GetByID(ctx, uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("GetByID(missing) err = %v, want ErrNotFound", err)
	}

	betweenAB, err := repo.GetBetween(ctx, alice.ID, bob.ID)
	if err != nil || betweenAB.ID != req.ID {
		t.Fatalf("GetBetween(A,B) got (%+v, %v)", betweenAB, err)
	}
	betweenBA, err := repo.GetBetween(ctx, bob.ID, alice.ID)
	if err != nil || betweenBA.ID != req.ID {
		t.Fatalf("GetBetween(B,A) got (%+v, %v)", betweenBA, err)
	}

	// While pending, AreFriends is false and CountAccepted is 0
	if friends, err := repo.AreFriends(ctx, alice.ID, bob.ID); err != nil || friends {
		t.Errorf("AreFriends while pending = (%v, %v), want (false, nil)", friends, err)
	}
	if count, err := repo.CountAccepted(ctx, alice.ID); err != nil || count != 0 {
		t.Errorf("CountAccepted while pending = (%d, %v), want (0, nil)", count, err)
	}

	// Accept request
	time.Sleep(5 * time.Millisecond)
	accepted, err := repo.Accept(ctx, req.ID)
	if err != nil {
		t.Fatalf("Accept failed: %v", err)
	}
	if accepted.Status != domain.FriendshipStatusAccepted {
		t.Errorf("Status = %q, want accepted", accepted.Status)
	}
	if !accepted.UpdatedAt.After(req.UpdatedAt) {
		t.Errorf("expected UpdatedAt to advance on Accept")
	}
	if _, err := repo.Accept(ctx, uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("Accept(missing) err = %v, want ErrNotFound", err)
	}

	// After accept, AreFriends is true in both directions
	if ok, err := repo.AreFriends(ctx, alice.ID, bob.ID); err != nil || !ok {
		t.Errorf("AreFriends(A,B) = (%v, %v), want (true, nil)", ok, err)
	}
	if ok, err := repo.AreFriends(ctx, bob.ID, alice.ID); err != nil || !ok {
		t.Errorf("AreFriends(B,A) = (%v, %v), want (true, nil)", ok, err)
	}

	// DeleteBetween works in reversed order (B, A)
	if err := repo.DeleteBetween(ctx, bob.ID, alice.ID); err != nil {
		t.Fatalf("DeleteBetween(B,A) failed: %v", err)
	}
	if err := repo.DeleteBetween(ctx, alice.ID, bob.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("DeleteBetween second time err = %v, want ErrNotFound", err)
	}
	if _, err := repo.GetBetween(ctx, alice.ID, bob.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("GetBetween after delete err = %v, want ErrNotFound", err)
	}
}

func TestPGFriendshipRepository_DeleteByIDAndListingsAndStatuses(t *testing.T) {
	resetDB(t)
	ctx := context.Background()
	repo := repository.NewPGFriendshipRepository(testDB)

	me := seedUser(t, "me_user", "me@example.com", "Me")
	charlie := seedUser(t, "charlie", "charlie@example.com", "Charlie")
	alpha := seedUser(t, "alpha", "alpha@example.com", "Alpha")
	sentTarget := seedUser(t, "sent_user", "sent@example.com", "Sent")
	recvSender := seedUser(t, "recv_user", "recv@example.com", "Recv")
	stranger := seedUser(t, "stranger", "stranger@example.com", "Stranger")

	// Two accepted friendships (one where me is requester, one where me is addressee)
	f1, err := repo.CreateRequest(ctx, me.ID, charlie.ID)
	if err != nil {
		t.Fatalf("CreateRequest f1: %v", err)
	}
	if _, err := repo.Accept(ctx, f1.ID); err != nil {
		t.Fatalf("Accept f1: %v", err)
	}

	f2, err := repo.CreateRequest(ctx, alpha.ID, me.ID)
	if err != nil {
		t.Fatalf("CreateRequest f2: %v", err)
	}
	if _, err := repo.Accept(ctx, f2.ID); err != nil {
		t.Fatalf("Accept f2: %v", err)
	}

	// Two pending requests (ordered by created_at DESC)
	pSent, err := repo.CreateRequest(ctx, me.ID, sentTarget.ID)
	if err != nil {
		t.Fatalf("CreateRequest pSent: %v", err)
	}
	time.Sleep(10 * time.Millisecond)
	pRecv, err := repo.CreateRequest(ctx, recvSender.ID, me.ID)
	if err != nil {
		t.Fatalf("CreateRequest pRecv: %v", err)
	}

	// CountAccepted
	if cnt, err := repo.CountAccepted(ctx, me.ID); err != nil || cnt != 2 {
		t.Errorf("CountAccepted = (%d, %v), want (2, nil)", cnt, err)
	}

	// ListAcceptedFriends ordered by username ASC
	friends, err := repo.ListAcceptedFriends(ctx, me.ID)
	if err != nil {
		t.Fatalf("ListAcceptedFriends failed: %v", err)
	}
	if len(friends) != 2 || friends[0].Username != "alpha" || friends[1].Username != "charlie" {
		t.Errorf("ListAcceptedFriends got %+v, want [alpha, charlie]", friends)
	}

	// ListPendingRequests ordered by created_at DESC with accurate OtherUser
	pending, err := repo.ListPendingRequests(ctx, me.ID)
	if err != nil {
		t.Fatalf("ListPendingRequests failed: %v", err)
	}
	if len(pending) != 2 {
		t.Fatalf("len(pending) = %d, want 2", len(pending))
	}
	if pending[0].Friendship.ID != pRecv.ID || pending[0].OtherUser.ID != recvSender.ID {
		t.Errorf("pending[0] = %+v, want pRecv with recvSender", pending[0])
	}
	if pending[1].Friendship.ID != pSent.ID || pending[1].OtherUser.ID != sentTarget.ID {
		t.Errorf("pending[1] = %+v, want pSent with sentTarget", pending[1])
	}

	// GetStatusesWithUsers
	statuses, err := repo.GetStatusesWithUsers(ctx, me.ID, []uuid.UUID{
		charlie.ID,
		alpha.ID,
		sentTarget.ID,
		recvSender.ID,
		stranger.ID,
	})
	if err != nil {
		t.Fatalf("GetStatusesWithUsers failed: %v", err)
	}
	if statuses[charlie.ID] != domain.ProfileFriendshipAccepted {
		t.Errorf("charlie status = %q, want accepted", statuses[charlie.ID])
	}
	if statuses[alpha.ID] != domain.ProfileFriendshipAccepted {
		t.Errorf("alpha status = %q, want accepted", statuses[alpha.ID])
	}
	if statuses[sentTarget.ID] != domain.ProfileFriendshipPendingSent {
		t.Errorf("sentTarget status = %q, want pending_sent", statuses[sentTarget.ID])
	}
	if statuses[recvSender.ID] != domain.ProfileFriendshipPendingReceived {
		t.Errorf("recvSender status = %q, want pending_received", statuses[recvSender.ID])
	}
	if s, ok := statuses[stranger.ID]; ok && s != domain.ProfileFriendshipNone {
		t.Errorf("stranger status = %q, want omitted or none", s)
	}

	// Empty targetIDs returns cleanly
	emptyStatuses, err := repo.GetStatusesWithUsers(ctx, me.ID, nil)
	if err != nil || len(emptyStatuses) != 0 {
		t.Errorf("GetStatusesWithUsers(nil) = (%+v, %v), want empty map", emptyStatuses, err)
	}

	// DeleteByID
	if err := repo.DeleteByID(ctx, pSent.ID); err != nil {
		t.Fatalf("DeleteByID failed: %v", err)
	}
	if err := repo.DeleteByID(ctx, pSent.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("DeleteByID missing err = %v, want ErrNotFound", err)
	}

	// Cascade delete when user is removed
	if err := testDB.Delete(&repository.UserModel{ID: charlie.ID}).Error; err != nil {
		t.Fatalf("delete charlie: %v", err)
	}
	if _, err := repo.GetByID(ctx, f1.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("expected friendship f1 to cascade delete when charlie was deleted, got err=%v", err)
	}
}
