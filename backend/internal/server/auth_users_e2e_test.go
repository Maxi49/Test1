package server_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"airnotes/backend/internal/domain"
	"airnotes/backend/internal/service"
	"github.com/gofiber/fiber/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func TestE2E_HealthAuthAndRoutingGuards(t *testing.T) {
	env := newTestEnv(t)

	t.Run("GET /api/health returns 200 ok", func(t *testing.T) {
		resp := env.doJSON(t, http.MethodGet, "/api/health", "", nil)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d, want 200", resp.StatusCode)
		}
		body := decodeJSON[map[string]string](t, resp)
		if body["status"] != "ok" {
			t.Errorf("status field = %q, want ok", body["status"])
		}
	})

	t.Run("unknown /api/* returns 404 and wrong method on public route returns 405", func(t *testing.T) {
		resp404 := env.doJSON(t, http.MethodGet, "/api/does-not-exist", "", nil)
		defer resp404.Body.Close()
		assertErrorResponse(t, resp404, http.StatusNotFound, "HTTP_ERROR")

		resp405 := env.doJSON(t, http.MethodGet, "/api/auth/login", "", nil)
		defer resp405.Body.Close()
		assertErrorResponse(t, resp405, http.StatusMethodNotAllowed, "HTTP_ERROR")
	})

	t.Run("register, duplicate conflict, login, invalid credentials, and JWT guards", func(t *testing.T) {
		// Validation failure -> 400
		badReg := env.doJSON(t, http.MethodPost, "/api/auth/register", "", map[string]any{
			"username": "a", "email": "bad", "password": "123", "display_name": "",
		})
		defer badReg.Body.Close()
		assertErrorResponse(t, badReg, http.StatusBadRequest, "INVALID_INPUT")

		// Happy register -> 201
		alice := env.registerUser(t, "alice_e2e", "alice@e2e.com", "password123", "Alice E2E")

		// Duplicate username (case-insensitive) -> 409
		dup := env.doJSON(t, http.MethodPost, "/api/auth/register", "", map[string]any{
			"username": "ALICE_E2E", "email": "other@e2e.com", "password": "password123", "display_name": "Other",
		})
		defer dup.Body.Close()
		assertErrorResponse(t, dup, http.StatusConflict, "CONFLICT")

		// Login success -> 200
		loginResp := env.doJSON(t, http.MethodPost, "/api/auth/login", "", map[string]any{
			"identifier": "ALICE@E2E.COM", "password": "password123",
		})
		defer loginResp.Body.Close()
		if loginResp.StatusCode != http.StatusOK {
			t.Fatalf("login status = %d, want 200", loginResp.StatusCode)
		}
		loginOut := decodeJSON[service.AuthResponse](t, loginResp)
		if loginOut.User.ID != alice.User.ID || loginOut.Token == "" {
			t.Errorf("unexpected login response: %+v", loginOut)
		}

		// Login wrong password -> 401 INVALID_CREDENTIALS
		badCreds := env.doJSON(t, http.MethodPost, "/api/auth/login", "", map[string]any{
			"identifier": "alice_e2e", "password": "wrongpassword",
		})
		defer badCreds.Body.Close()
		assertErrorResponse(t, badCreds, http.StatusUnauthorized, "INVALID_CREDENTIALS")

		// Login missing fields -> 400 INVALID_INPUT
		missingLogin := env.doJSON(t, http.MethodPost, "/api/auth/login", "", map[string]any{})
		defer missingLogin.Body.Close()
		assertErrorResponse(t, missingLogin, http.StatusBadRequest, "INVALID_INPUT")

		// Protected /api/users/me rejects missing, malformed, expired, and HS384/HS512 tokens with 401
		sign := func(method jwt.SigningMethod, exp time.Time) string {
			tok, _ := jwt.NewWithClaims(method, jwt.RegisteredClaims{
				Subject:   alice.User.ID.String(),
				IssuedAt:  jwt.NewNumericDate(time.Now().Add(-time.Minute)),
				ExpiresAt: jwt.NewNumericDate(exp),
			}).SignedString([]byte(env.jwtSecret))
			return tok
		}
		for _, authHeader := range []string{
			"",
			"Bearer malformed.token",
			"Bearer " + sign(jwt.SigningMethodHS256, time.Now().Add(-time.Minute)),
			"Bearer " + sign(jwt.SigningMethodHS384, time.Now().Add(time.Hour)),
			"Bearer " + sign(jwt.SigningMethodHS512, time.Now().Add(time.Hour)),
		} {
			req := httptest.NewRequest(http.MethodGet, "/api/users/me", nil)
			if authHeader != "" {
				req.Header.Set("Authorization", authHeader)
			}
			resp, err := env.app.Test(req, fiber.TestConfig{Timeout: 5 * time.Second})
			if err != nil {
				t.Fatalf("app.Test: %v", err)
			}
			assertErrorResponse(t, resp, http.StatusUnauthorized, "UNAUTHORIZED")
			_ = resp.Body.Close()
		}
	})
}

