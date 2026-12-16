package server_test

import (
	"net/http"
	"testing"

	"airnotes/backend/internal/domain"
	"airnotes/backend/internal/service"
	"github.com/google/uuid"
)

func TestE2E_FriendshipsFullLifecycle(t *testing.T) {
	env := newTestEnv(t)

	alice := env.registerUser(t, "f_alice", "fa@example.com", "password123", "Alice")
	bob := env.registerUser(t, "f_bob", "fb@example.com", "password123", "Bob")
	carol := env.registerUser(t, "f_carol", "fc@example.com", "password123", "Carol")

	// Self request -> 400 INVALID_INPUT
	selfResp := env.doJSON(t, http.MethodPost, "/api/friends/requests", alice.Token, map[string]any{
		"addressee_id": alice.User.ID.String(),
	})
	defer selfResp.Body.Close()
	assertErrorResponse(t, selfResp, http.StatusBadRequest, "INVALID_INPUT")

	// Missing addressee -> 404 NOT_FOUND
	missingResp := env.doJSON(t, http.MethodPost, "/api/friends/requests", alice.Token, map[string]any{
		"addressee_id": uuid.New().String(),
	})
	defer missingResp.Body.Close()
	assertErrorResponse(t, missingResp, http.StatusNotFound, "NOT_FOUND")

	// Alice -> Bob -> 201 Created
	sendResp := env.doJSON(t, http.MethodPost, "/api/friends/requests", alice.Token, map[string]any{
		"addressee_id": bob.User.ID.String(),
	})
	defer sendResp.Body.Close()
	if sendResp.StatusCode != http.StatusCreated {
		t.Fatalf("send request status = %d, want 201", sendResp.StatusCode)
	}
	reqAB := decodeJSON[service.FriendRequestDTO](t, sendResp)
	if reqAB.Status != domain.FriendshipStatusPending || reqAB.User.ID != bob.User.ID {
		t.Fatalf("unexpected FriendRequestDTO: %+v", reqAB)
	}

	// Bob -> Alice inverse request -> 409 FRIEND_REQUEST_EXISTS
	invResp := env.doJSON(t, http.MethodPost, "/api/friends/requests", bob.Token, map[string]any{
		"addressee_id": alice.User.ID.String(),
	})
	defer invResp.Body.Close()
	assertErrorResponse(t, invResp, http.StatusConflict, "FRIEND_REQUEST_EXISTS")

	// List pending requests: Alice sees outgoing, Bob sees incoming
	alicePendResp := env.doJSON(t, http.MethodGet, "/api/friends/requests", alice.Token, nil)
	defer alicePendResp.Body.Close()
	alicePend := decodeJSON[service.PendingRequestsDTO](t, alicePendResp)
	if len(alicePend.Outgoing) != 1 || len(alicePend.Incoming) != 0 {
		t.Errorf("alice pending = %+v, want 1 outgoing / 0 incoming", alicePend)
	}

	bobPendResp := env.doJSON(t, http.MethodGet, "/api/friends/requests", bob.Token, nil)
	defer bobPendResp.Body.Close()
	bobPend := decodeJSON[service.PendingRequestsDTO](t, bobPendResp)
	if len(bobPend.Incoming) != 1 || len(bobPend.Outgoing) != 0 {
		t.Errorf("bob pending = %+v, want 1 incoming / 0 outgoing", bobPend)
	}

	// Requester (Alice) attempting to accept own request -> 403 FORBIDDEN
	selfAccResp := env.doJSON(t, http.MethodPost, "/api/friends/requests/"+reqAB.ID.String()+"/accept", alice.Token, nil)
	defer selfAccResp.Body.Close()
	assertErrorResponse(t, selfAccResp, http.StatusForbidden, "FORBIDDEN")

	// Third party (Carol) attempting to reject -> 403 FORBIDDEN
	carolRejResp := env.doJSON(t, http.MethodPost, "/api/friends/requests/"+reqAB.ID.String()+"/reject", carol.Token, nil)
	defer carolRejResp.Body.Close()
	assertErrorResponse(t, carolRejResp, http.StatusForbidden, "FORBIDDEN")

	// Bob accepts -> 200 OK
	accResp := env.doJSON(t, http.MethodPost, "/api/friends/requests/"+reqAB.ID.String()+"/accept", bob.Token, nil)
	defer accResp.Body.Close()
	if accResp.StatusCode != http.StatusOK {
		t.Fatalf("accept status = %d, want 200", accResp.StatusCode)
	}
	accepted := decodeJSON[service.FriendRequestDTO](t, accResp)
	if accepted.Status != domain.FriendshipStatusAccepted || accepted.User.ID != alice.User.ID {
		t.Errorf("accepted DTO = %+v", accepted)
	}

	// Rejecting already-accepted request -> 409 CONFLICT
	rejAccResp := env.doJSON(t, http.MethodPost, "/api/friends/requests/"+reqAB.ID.String()+"/reject", bob.Token, nil)
	defer rejAccResp.Body.Close()
	assertErrorResponse(t, rejAccResp, http.StatusConflict, "CONFLICT")

	// Sending again while already friends -> 409 ALREADY_FRIENDS
	againResp := env.doJSON(t, http.MethodPost, "/api/friends/requests", alice.Token, map[string]any{
		"addressee_id": bob.User.ID.String(),
	})
	defer againResp.Body.Close()
	assertErrorResponse(t, againResp, http.StatusConflict, "ALREADY_FRIENDS")

	// GET /api/friends lists mutual friends
	friendsResp := env.doJSON(t, http.MethodGet, "/api/friends", alice.Token, nil)
	defer friendsResp.Body.Close()
	friends := decodeJSON[[]service.FriendDTO](t, friendsResp)
	if len(friends) != 1 || friends[0].ID != bob.User.ID {
		t.Errorf("alice friends = %+v, want [bob]", friends)
	}

	// DELETE /api/friends/:userId -> 204 No Content
	delResp := env.doJSON(t, http.MethodDelete, "/api/friends/"+bob.User.ID.String(), alice.Token, nil)
	defer delResp.Body.Close()
	if delResp.StatusCode != http.StatusNoContent {
		t.Fatalf("unfriend status = %d, want 204", delResp.StatusCode)
	}

	// Deleting again -> 404 NOT_FOUND
	delAgainResp := env.doJSON(t, http.MethodDelete, "/api/friends/"+bob.User.ID.String(), alice.Token, nil)
	defer delAgainResp.Body.Close()
	assertErrorResponse(t, delAgainResp, http.StatusNotFound, "NOT_FOUND")

	// Invalid UUID on delete -> 400 INVALID_INPUT
	badDelResp := env.doJSON(t, http.MethodDelete, "/api/friends/not-a-uuid", alice.Token, nil)
	defer badDelResp.Body.Close()
	assertErrorResponse(t, badDelResp, http.StatusBadRequest, "INVALID_INPUT")

	// Requester cancels outgoing request -> 204 No Content
	sendACResp := env.doJSON(t, http.MethodPost, "/api/friends/requests", alice.Token, map[string]any{
		"addressee_id": carol.User.ID.String(),
	})
	reqAC := decodeJSON[service.FriendRequestDTO](t, sendACResp)
	_ = sendACResp.Body.Close()

	cancelResp := env.doJSON(t, http.MethodPost, "/api/friends/requests/"+reqAC.ID.String()+"/reject", alice.Token, nil)
	defer cancelResp.Body.Close()
	if cancelResp.StatusCode != http.StatusNoContent {
		t.Fatalf("cancel outgoing request status = %d, want 204", cancelResp.StatusCode)
	}
}
