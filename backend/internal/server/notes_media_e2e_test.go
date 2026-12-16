package server_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"airnotes/backend/internal/domain"
	"airnotes/backend/internal/service"
	"github.com/google/uuid"
)

func countFilesInDir(t *testing.T, root string) int {
	t.Helper()
	count := 0
	err := filepath.WalkDir(root, func(_ string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			count++
		}
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("WalkDir(%s): %v", root, err)
	}
	return count
}

func TestE2E_NoteCreateValidationMultipartAndMediaAuthorization(t *testing.T) {
	env := newTestEnv(t)

	owner := env.registerUser(t, "nm_owner", "nmo@example.com", "password123", "Owner")
	viewer := env.registerUser(t, "nm_viewer", "nmv@example.com", "password123", "Viewer")

	inAppPNG := makePNG(255, 0, 0)
	gal1PNG := makePNG(0, 255, 0)
	gal2PNG := makePNG(0, 0, 255)
	wavAudio := makeWAV(0.25)

	t.Run("validation rejects missing title/description and omitted latitude/longitude (while accepting explicit 0,0)", func(t *testing.T) {
		badPayloads := []map[string]any{
			{"title": "", "description": "desc", "latitude": 1.0, "longitude": 1.0, "visibility": "PUBLIC_GLOBAL"},
			{"title": "title", "description": "   ", "latitude": 1.0, "longitude": 1.0, "visibility": "PUBLIC_GLOBAL"},
			{"title": "title", "description": "desc", "longitude": 1.0, "visibility": "PUBLIC_GLOBAL"}, // omitted latitude
			{"title": "title", "description": "desc", "latitude": 1.0, "visibility": "PUBLIC_GLOBAL"},  // omitted longitude
			{"title": "title", "description": "desc", "latitude": 1.0, "longitude": 1.0, "visibility": "INVALID"},
		}
		for i, body := range badPayloads {
			resp := env.doJSON(t, http.MethodPost, "/api/notes", owner.Token, body)
			assertErrorResponse(t, resp, http.StatusBadRequest, "INVALID_INPUT")
			_ = resp.Body.Close()
			_ = i
		}

		// Explicit 0, 0 coordinates MUST be accepted
		zeroResp := env.doJSON(t, http.MethodPost, "/api/notes", owner.Token, map[string]any{
			"title":       "Null Island",
			"description": "Explicit zero coordinates",
			"latitude":    0,
			"longitude":   0,
			"visibility":  "PUBLIC_GLOBAL",
		})
		defer zeroResp.Body.Close()
		if zeroResp.StatusCode != http.StatusCreated {
			raw, _ := io.ReadAll(zeroResp.Body)
			t.Fatalf("explicit (0,0) status=%d body=%s", zeroResp.StatusCode, raw)
		}

		// Providing >1 file under in_app_image -> 400 INVALID_INPUT
		dupInAppResp := env.doMultipart(t, http.MethodPost, "/api/notes", owner.Token, map[string][]string{
			"title":       {"Too Many InApp"},
			"description": {"desc"},
			"latitude":    {"-34.6"},
			"longitude":   {"-58.4"},
			"visibility":  {"PUBLIC_GLOBAL"},
		}, []multipartFile{
			{FieldName: "in_app_image", FileName: "a.png", Data: inAppPNG},
			{FieldName: "in_app_image", FileName: "b.png", Data: gal1PNG},
		})
		defer dupInAppResp.Body.Close()
		assertErrorResponse(t, dupInAppResp, http.StatusBadRequest, "INVALID_INPUT")

		// Multipart validation: omitted lat/lng, non-boolean is_sneaky, non-int/OOB primary_image_index -> 400 INVALID_INPUT
		badMultipartFields := []map[string][]string{
			{"title": {"T"}, "description": {"D"}, "longitude": {"1.0"}, "visibility": {"PUBLIC_GLOBAL"}},
			{"title": {"T"}, "description": {"D"}, "latitude": {"1.0"}, "visibility": {"PUBLIC_GLOBAL"}},
			{"title": {"T"}, "description": {"D"}, "latitude": {"1.0"}, "longitude": {"1.0"}, "visibility": {"PUBLIC_GLOBAL"}, "is_sneaky": {"maybe"}},
			{"title": {"T"}, "description": {"D"}, "latitude": {"1.0"}, "longitude": {"1.0"}, "visibility": {"PUBLIC_GLOBAL"}, "primary_image_index": {"abc"}},
			{"title": {"T"}, "description": {"D"}, "latitude": {"1.0"}, "longitude": {"1.0"}, "visibility": {"PUBLIC_GLOBAL"}, "primary_image_index": {"5"}},
		}
		for _, fields := range badMultipartFields {
			r := env.doMultipart(t, http.MethodPost, "/api/notes", owner.Token, fields, nil)
			assertErrorResponse(t, r, http.StatusBadRequest, "INVALID_INPUT")
			_ = r.Body.Close()
		}

		// Multipart invalid media: non-image file and corrupt audio -> 400 INVALID_MEDIA
		badImgResp := env.doMultipart(t, http.MethodPost, "/api/notes", owner.Token, map[string][]string{
			"title": {"Bad Img"}, "description": {"desc"}, "latitude": {"1"}, "longitude": {"1"}, "visibility": {"PUBLIC_GLOBAL"},
		}, []multipartFile{{FieldName: "gallery_images", FileName: "evil.txt", Data: []byte("not an image")}})
		assertErrorResponse(t, badImgResp, http.StatusBadRequest, "INVALID_MEDIA")
		_ = badImgResp.Body.Close()

		badAudResp := env.doMultipart(t, http.MethodPost, "/api/notes", owner.Token, map[string][]string{
			"title": {"Bad Audio"}, "description": {"desc"}, "latitude": {"1"}, "longitude": {"1"}, "visibility": {"PUBLIC_GLOBAL"},
		}, []multipartFile{{FieldName: "audio", FileName: "corrupt.wav", Data: []byte("corrupt audio data")}})
		assertErrorResponse(t, badAudResp, http.StatusBadRequest, "INVALID_MEDIA")
		_ = badAudResp.Body.Close()

		// Multipart explicit primary_image_index overrides in_app default to select gallery photo
		overrideResp := env.doMultipart(t, http.MethodPost, "/api/notes", owner.Token, map[string][]string{
			"title":               {"Primary Override"},
			"description":         {"Gallery selected as primary"},
			"latitude":            {"1.0"},
			"longitude":           {"1.0"},
			"visibility":          {"PUBLIC_GLOBAL"},
			"primary_image_index": {"1"},
		}, []multipartFile{
			{FieldName: "in_app_image", FileName: "cam.png", Data: inAppPNG},
			{FieldName: "gallery_images", FileName: "gal.png", Data: gal1PNG},
		})
		defer overrideResp.Body.Close()
		if overrideResp.StatusCode != http.StatusCreated {
			raw, _ := io.ReadAll(overrideResp.Body)
			t.Fatalf("primary override create status=%d body=%s", overrideResp.StatusCode, raw)
		}
		overrideNote := decodeJSON[service.NoteDetailDTO](t, overrideResp)
		if len(overrideNote.Images) != 2 || overrideNote.Images[0].IsPrimary || !overrideNote.Images[1].IsPrimary {
			t.Errorf("expected gallery image at index 1 to be primary, got %+v", overrideNote.Images)
		}
	})

	t.Run("multipart create with in_app + gallery + WAV audio normalizes to audio/mp4 and enforces media authorization", func(t *testing.T) {
		resp := env.doMultipart(t, http.MethodPost, "/api/notes", owner.Token, map[string][]string{
			"title":       {"Cafe Corner"},
			"description": {"Rainy morning audio & photos"},
			"latitude":    {"-34.603722"},
			"longitude":   {"-58.381592"},
			"visibility":  {"PUBLIC_ONSITE"},
			"is_sneaky":   {"false"},
		}, []multipartFile{
			{FieldName: "in_app_image", FileName: "camera.png", Data: inAppPNG},
			{FieldName: "gallery_images", FileName: "g1.png", Data: gal1PNG},
			{FieldName: "gallery_images", FileName: "g2.png", Data: gal2PNG},
			{FieldName: "audio", FileName: "memo.wav", Data: wavAudio},
		})
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			raw, _ := io.ReadAll(resp.Body)
			t.Fatalf("multipart create status=%d body=%s", resp.StatusCode, raw)
		}
		note := decodeJSON[service.NoteDetailDTO](t, resp)
		if len(note.Images) != 3 {
			t.Fatalf("len(Images) = %d, want 3", len(note.Images))
		}
		// in_app_image at index 0 is primary by default
		if note.Images[0].Origin != domain.ImageOriginInApp || !note.Images[0].IsPrimary || note.Images[1].IsPrimary || note.Images[2].IsPrimary {
			t.Errorf("unexpected image origins/primary flags: %+v", note.Images)
		}
		if note.Audio == nil || note.Audio.MimeType != "audio/mp4" {
			t.Fatalf("expected normalized audio/mp4, got %+v", note.Audio)
		}

		imgURL := note.Images[0].URL
		audioURL := note.Audio.URL

		// Unauthenticated request to image & audio -> 401 UNAUTHORIZED
		unauthImg := env.doJSON(t, http.MethodGet, imgURL, "", nil)
		assertErrorResponse(t, unauthImg, http.StatusUnauthorized, "UNAUTHORIZED")
		_ = unauthImg.Body.Close()

		unauthAud := env.doJSON(t, http.MethodGet, audioURL, "", nil)
		assertErrorResponse(t, unauthAud, http.StatusUnauthorized, "UNAUTHORIZED")
		_ = unauthAud.Body.Close()

		// Out-of-range viewer -> 403 NOTE_LOCKED (JSON error, zero raw media bytes)
		lockedImg := env.doJSON(t, http.MethodGet, imgURL+"?lat=40.71&lng=-74.00", viewer.Token, nil)
		assertErrorResponse(t, lockedImg, http.StatusForbidden, "NOTE_LOCKED")
		_ = lockedImg.Body.Close()

		lockedAud := env.doJSON(t, http.MethodGet, audioURL+"?lat=40.71&lng=-74.00", viewer.Token, nil)
		assertErrorResponse(t, lockedAud, http.StatusForbidden, "NOTE_LOCKED")
		_ = lockedAud.Body.Close()

		// Partial lat/lng -> 400 INVALID_INPUT
		partialImg := env.doJSON(t, http.MethodGet, imgURL+"?lat=-34.6", viewer.Token, nil)
		assertErrorResponse(t, partialImg, http.StatusBadRequest, "INVALID_INPUT")
		_ = partialImg.Body.Close()

		// Owner fetches image & audio remotely (no coords) -> 200 OK with exact bytes & Content-Type
		ownerImgResp := env.doJSON(t, http.MethodGet, imgURL, owner.Token, nil)
		defer ownerImgResp.Body.Close()
		if ownerImgResp.StatusCode != http.StatusOK || ownerImgResp.Header.Get("Content-Type") != "image/png" {
			t.Fatalf("owner image status=%d ct=%q", ownerImgResp.StatusCode, ownerImgResp.Header.Get("Content-Type"))
		}
		gotImgBytes, _ := io.ReadAll(ownerImgResp.Body)
		if !bytes.Equal(gotImgBytes, inAppPNG) {
			t.Errorf("owner received mismatched image bytes")
		}

		ownerAudResp := env.doJSON(t, http.MethodGet, audioURL, owner.Token, nil)
		defer ownerAudResp.Body.Close()
		if ownerAudResp.StatusCode != http.StatusOK || ownerAudResp.Header.Get("Content-Type") != "audio/mp4" {
			t.Fatalf("owner audio status=%d ct=%q", ownerAudResp.StatusCode, ownerAudResp.Header.Get("Content-Type"))
		}
		gotAudBytes, _ := io.ReadAll(ownerAudResp.Body)
		if len(gotAudBytes) < 16 || !bytes.Equal(gotAudBytes[4:8], []byte("ftyp")) {
			t.Errorf("expected valid MP4/M4A ftyp header in streamed audio")
		}

		// Viewer within proximity fetches image -> 200 OK AND persists unlock
		nearImgResp := env.doJSON(t, http.MethodGet, imgURL+"?lat=-34.603722&lng=-58.381592", viewer.Token, nil)
		defer nearImgResp.Body.Close()
		if nearImgResp.StatusCode != http.StatusOK {
			t.Fatalf("near viewer image status=%d, want 200", nearImgResp.StatusCode)
		}

		// Viewer walks away -> audio is STILL accessible without coords due to persistent unlock!
		farAudResp := env.doJSON(t, http.MethodGet, audioURL, viewer.Token, nil)
		defer farAudResp.Body.Close()
		if farAudResp.StatusCode != http.StatusOK {
			t.Fatalf("far viewer audio after unlock status=%d, want 200", farAudResp.StatusCode)
		}

		// Owner switches previously unlocked onsite note to PRIVATE_TOTAL -> viewer IMMEDIATELY gets 404 on detail, image, and audio!
		privSwitchResp := env.doJSON(t, http.MethodPut, "/api/notes/"+note.ID.String(), owner.Token, map[string]any{
			"title":       "Now Private",
			"description": "Revoked immediately",
			"visibility":  "PRIVATE_TOTAL",
		})
		if privSwitchResp.StatusCode != http.StatusOK {
			raw, _ := io.ReadAll(privSwitchResp.Body)
			_ = privSwitchResp.Body.Close()
			t.Fatalf("switch to PRIVATE_TOTAL status=%d body=%s", privSwitchResp.StatusCode, raw)
		}
		_ = privSwitchResp.Body.Close()

		revokedDetail := env.doJSON(t, http.MethodGet, "/api/notes/"+note.ID.String()+"?lat=-34.603722&lng=-58.381592", viewer.Token, nil)
		assertErrorResponse(t, revokedDetail, http.StatusNotFound, "NOT_FOUND")
		_ = revokedDetail.Body.Close()

		revokedImg := env.doJSON(t, http.MethodGet, imgURL+"?lat=-34.603722&lng=-58.381592", viewer.Token, nil)
		assertErrorResponse(t, revokedImg, http.StatusNotFound, "NOT_FOUND")
		_ = revokedImg.Body.Close()

		revokedAud := env.doJSON(t, http.MethodGet, audioURL+"?lat=-34.603722&lng=-58.381592", viewer.Token, nil)
		assertErrorResponse(t, revokedAud, http.StatusNotFound, "NOT_FOUND")
		_ = revokedAud.Body.Close()

		// Media error paths: missing imageId -> 404, invalid UUID -> 400, note without audio -> 404
		missingImg := env.doJSON(t, http.MethodGet, "/api/notes/"+note.ID.String()+"/images/"+uuid.New().String(), owner.Token, nil)
		assertErrorResponse(t, missingImg, http.StatusNotFound, "NOT_FOUND")
		_ = missingImg.Body.Close()

		badUUIDImg := env.doJSON(t, http.MethodGet, "/api/notes/"+note.ID.String()+"/images/not-a-uuid", owner.Token, nil)
		assertErrorResponse(t, badUUIDImg, http.StatusBadRequest, "INVALID_INPUT")
		_ = badUUIDImg.Body.Close()

		noAudioResp := env.doJSON(t, http.MethodPost, "/api/notes", owner.Token, map[string]any{
			"title": "Text Only", "description": "No audio", "latitude": 0, "longitude": 0, "visibility": "PUBLIC_GLOBAL",
		})
		if noAudioResp.StatusCode != http.StatusCreated {
			t.Fatalf("create text-only note status=%d", noAudioResp.StatusCode)
		}
		noAudioNote := decodeJSON[service.NoteDetailDTO](t, noAudioResp)
		_ = noAudioResp.Body.Close()

		missingAud := env.doJSON(t, http.MethodGet, "/api/notes/"+noAudioNote.ID.String()+"/audio", owner.Token, nil)
		assertErrorResponse(t, missingAud, http.StatusNotFound, "NOT_FOUND")
		_ = missingAud.Body.Close()
	})
}