func TestE2E_UsersProfileSearchAndProfileNotesFiltering(t *testing.T) {
	env := newTestEnv(t)

	alice := env.registerUser(t, "alice_prof", "alice@prof.com", "password123", "Alice Prof")
	bob := env.registerUser(t, "bob_prof", "bob@prof.com", "password123", "Bob Prof")
	carol := env.registerUser(t, "carol_prof", "carol@prof.com", "password123", "Carol Prof")

	// Make Alice and Bob friends
	reqResp := env.doJSON(t, http.MethodPost, "/api/friends/requests", alice.Token, map[string]any{
		"addressee_id": bob.User.ID.String(),
	})
	if reqResp.StatusCode != http.StatusCreated {
		raw, _ := io.ReadAll(reqResp.Body)
		_ = reqResp.Body.Close()
		t.Fatalf("send friend request status=%d body=%s", reqResp.StatusCode, raw)
	}
	friendReq := decodeJSON[service.FriendRequestDTO](t, reqResp)
	_ = reqResp.Body.Close()
	accResp := env.doJSON(t, http.MethodPost, "/api/friends/requests/"+friendReq.ID.String()+"/accept", bob.Token, nil)
	if accResp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(accResp.Body)
		_ = accResp.Body.Close()
		t.Fatalf("accept friend request status=%d body=%s", accResp.StatusCode, raw)
	}
	_ = accResp.Body.Close()

	// Alice creates 5 notes: PUBLIC_GLOBAL, PUBLIC_ONSITE, FRIENDS_ONLY, PRIVATE_TOTAL, PUBLIC_GLOBAL+sneaky
	createNote := func(title string, vis domain.NoteVisibility, sneaky bool) service.NoteDetailDTO {
		resp := env.doJSON(t, http.MethodPost, "/api/notes", alice.Token, map[string]any{
			"title":       title,
			"description": "Secret description of " + title,
			"latitude":    -34.603722,
			"longitude":   -58.381592,
			"visibility":  vis,
			"is_sneaky":   sneaky,
		})
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			raw, _ := io.ReadAll(resp.Body)
			t.Fatalf("createNote(%s) status=%d body=%s", title, resp.StatusCode, raw)
		}
		return decodeJSON[service.NoteDetailDTO](t, resp)
	}
	createNote("Global Note", domain.VisibilityPublicGlobal, false)
	onsite := createNote("Onsite Note", domain.VisibilityPublicOnsite, false)
	createNote("Friends Note", domain.VisibilityFriendsOnly, false)
	createNote("Private Note", domain.VisibilityPrivateTotal, false)
	createNote("Sneaky Note", domain.VisibilityPublicGlobal, true)

	// GET /api/users/me -> notes_count=5, friends_count=1, is_self=true
	meResp := env.doJSON(t, http.MethodGet, "/api/users/me", alice.Token, nil)
	defer meResp.Body.Close()
	if meResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/users/me status=%d", meResp.StatusCode)
	}
	me := decodeJSON[service.UserProfileDTO](t, meResp)
	if !me.IsSelf || me.NotesCount != 5 || me.FriendsCount != 1 || me.FriendshipStatus != domain.ProfileFriendshipNone {
		t.Errorf("unexpected /users/me: %+v", me)
	}

	// PUT /api/users/me updates display_name and bio
	updResp := env.doJSON(t, http.MethodPut, "/api/users/me", alice.Token, map[string]any{
		"display_name": "Alice Renamed",
		"bio":          "Updated bio",
	})
	defer updResp.Body.Close()
	if updResp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /api/users/me status=%d", updResp.StatusCode)
	}
	upd := decodeJSON[service.UserProfileDTO](t, updResp)
	if upd.DisplayName != "Alice Renamed" || upd.Bio != "Updated bio" {
		t.Errorf("unexpected updated profile: %+v", upd)
	}

	// GET /api/users/search?q=prof excludes self and returns friendship_status
	searchResp := env.doJSON(t, http.MethodGet, "/api/users/search?q=prof", alice.Token, nil)
	defer searchResp.Body.Close()
	if searchResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/users/search status=%d", searchResp.StatusCode)
	}
	results := decodeJSON[[]service.UserSearchResultDTO](t, searchResp)
	if len(results) != 2 {
		t.Fatalf("search len=%d, want 2 (bob & carol)", len(results))
	}
	if results[0].Username != "bob_prof" || results[0].FriendshipStatus != domain.ProfileFriendshipAccepted {
		t.Errorf("results[0] = %+v, want bob accepted", results[0])
	}
	if results[1].Username != "carol_prof" || results[1].FriendshipStatus != domain.ProfileFriendshipNone {
		t.Errorf("results[1] = %+v, want carol none", results[1])
	}

	// Friend viewing Alice's profile sees 3 notes (global, onsite, friends); stranger sees 2 (global, onsite)
	bobViewResp := env.doJSON(t, http.MethodGet, "/api/users/"+alice.User.ID.String(), bob.Token, nil)
	defer bobViewResp.Body.Close()
	bobView := decodeJSON[service.UserProfileDTO](t, bobViewResp)
	if bobView.NotesCount != 3 || bobView.FriendshipStatus != domain.ProfileFriendshipAccepted {
		t.Errorf("bob view of alice = %+v, want notes_count=3 accepted", bobView)
	}

	carolViewResp := env.doJSON(t, http.MethodGet, "/api/users/"+alice.User.ID.String(), carol.Token, nil)
	defer carolViewResp.Body.Close()
	carolView := decodeJSON[service.UserProfileDTO](t, carolViewResp)
	if carolView.NotesCount != 2 || carolView.FriendshipStatus != domain.ProfileFriendshipNone {
		t.Errorf("carol view of alice = %+v, want notes_count=2 none", carolView)
	}

	// GET /api/users/:id/notes for Carol (no location -> onsite is LOCKED and raw JSON must NOT leak title/description/images/audio/updated_at)
	notesResp := env.doJSON(t, http.MethodGet, "/api/users/"+alice.User.ID.String()+"/notes", carol.Token, nil)
	defer notesResp.Body.Close()
	if notesResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/users/:id/notes status=%d", notesResp.StatusCode)
	}
	rawBytes, _ := io.ReadAll(notesResp.Body)
	var rawPins []map[string]any
	if err := json.Unmarshal(rawBytes, &rawPins); err != nil {
		t.Fatalf("unmarshal raw pins: %v", err)
	}
	if len(rawPins) != 2 {
		t.Fatalf("carol profile notes len=%d, want 2", len(rawPins))
	}
	for _, p := range rawPins {
		if p["id"] == onsite.ID.String() {
			if p["is_unlocked"] != false {
				t.Errorf("expected onsite pin is_unlocked=false, got %v", p["is_unlocked"])
			}
			for _, forbiddenKey := range []string{"title", "description", "images", "audio", "updated_at"} {
				if _, exists := p[forbiddenKey]; exists {
					t.Errorf("LOCKED profile pin leaked JSON key %q: %v", forbiddenKey, p)
				}
			}
		}
	}

	// Partial lat/lng query params -> 400; invalid UUID -> 400; nonexistent user -> 404
	partialResp := env.doJSON(t, http.MethodGet, "/api/users/"+alice.User.ID.String()+"/notes?lat=-34.6", carol.Token, nil)
	defer partialResp.Body.Close()
	assertErrorResponse(t, partialResp, http.StatusBadRequest, "INVALID_INPUT")

	badUUIDResp := env.doJSON(t, http.MethodGet, "/api/users/not-a-uuid", carol.Token, nil)
	defer badUUIDResp.Body.Close()
	assertErrorResponse(t, badUUIDResp, http.StatusBadRequest, "INVALID_INPUT")

	missingResp := env.doJSON(t, http.MethodGet, "/api/users/"+uuid.New().String(), carol.Token, nil)
	defer missingResp.Body.Close()
	assertErrorResponse(t, missingResp, http.StatusNotFound, "NOT_FOUND")
}