func TestE2E_SneakyLifecycleViewportSeparationAndImmediateRevocation(t *testing.T) {
	env := newTestEnv(t)

	owner := env.registerUser(t, "sl_owner", "slo@example.com", "password123", "Owner")
	friend := env.registerUser(t, "sl_friend", "slf@example.com", "password123", "Friend")

	// Become friends
	reqResp := env.doJSON(t, http.MethodPost, "/api/friends/requests", owner.Token, map[string]any{
		"addressee_id": friend.User.ID.String(),
	})
	if reqResp.StatusCode != http.StatusCreated {
		raw, _ := io.ReadAll(reqResp.Body)
		_ = reqResp.Body.Close()
		t.Fatalf("send friend request status=%d body=%s", reqResp.StatusCode, raw)
	}
	fr := decodeJSON[service.FriendRequestDTO](t, reqResp)
	_ = reqResp.Body.Close()
	accResp := env.doJSON(t, http.MethodPost, "/api/friends/requests/"+fr.ID.String()+"/accept", friend.Token, nil)
	if accResp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(accResp.Body)
		_ = accResp.Body.Close()
		t.Fatalf("accept friend request status=%d body=%s", accResp.StatusCode, raw)
	}
	_ = accResp.Body.Close()

	// Create a sneaky FRIENDS_ONLY note at (-34.603722, -58.381592) with an image
	createResp := env.doMultipart(t, http.MethodPost, "/api/notes", owner.Token, map[string][]string{
		"title":       {"Secret Plaza"},
		"description": {"Only friends who walk by"},
		"latitude":    {"-34.603722"},
		"longitude":   {"-58.381592"},
		"visibility":  {"FRIENDS_ONLY"},
		"is_sneaky":   {"true"},
	}, []multipartFile{
		{FieldName: "in_app_image", FileName: "s.png", Data: makePNG(10, 20, 30)},
	})
	if createResp.StatusCode != http.StatusCreated {
		raw, _ := io.ReadAll(createResp.Body)
		_ = createResp.Body.Close()
		t.Fatalf("create sneaky note status=%d body=%s", createResp.StatusCode, raw)
	}
	note := decodeJSON[service.NoteDetailDTO](t, createResp)
	_ = createResp.Body.Close()

	// Also create a sneaky PUBLIC_GLOBAL note at the same location to verify discovered PUBLIC_GLOBAL sneaky is unlocked on map after walk-away
	globalSneakyResp := env.doJSON(t, http.MethodPost, "/api/notes", owner.Token, map[string]any{
		"title":       "Hidden Global",
		"description": "Readable remotely once discovered",
		"latitude":    -34.603722,
		"longitude":   -58.381592,
		"visibility":  "PUBLIC_GLOBAL",
		"is_sneaky":   true,
	})
	if globalSneakyResp.StatusCode != http.StatusCreated {
		raw, _ := io.ReadAll(globalSneakyResp.Body)
		_ = globalSneakyResp.Body.Close()
		t.Fatalf("create global sneaky note status=%d body=%s", globalSneakyResp.StatusCode, raw)
	}
	globalSneaky := decodeJSON[service.NoteDetailDTO](t, globalSneakyResp)
	_ = globalSneakyResp.Body.Close()

	mapURL := func(minLat, maxLat, minLng, maxLng, uLat, uLng float64) string {
		return fmt.Sprintf("/api/notes/map?min_lat=%v&max_lat=%v&min_lng=%v&max_lng=%v&user_lat=%v&user_lng=%v",
			minLat, maxLat, minLng, maxLng, uLat, uLng)
	}

	// Missing, inverted, or non-numeric map query params -> 400 INVALID_INPUT
	for _, badURL := range []string{
		"/api/notes/map?min_lat=-35&max_lat=-34",
		mapURL(-34.0, -35.0, -58.5, -58.2, 0, 0),
		"/api/notes/map?min_lat=abc&max_lat=-34&min_lng=-59&max_lng=-58&user_lat=0&user_lng=0",
	} {
		badMapResp := env.doJSON(t, http.MethodGet, badURL, friend.Token, nil)
		assertErrorResponse(t, badMapResp, http.StatusBadRequest, "INVALID_INPUT")
		_ = badMapResp.Body.Close()
	}

	// 1. Out of range: absent from map, absent from profile, GET /api/notes/:id -> 404 NOT_FOUND
	farMapResp := env.doJSON(t, http.MethodGet, mapURL(-34.7, -34.5, -58.5, -58.2, 40.71, -74.00), friend.Token, nil)
	farPins := decodeJSON[[]service.NotePinDTO](t, farMapResp)
	_ = farMapResp.Body.Close()
	if len(farPins) != 0 {
		t.Fatalf("expected 0 pins for undiscovered sneaky note, got %d", len(farPins))
	}

	farGetResp := env.doJSON(t, http.MethodGet, "/api/notes/"+note.ID.String()+"?lat=40.71&lng=-74.00", friend.Token, nil)
	assertErrorResponse(t, farGetResp, http.StatusNotFound, "NOT_FOUND")
	_ = farGetResp.Body.Close()

	// 2. Physical GPS enters proximity while viewport is panned elsewhere (Tokyo):
	//    UserLocation MUST still trigger sneaky discovery!
	discoverResp := env.doJSON(t, http.MethodGet, mapURL(35.0, 36.0, 139.0, 140.0, -34.603722, -58.381592), friend.Token, nil)
	if discoverResp.StatusCode != http.StatusOK {
		t.Fatalf("discover map status=%d", discoverResp.StatusCode)
	}
	_ = discoverResp.Body.Close()

	// 3. Friend walks away WITHOUT opening note -> both discovered sneaky pins STILL appear on Buenos Aires map:
	//    FRIENDS_ONLY pin is LOCKED (zero content keys leaked!), PUBLIC_GLOBAL pin is UNLOCKED!
	afterWalkMapResp := env.doJSON(t, http.MethodGet, mapURL(-34.7, -34.5, -58.5, -58.2, 40.71, -74.00), friend.Token, nil)
	rawAfterWalk, _ := io.ReadAll(afterWalkMapResp.Body)
	_ = afterWalkMapResp.Body.Close()
	var rawPins []map[string]any
	if err := json.Unmarshal(rawAfterWalk, &rawPins); err != nil {
		t.Fatalf("unmarshal map pins: %v", err)
	}
	if len(rawPins) != 2 {
		t.Fatalf("expected 2 discovered sneaky pins on map, got %s", string(rawAfterWalk))
	}
	var seenFriendsPin, seenGlobalPin bool
	for _, p := range rawPins {
		switch p["id"] {
		case note.ID.String():
			seenFriendsPin = true
			if p["is_unlocked"] != false {
				t.Errorf("expected FRIENDS_ONLY pin is_unlocked=false before opening note")
			}
			for _, forbiddenKey := range []string{"title", "description", "images", "audio", "updated_at"} {
				if _, exists := p[forbiddenKey]; exists {
					t.Errorf("LOCKED map pin leaked JSON key %q: %s", forbiddenKey, string(rawAfterWalk))
				}
			}
		case globalSneaky.ID.String():
			seenGlobalPin = true
			if p["is_unlocked"] != true || p["title"] != "Hidden Global" {
				t.Errorf("expected discovered PUBLIC_GLOBAL sneaky pin unlocked with title, got %v", p)
			}
		}
	}
	if !seenFriendsPin || !seenGlobalPin {
		t.Fatalf("missing expected pins in map response: %s", string(rawAfterWalk))
	}

	// Still hidden on owner's profile even after discovery!
	profNotesResp := env.doJSON(t, http.MethodGet, "/api/users/"+owner.User.ID.String()+"/notes?lat=-34.603722&lng=-58.381592", friend.Token, nil)
	profPins := decodeJSON[[]service.NotePinDTO](t, profNotesResp)
	_ = profNotesResp.Body.Close()
	if len(profPins) != 0 {
		t.Errorf("discovered sneaky note MUST remain hidden on author profile, got %d pins", len(profPins))
	}

	// Opening from afar now returns 403 NOTE_LOCKED (pin is discovered, content not yet unlocked)
	lockedDetailResp := env.doJSON(t, http.MethodGet, "/api/notes/"+note.ID.String()+"?lat=40.71&lng=-74.00", friend.Token, nil)
	assertErrorResponse(t, lockedDetailResp, http.StatusForbidden, "NOTE_LOCKED")
	_ = lockedDetailResp.Body.Close()

	// 4. Friend enters proximity and opens GET /api/notes/:id -> 200 OK & persists unlock
	unlockResp := env.doJSON(t, http.MethodGet, "/api/notes/"+note.ID.String()+"?lat=-34.603722&lng=-58.381592", friend.Token, nil)
	if unlockResp.StatusCode != http.StatusOK {
		t.Fatalf("near GET /api/notes/:id status=%d, want 200", unlockResp.StatusCode)
	}
	unlockedDetail := decodeJSON[service.NoteDetailDTO](t, unlockResp)
	_ = unlockResp.Body.Close()
	if unlockedDetail.Title != "Secret Plaza" {
		t.Errorf("title = %q, want Secret Plaza", unlockedDetail.Title)
	}

	// 5. Friend walks away -> GET /api/notes/:id (without lat/lng) AND image endpoint STILL return 200 OK!
	reopenResp := env.doJSON(t, http.MethodGet, "/api/notes/"+note.ID.String(), friend.Token, nil)
	if reopenResp.StatusCode != http.StatusOK {
		t.Fatalf("reopen without coords after unlock status=%d, want 200", reopenResp.StatusCode)
	}
	_ = reopenResp.Body.Close()

	reopenImgResp := env.doJSON(t, http.MethodGet, note.Images[0].URL, friend.Token, nil)
	if reopenImgResp.StatusCode != http.StatusOK {
		t.Fatalf("reopen image after unlock status=%d, want 200", reopenImgResp.StatusCode)
	}
	_ = reopenImgResp.Body.Close()

	// 6. Immediate revocation via unfriend -> 404 immediately on detail AND image!
	unfriendResp := env.doJSON(t, http.MethodDelete, "/api/friends/"+friend.User.ID.String(), owner.Token, nil)
	if unfriendResp.StatusCode != http.StatusNoContent {
		t.Fatalf("unfriend status=%d, want 204", unfriendResp.StatusCode)
	}
	_ = unfriendResp.Body.Close()

	revokedDetailResp := env.doJSON(t, http.MethodGet, "/api/notes/"+note.ID.String()+"?lat=-34.603722&lng=-58.381592", friend.Token, nil)
	assertErrorResponse(t, revokedDetailResp, http.StatusNotFound, "NOT_FOUND")
	_ = revokedDetailResp.Body.Close()

	revokedImgResp := env.doJSON(t, http.MethodGet, note.Images[0].URL+"?lat=-34.603722&lng=-58.381592", friend.Token, nil)
	assertErrorResponse(t, revokedImgResp, http.StatusNotFound, "NOT_FOUND")
	_ = revokedImgResp.Body.Close()

	// Also immediately gone from map (only globalSneaky remains, FRIENDS_ONLY note is gone)
	afterUnfriendMap := env.doJSON(t, http.MethodGet, mapURL(-34.7, -34.5, -58.5, -58.2, -34.603722, -58.381592), friend.Token, nil)
	afterUnfriendPins := decodeJSON[[]service.NotePinDTO](t, afterUnfriendMap)
	_ = afterUnfriendMap.Body.Close()
	for _, p := range afterUnfriendPins {
		if p.ID == note.ID {
			t.Errorf("unfriended user still saw FRIENDS_ONLY note on map!")
		}
	}
}

func TestE2E_RemoteEditCoordinateImmutabilityPrimarySwitchAndRemoteDelete(t *testing.T) {
	env := newTestEnv(t)

	owner := env.registerUser(t, "ed_owner", "edo@example.com", "password123", "Owner")
	other := env.registerUser(t, "ed_other", "ed2@example.com", "password123", "Other")

	createResp := env.doMultipart(t, http.MethodPost, "/api/notes", owner.Token, map[string][]string{
		"title":       {"Original Title"},
		"description": {"Original Description"},
		"latitude":    {"-34.603722"},
		"longitude":   {"-58.381592"},
		"visibility":  {"PUBLIC_ONSITE"},
		"is_sneaky":   {"true"},
	}, []multipartFile{
		{FieldName: "gallery_images", FileName: "g1.png", Data: makePNG(1, 2, 3)},
		{FieldName: "gallery_images", FileName: "g2.png", Data: makePNG(4, 5, 6)},
		{FieldName: "audio", FileName: "a.wav", Data: makeWAV(0.2)},
	})
	if createResp.StatusCode != http.StatusCreated {
		raw, _ := io.ReadAll(createResp.Body)
		_ = createResp.Body.Close()
		t.Fatalf("create note status=%d body=%s", createResp.StatusCode, raw)
	}
	note := decodeJSON[service.NoteDetailDTO](t, createResp)
	_ = createResp.Body.Close()

	// Gallery-only multi-upload defaults primary to first gallery photo
	if len(note.Images) != 2 || !note.Images[0].IsPrimary || note.Images[1].IsPrimary {
		t.Fatalf("expected gallery[0] to be primary, got %+v", note.Images)
	}
	if countFilesInDir(t, env.mediaDir) != 3 {
		t.Fatalf("expected 3 media files on disk (2 images + 1 audio), got %d", countFilesInDir(t, env.mediaDir))
	}

	// Coordinate immutability: JSON with same coordinates OR 0 -> 400 IMMUTABLE_COORDINATES
	for _, coordBody := range []map[string]any{
		{"title": "T", "description": "D", "visibility": "PUBLIC_GLOBAL", "latitude": -34.603722},
		{"title": "T", "description": "D", "visibility": "PUBLIC_GLOBAL", "longitude": 0},
		{"title": "T", "description": "D", "visibility": "PUBLIC_GLOBAL", "latitude": 10.0, "longitude": 20.0},
	} {
		immResp := env.doJSON(t, http.MethodPut, "/api/notes/"+note.ID.String(), owner.Token, coordBody)
		assertErrorResponse(t, immResp, http.StatusBadRequest, "IMMUTABLE_COORDINATES")
		_ = immResp.Body.Close()
	}

	// Coordinate immutability in multipart (latitude OR longitude=0) -> 400 IMMUTABLE_COORDINATES
	for _, fields := range []map[string][]string{
		{"title": {"T"}, "description": {"D"}, "visibility": {"PUBLIC_GLOBAL"}, "latitude": {"-34.603722"}},
		{"title": {"T"}, "description": {"D"}, "visibility": {"PUBLIC_GLOBAL"}, "longitude": {"0"}},
	} {
		immMpResp := env.doMultipart(t, http.MethodPut, "/api/notes/"+note.ID.String(), owner.Token, fields, nil)
		assertErrorResponse(t, immMpResp, http.StatusBadRequest, "IMMUTABLE_COORDINATES")
		_ = immMpResp.Body.Close()
	}

	// Non-owner edit / primary-image / delete -> 403 FORBIDDEN
	nonOwnerPut := env.doJSON(t, http.MethodPut, "/api/notes/"+note.ID.String(), other.Token, map[string]any{
		"title": "Hack", "description": "Hack", "visibility": "PUBLIC_GLOBAL",
	})
	assertErrorResponse(t, nonOwnerPut, http.StatusForbidden, "FORBIDDEN")
	_ = nonOwnerPut.Body.Close()

	nonOwnerPatch := env.doJSON(t, http.MethodPatch, "/api/notes/"+note.ID.String()+"/primary-image", other.Token, map[string]any{
		"image_id": note.Images[1].ID.String(),
	})
	assertErrorResponse(t, nonOwnerPatch, http.StatusForbidden, "FORBIDDEN")
	_ = nonOwnerPatch.Body.Close()

	nonOwnerDel := env.doJSON(t, http.MethodDelete, "/api/notes/"+note.ID.String(), other.Token, nil)
	assertErrorResponse(t, nonOwnerDel, http.StatusForbidden, "FORBIDDEN")
	_ = nonOwnerDel.Body.Close()

	// Owner switches primary image via PATCH /api/notes/:id/primary-image
	patchResp := env.doJSON(t, http.MethodPatch, "/api/notes/"+note.ID.String()+"/primary-image", owner.Token, map[string]any{
		"image_id": note.Images[1].ID.String(),
	})
	if patchResp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(patchResp.Body)
		t.Fatalf("PATCH primary-image status=%d body=%s", patchResp.StatusCode, raw)
	}
	patched := decodeJSON[service.NoteDetailDTO](t, patchResp)
	_ = patchResp.Body.Close()
	if patched.Images[0].IsPrimary || !patched.Images[1].IsPrimary {
		t.Errorf("expected images[1] to be primary after PATCH, got %+v", patched.Images)
	}

	// PATCH primary-image error paths: non-member image -> 400, invalid UUID -> 400, missing note -> 404
	badPatchImg := env.doJSON(t, http.MethodPatch, "/api/notes/"+note.ID.String()+"/primary-image", owner.Token, map[string]any{
		"image_id": uuid.New().String(),
	})
	assertErrorResponse(t, badPatchImg, http.StatusBadRequest, "INVALID_INPUT")
	_ = badPatchImg.Body.Close()

	badPatchUUID := env.doJSON(t, http.MethodPatch, "/api/notes/not-a-uuid/primary-image", owner.Token, map[string]any{
		"image_id": note.Images[1].ID.String(),
	})
	assertErrorResponse(t, badPatchUUID, http.StatusBadRequest, "INVALID_INPUT")
	_ = badPatchUUID.Body.Close()

	missingPatchNote := env.doJSON(t, http.MethodPatch, "/api/notes/"+uuid.New().String()+"/primary-image", owner.Token, map[string]any{
		"image_id": note.Images[1].ID.String(),
	})
	assertErrorResponse(t, missingPatchNote, http.StatusNotFound, "NOT_FOUND")
	_ = missingPatchNote.Body.Close()

	// Owner edits remotely via JSON: updates text & visibility, omits is_sneaky (preserved as true), removes current primary -> promotes remaining image
	putResp := env.doJSON(t, http.MethodPut, "/api/notes/"+note.ID.String(), owner.Token, map[string]any{
		"title":            "Remotely Edited",
		"description":      "Edited from 10000km away",
		"visibility":       "PRIVATE_TOTAL",
		"remove_image_ids": []string{note.Images[1].ID.String()},
		"remove_audio":     true,
	})
	if putResp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(putResp.Body)
		t.Fatalf("PUT remote edit status=%d body=%s", putResp.StatusCode, raw)
	}
	edited := decodeJSON[service.NoteDetailDTO](t, putResp)
	_ = putResp.Body.Close()
	if edited.Title != "Remotely Edited" || edited.Visibility != domain.VisibilityPrivateTotal || !edited.IsSneaky {
		t.Errorf("unexpected edited fields: %+v", edited)
	}
	if edited.Latitude != -34.603722 || edited.Longitude != -58.381592 {
		t.Errorf("coordinates changed unexpectedly: (%v, %v)", edited.Latitude, edited.Longitude)
	}
	if edited.Audio != nil {
		t.Errorf("expected audio removed")
	}
	if len(edited.Images) != 1 || edited.Images[0].ID != note.Images[0].ID || !edited.Images[0].IsPrimary {
		t.Errorf("expected remaining image[0] promoted to primary, got %+v", edited.Images)
	}
	if filesAfterJSONPut := countFilesInDir(t, env.mediaDir); filesAfterJSONPut != 1 {
		t.Errorf("expected exactly 1 media file on disk after removing 1 image + audio, got %d", filesAfterJSONPut)
	}

	// Owner edits via multipart: adds 1 in_app + 2 gallery images, sets primary_new_image_index=1 (first new gallery), adds new WAV audio
	mpPut1 := env.doMultipart(t, http.MethodPut, "/api/notes/"+note.ID.String(), owner.Token, map[string][]string{
		"title":                   {"Multipart Edit 1"},
		"description":             {"Added new media"},
		"visibility":              {"PUBLIC_GLOBAL"},
		"is_sneaky":               {"false"},
		"primary_new_image_index": {"1"},
	}, []multipartFile{
		{FieldName: "in_app_image", FileName: "new_cam.png", Data: makePNG(10, 10, 10)},
		{FieldName: "gallery_images", FileName: "new_g1.png", Data: makePNG(20, 20, 20)},
		{FieldName: "gallery_images", FileName: "new_g2.png", Data: makePNG(30, 30, 30)},
		{FieldName: "audio", FileName: "new_voice.wav", Data: makeWAV(0.25)},
	})
	if mpPut1.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(mpPut1.Body)
		_ = mpPut1.Body.Close()
		t.Fatalf("multipart PUT #1 status=%d body=%s", mpPut1.StatusCode, raw)
	}
	editedMp1 := decodeJSON[service.NoteDetailDTO](t, mpPut1)
	_ = mpPut1.Body.Close()
	if editedMp1.IsSneaky || editedMp1.Audio == nil || editedMp1.Audio.MimeType != "audio/mp4" {
		t.Errorf("unexpected multipart PUT #1 state: sneaky=%v audio=%+v", editedMp1.IsSneaky, editedMp1.Audio)
	}
	if len(editedMp1.Images) != 4 || !editedMp1.Images[2].IsPrimary {
		t.Errorf("expected 4 images with newly added index 1 (overall index 2) primary, got %+v", editedMp1.Images)
	}
	if filesAfterMp1 := countFilesInDir(t, env.mediaDir); filesAfterMp1 != 5 {
		t.Errorf("expected 5 media files on disk (4 images + 1 audio), got %d", filesAfterMp1)
	}

	// Multipart PUT #2: remove 2 images via COMMA-SEPARATED remove_image_ids AND replace audio -> 2 images + 1 audio left
	mpPut2 := env.doMultipart(t, http.MethodPut, "/api/notes/"+note.ID.String(), owner.Token, map[string][]string{
		"title":            {"Multipart Edit 2"},
		"description":      {"Comma-separated remove + replace audio"},
		"visibility":       {"PUBLIC_GLOBAL"},
		"remove_image_ids": {editedMp1.Images[0].ID.String() + "," + editedMp1.Images[2].ID.String()},
	}, []multipartFile{
		{FieldName: "audio", FileName: "replacement.wav", Data: makeWAV(0.3)},
	})
	if mpPut2.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(mpPut2.Body)
		_ = mpPut2.Body.Close()
		t.Fatalf("multipart PUT #2 status=%d body=%s", mpPut2.StatusCode, raw)
	}
	editedMp2 := decodeJSON[service.NoteDetailDTO](t, mpPut2)
	_ = mpPut2.Body.Close()
	if len(editedMp2.Images) != 2 || editedMp2.Images[0].Origin != domain.ImageOriginInApp || !editedMp2.Images[0].IsPrimary {
		t.Errorf("expected remaining in_app image promoted to primary, got %+v", editedMp2.Images)
	}
	if filesAfterMp2 := countFilesInDir(t, env.mediaDir); filesAfterMp2 != 3 {
		t.Errorf("expected 3 media files on disk (2 images + 1 replaced audio), got %d", filesAfterMp2)
	}

	// Multipart PUT #3: remove ALL remaining images via REPEATED remove_image_ids fields -> 200 OK with raw JSON "images":[] (not null)
	mpPut3 := env.doMultipart(t, http.MethodPut, "/api/notes/"+note.ID.String(), owner.Token, map[string][]string{
		"title":            {"No Images Left"},
		"description":      {"All images removed"},
		"visibility":       {"PUBLIC_GLOBAL"},
		"remove_image_ids": {editedMp2.Images[0].ID.String(), editedMp2.Images[1].ID.String()},
	}, nil)
	if mpPut3.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(mpPut3.Body)
		_ = mpPut3.Body.Close()
		t.Fatalf("multipart PUT #3 status=%d body=%s", mpPut3.StatusCode, raw)
	}
	rawMp3, _ := io.ReadAll(mpPut3.Body)
	_ = mpPut3.Body.Close()
	var mp3Map map[string]any
	if err := json.Unmarshal(rawMp3, &mp3Map); err != nil {
		t.Fatalf("unmarshal mp3 raw JSON: %v", err)
	}
	imgsSlice, ok := mp3Map["images"].([]any)
	if !ok || len(imgsSlice) != 0 {
		t.Errorf("expected non-null empty JSON array for images, got %#v (raw=%s)", mp3Map["images"], string(rawMp3))
	}
	if filesAfterMp3 := countFilesInDir(t, env.mediaDir); filesAfterMp3 != 1 {
		t.Errorf("expected 1 media file on disk (audio only), got %d", filesAfterMp3)
	}

	// Owner deletes note remotely -> 204 No Content, subsequent GET -> 404, and all media files removed from disk!
	delResp := env.doJSON(t, http.MethodDelete, "/api/notes/"+note.ID.String(), owner.Token, nil)
	if delResp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE note status=%d, want 204", delResp.StatusCode)
	}
	_ = delResp.Body.Close()

	afterDelResp := env.doJSON(t, http.MethodGet, "/api/notes/"+note.ID.String(), owner.Token, nil)
	assertErrorResponse(t, afterDelResp, http.StatusNotFound, "NOT_FOUND")
	_ = afterDelResp.Body.Close()

	if remaining := countFilesInDir(t, env.mediaDir); remaining != 0 {
		t.Errorf("expected 0 remaining media files on disk after DeleteNote, found %d", remaining)
	}
}
