# AirNotes Backend Specification (`SPEC.md`)

> **Status**: **Implemented, Blind-TDD Verified, and Refactored** (`go vet ./...` and `go test -race -count=1 -p 1 ./...` passing across all 6 test packages against PostgreSQL `airnotes_test`).

This document is the **single source of truth** for the AirNotes Go backend. Keep this file synchronized on every round of backend changes (per root `AGENTS.md`). Both tests and implementation MUST conform strictly to every contract, invariant, DTO shape, status code, and edge case defined here.

---

## 1. Technology Stack & Infrastructure

- **Language**: Go 1.26 (`module airnotes/backend`)
- **HTTP Framework**: Fiber v3 (`github.com/gofiber/fiber/v3`)
- **JWT Middleware**: Official `github.com/gofiber/contrib/v3/jwt` + `github.com/golang-jwt/jwt/v5`
- **Validation**: `github.com/go-playground/validator/v10` wired via `validation.NewStructValidator()` into `fiber.Config.StructValidator`
- **Database & ORM**: PostgreSQL 16 + GORM v2 (`gorm.io/gorm` + `gorm.io/driver/postgres`) configured with `TranslateError: true`
- **Password Hashing**: `golang.org/x/crypto/bcrypt` (`bcrypt.DefaultCost`)
- **UUIDs**: `github.com/google/uuid`
- **Audio Normalization**: Local `ffmpeg` binary via `storage.FFmpegNormalizer`
- **Databases**:
  - Development: `postgres://maxigimenez@127.0.0.1:5432/airnotes_dev?sslmode=disable`
  - Test: `postgres://maxigimenez@127.0.0.1:5432/airnotes_test?sslmode=disable` (env `TEST_DATABASE_URL`, fallback to this URL)

### Core Infrastructure
- `internal/config/config.go`: `config.Load() Config` (defaults: `PORT=8080`, `JWT_EXPIRY_HOURS=168`, `PROXIMITY_RADIUS_METERS=150`, `MEDIA_STORAGE_DIR=./data/media`, `FFMPEG_PATH=ffmpeg`, `CORS_ALLOW_ORIGINS=*`). Rejects `<= 0`, `NaN`, and `±Inf` for `PROXIMITY_RADIUS_METERS` (falling back to `150`).
- `internal/db/db.go`:
  - `db.Connect(ctx, databaseURL) (*gorm.DB, error)`
  - `db.Close(gormDB) error`
  - `db.RunMigrations(ctx, gormDB) error` (executes embedded `migrations/001_init.sql`)
  - `db.TruncateAll(ctx, gormDB) error` (`TRUNCATE TABLE note_discoveries, note_images, notes, friendships, users CASCADE`)
- `internal/validation/validator.go`: `validation.NewStructValidator()` reporting JSON tag field names.
- `internal/server/server.go`: `server.NewApp(cfg, deps) *fiber.App` wiring `BodyLimit` (50 MB), `StructValidator`, `middleware.ErrorHandler`, `recover.New()`, `cors.New(...)`, and all routes.

---

## 2. Database Schema & PostgreSQL Invariants (`migrations/001_init.sql`)

All 5 tables have GORM persistence models in `internal/repository/gorm_models.go` matching the SQL columns 1-to-1:
1. **`users`**:
   - Unique case-insensitive indexes: `uq_users_username_lower` on `LOWER(username)`, `uq_users_email_lower` on `LOWER(email)`.
   - `CHECK (LENGTH(BTRIM(username)) BETWEEN 3 AND 32)`, `CHECK (LENGTH(BTRIM(display_name)) BETWEEN 1 AND 80)`, `CHECK (LENGTH(bio) <= 500)`.
2. **`friendships`**:
   - `status IN ('pending', 'accepted')`, `CHECK (requester_id <> addressee_id)`.
   - Canonical pair uniqueness: `uq_friendships_pair ON friendships (LEAST(requester_id, addressee_id), GREATEST(requester_id, addressee_id))`. Prevents both `(A,B)` and `(B,A)` from coexisting.
   - `ON DELETE CASCADE` on `requester_id` and `addressee_id`.
3. **`notes`**:
   - `CHECK (LENGTH(BTRIM(title)) > 0)`, `CHECK (LENGTH(BTRIM(description)) > 0)`.
   - `CHECK (latitude >= -90 AND latitude <= 90)`, `CHECK (longitude >= -180 AND longitude <= 180)`.
   - `CHECK (visibility IN ('PUBLIC_GLOBAL', 'PUBLIC_ONSITE', 'FRIENDS_ONLY', 'PRIVATE_TOTAL'))`.
   - Composite index `idx_notes_geo ON notes (latitude, longitude)`.
   - Optional audio metadata: `audio_storage_key`, `audio_mime_type`, `audio_size_bytes`.
4. **`note_images`**:
   - `origin IN ('in_app', 'gallery')`.
   - Partial unique index: `uq_note_images_one_primary ON note_images (note_id) WHERE is_primary = TRUE`.
   - `ON DELETE CASCADE` on `note_id`.
5. **`note_discoveries`**:
   - Composite primary key `(user_id, note_id)` with `ON DELETE CASCADE` on both.
   - `discovered_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`
   - `content_unlocked_at TIMESTAMPTZ` (nullable; set once viewer unlocks/reads location-restricted note content).

---

## 3. Domain Rules & Pure Functions (`internal/domain`)

### 3.1 Enum & Model Helpers (`models.go`)
- `(v NoteVisibility) IsValid() bool`: `true` iff `v` is one of `PUBLIC_GLOBAL`, `PUBLIC_ONSITE`, `FRIENDS_ONLY`, `PRIVATE_TOTAL`.
- `(o ImageOrigin) IsValid() bool`: `true` iff `o` is `in_app` or `gallery`.
- `(f Friendship) ProfileStatusFor(viewerID uuid.UUID) ProfileFriendshipStatus`: returns `ProfileFriendshipNone` if `viewerID` is neither `RequesterID` nor `AddresseeID`; otherwise maps `accepted` -> `ProfileFriendshipAccepted`, `pending` with `RequesterID == viewerID` -> `ProfileFriendshipPendingSent`, `pending` with `AddresseeID == viewerID` -> `ProfileFriendshipPendingReceived`.

### 3.2 Geolocation (`geo.go`)
- `EarthRadiusMeters = 6371000.0`
- `HaversineMeters(a, b Coordinates) float64`:
  - Computes great-circle distance in meters using the standard Haversine formula with `EarthRadiusMeters`.
  - Same coordinates return `0.0`.
  - Symmetric: `HaversineMeters(a, b) == HaversineMeters(b, a)`.
- `IsWithinProximity(a, b Coordinates, radiusMeters float64) bool`:
  - Returns `false` if `radiusMeters < 0` or `math.IsNaN(radiusMeters)` or `math.IsInf(radiusMeters, 0)`.
  - Returns `HaversineMeters(a, b) <= radiusMeters` (boundary is inclusive).
- `ValidateCoordinates(c Coordinates) error`:
  - Rejects `NaN`/`Inf`, `Latitude < -90 || Latitude > 90`, `Longitude < -180 || Longitude > 180` with `domain.ErrInvalidInput`.
  - Returns `nil` when valid (exact boundaries `-90`, `90`, `-180`, `180`, `0` are valid).
- `ValidateBoundingBox(box BoundingBox) error`:
  - Validates `(box.MinLat, box.MinLng)` and `(box.MaxLat, box.MaxLng)` via `ValidateCoordinates`.
  - Rejects `box.MinLat > box.MaxLat` or `box.MinLng > box.MaxLng` with `domain.ErrInvalidInput`.
  - Equal bounds (`MinLat == MaxLat` or `MinLng == MaxLng`) are valid.

### 3.3 Visibility, Sneaky & Unlock Policies (`policy.go`)
Let:
- `withinProximity = in.HasViewerLocation && !math.IsNaN(in.DistanceMeters) && !math.IsInf(in.DistanceMeters, 0) && in.DistanceMeters >= 0 && !math.IsNaN(in.ProximityRadiusMeters) && !math.IsInf(in.ProximityRadiusMeters, 0) && in.ProximityRadiusMeters >= 0 && in.DistanceMeters <= in.ProximityRadiusMeters`
- `audienceAllowed`:
  - If `in.IsOwner`: `true`
  - Else if `in.Visibility == VisibilityPublicGlobal || in.Visibility == VisibilityPublicOnsite`: `true`
  - Else if `in.Visibility == VisibilityFriendsOnly`: `in.IsFriend`
  - Else (`VisibilityPrivateTotal` or invalid): `false`

Rules:
1. **`CanSeeOnMap(in NoteAccessInput) bool`**:
   - If `!in.Visibility.IsValid()`: `false`
   - If `in.IsOwner`: `true` (owner ALWAYS sees all their own notes, including `PRIVATE_TOTAL` and `is_sneaky`)
   - If `!audienceAllowed`: `false`
   - If `in.IsSneaky`: `in.HasDiscovered || withinProximity`
   - Else: `true`
2. **`CanSeeOnProfile(in NoteAccessInput) bool`**:
   - If `!in.Visibility.IsValid()`: `false`
   - If `in.IsOwner`: `true` (owner ALWAYS sees all their own notes, including `PRIVATE_TOTAL` and `is_sneaky`)
   - If `in.IsSneaky`: `false` (**sneaky notes are ALWAYS hidden on other users' profiles**, even if previously discovered or currently nearby)
   - Else: `audienceAllowed`
3. **`CanReadContent(in NoteAccessInput) bool`**:
   - If `!in.Visibility.IsValid()`: `false`
   - If `in.IsOwner`: `true` (owner can ALWAYS read their own notes from anywhere)
   - If `!audienceAllowed`: `false` (immediate revocation on `PRIVATE_TOTAL` or unfriend for `FRIENDS_ONLY`, even if `HasDiscovered`/`HasUnlockedContent` was previously true!)
   - If `in.IsSneaky && !in.HasDiscovered && !withinProximity`: `false` (undiscovered sneaky note cannot be read remotely even if `PUBLIC_GLOBAL`)
   - If `in.Visibility == VisibilityPublicGlobal`: `true`
   - If `in.Visibility == VisibilityPublicOnsite || in.Visibility == VisibilityFriendsOnly`: `in.HasUnlockedContent || withinProximity`
   - Else: `false`
4. **`CanEditOrDelete(in NoteAccessInput) bool`**:
   - Returns `in.IsOwner` (completely independent of location, visibility, or sneaky state).
5. **`ShouldRecordDiscovery(in NoteAccessInput) bool`**:
   - Returns `!in.IsOwner && in.Visibility.IsValid() && audienceAllowed && in.IsSneaky && !in.HasDiscovered && withinProximity`.
6. **`ShouldRecordUnlock(in NoteAccessInput) bool`**:
   - Returns `!in.IsOwner && in.Visibility.IsValid() && audienceAllowed && (in.Visibility == VisibilityPublicOnsite || in.Visibility == VisibilityFriendsOnly) && !in.HasUnlockedContent && withinProximity`.
7. **`EvaluateNoteAccess(in NoteAccessInput) NoteAccessDecision`**:
   - Returns `NoteAccessDecision` with all 6 fields populated using the exact functions above.

### 3.4 Primary Image Selection Policy (`image_policy.go`)
1. **`ResolvePrimaryImageOnCreate(candidates []ImageCandidate, explicitPrimaryIndex *int) (int, error)`**:
   - If `explicitPrimaryIndex != nil`:
     - If `len(candidates) == 0 || *explicitPrimaryIndex < 0 || *explicitPrimaryIndex >= len(candidates)`: return `-1, domain.ErrInvalidInput`.
     - Return `*explicitPrimaryIndex, nil`.
   - If `len(candidates) == 0`: return `-1, nil`.
   - Default selection when `explicitPrimaryIndex == nil`:
     - If one or more candidates have `Origin == ImageOriginInApp`, pick the `in_app` candidate with the lowest `SortOrder` (tie-breaker: earliest slice index).
     - Otherwise, pick the candidate with the lowest `SortOrder` across all candidates (tie-breaker: earliest slice index).
     - Return chosen slice index, `nil`.
2. **`PickNextPrimaryImage(candidates []ImageCandidate) *uuid.UUID`**:
   - If `len(candidates) == 0`: return `nil`.
   - Pick lowest `SortOrder` among `ImageOriginInApp` candidates if any exist; otherwise lowest `SortOrder` overall (tie-breaker: earliest slice index).
   - Return pointer to a copy of the chosen candidate's `ID`.
3. **`ResolvePrimaryImageOnUpdate(remaining []ImageCandidate, explicitPrimaryID *uuid.UUID) (*uuid.UUID, error)`**:
   - If `len(remaining) == 0`:
     - If `explicitPrimaryID != nil`: return `nil, domain.ErrInvalidInput`.
     - Return `nil, nil`.
   - If `explicitPrimaryID != nil`:
     - Verify `*explicitPrimaryID` matches some `c.ID` in `remaining`; if not found, return `nil, domain.ErrInvalidInput`.
     - Return pointer to copy of `*explicitPrimaryID`, `nil`.
   - If `explicitPrimaryID == nil`:
     - If any candidate in `remaining` has `IsPrimary == true`, return pointer to copy of that candidate's `ID` (first matching candidate in slice order), `nil` (preserves user's existing primary selection).
     - Otherwise (previous primary was deleted, or note had 0 images before adding new ones), return `PickNextPrimaryImage(remaining), nil`.

---

## 4. Storage & Audio Normalization (`internal/storage`)

### 4.1 `LocalStorage` (`storage.go`)
- Rooted at `baseDir`.
- **Key validation (path traversal protection)**:
  - Reject empty key, whitespace-only key, keys containing NUL bytes (`\x00`), absolute paths (`/etc/passwd`), keys containing `..` path segments, keys resolving to `baseDir` itself (e.g., `"."`), or any resolved path that does not stay strictly inside `filepath.Clean(baseDir)` -> return `domain.ErrInvalidInput`.
- `Save(ctx, key, r)`:
  - Respects `ctx.Err()`.
  - Validates key, creates parent directories (`os.MkdirAll`), writes atomically/cleanly to destination file, returns bytes written.
- `Open(ctx, key)`:
  - Respects `ctx.Err()`.
  - Validates key, opens file; maps `os.ErrNotExist` to `domain.ErrNotFound`.
- `Delete(ctx, key)`:
  - Respects `ctx.Err()`.
  - Validates key, removes file; if `os.ErrNotExist`, returns `nil` (idempotent).

### 4.2 `FFmpegNormalizer` (`audio.go`)
- `NormalizeToM4A(ctx, input, originalFilename)`:
  - Reads `input`; if empty (0 bytes) or `input == nil`, returns `domain.ErrInvalidMedia`.
  - Writes input to a temp file (preserving sanitized extension if present), runs `exec.CommandContext(ctx, ffmpegPath, "-y", "-i", inPath, "-vn", "-c:a", "aac", "-b:a", "128k", "-movflags", "+faststart", outPath)` (`outPath` ending in `.m4a`).
  - Always cleans up temp files (`defer os.Remove(...)`).
  - If `ffmpeg` exits non-zero or output is empty, returns `domain.ErrInvalidMedia` (unless `ctx.Err() != nil`, in which case return `ctx.Err()`).
  - Returns `NormalizedAudio{Data: outBytes, MimeType: "audio/mp4", Extension: ".m4a"}`.

---

## 5. Repositories (`internal/repository`)

All PostgreSQL repositories use `*gorm.DB` (opened with `TranslateError: true`).
- `gorm.ErrRecordNotFound` -> `domain.ErrNotFound`.
- `gorm.ErrDuplicatedKey` -> `domain.ErrConflict`.
- Always pass `ctx` via `r.db.WithContext(ctx)`.

### 5.1 `PGUserRepository`
- `Create(ctx, user)`: inserts into `users` (`ID` generated if `uuid.Nil`), preserves caller-supplied non-zero `CreatedAt`/`UpdatedAt` (falling back to DB `NOW()` when zero), and writes final timestamps back onto `*user`. Duplicate username/email (case-insensitive) -> `domain.ErrConflict`.
- `GetByID(ctx, id)`: returns user or `domain.ErrNotFound`.
- `GetByUsernameOrEmail(ctx, identifier)`: matches `LOWER(username) = LOWER(?) OR LOWER(email) = LOWER(?)`, returns user or `domain.ErrNotFound`.
- `UpdateProfile(ctx, id, displayName, bio)`: updates `display_name`, `bio`, `updated_at = NOW()` for `id`; returns updated user or `domain.ErrNotFound`.
- `Search(ctx, query, excludeUserID, limit)`: case-insensitive substring search (`username ILIKE ? OR display_name ILIKE ?`) excluding `excludeUserID`, ordered by `username ASC`, limited to `limit` (if `limit <= 0`, default `20`). Escapes SQL LIKE wildcards (`%`, `_`, `\`) safely.

### 5.2 `PGFriendshipRepository`
- `CreateRequest(ctx, requesterID, addresseeID)`: inserts row with `status = 'pending'`. Canonical pair uniqueness conflict -> `domain.ErrConflict`.
- `GetByID(ctx, id)`: returns friendship or `domain.ErrNotFound`.
- `GetBetween(ctx, userA, userB)`: finds row where `(requester_id = userA AND addressee_id = userB) OR (requester_id = userB AND addressee_id = userA)`, or `domain.ErrNotFound`.
- `Accept(ctx, id)`: updates `status = 'accepted'`, `updated_at = NOW()` where `id = ?`, returns updated row or `domain.ErrNotFound`.
- `DeleteByID(ctx, id)`: deletes by `id`; if `RowsAffected == 0`, returns `domain.ErrNotFound`.
- `DeleteBetween(ctx, userA, userB)`: deletes row between pair in either direction; if `RowsAffected == 0`, returns `domain.ErrNotFound`.
- `AreFriends(ctx, userA, userB)`: returns `true` iff a row with `status = 'accepted'` exists between `userA` and `userB`.
- `CountAccepted(ctx, userID)`: counts rows with `status = 'accepted'` where `requester_id = userID OR addressee_id = userID`.
- `ListAcceptedFriends(ctx, userID)`: returns the counterpart `domain.User` for every accepted friendship involving `userID`, ordered by `username ASC`.
- `ListPendingRequests(ctx, userID)`: returns all `pending` friendships where `requester_id = userID OR addressee_id = userID`, paired with the other user (`OtherUser`), ordered by `created_at DESC`.
- `GetStatusesWithUsers(ctx, viewerID, targetIDs)`: returns a map `targetID -> ProfileFriendshipStatus`:
  - accepted -> `ProfileFriendshipAccepted`
  - pending & `requester_id == viewerID` -> `ProfileFriendshipPendingSent`
  - pending & `addressee_id == viewerID` -> `ProfileFriendshipPendingReceived`
  - no row -> omitted or `ProfileFriendshipNone` (callers treat missing key as `none`).

### 5.3 `PGNoteRepository`
- `Create(ctx, note, images)`: single GORM `Transaction` inserting `note` and all `images` (setting `NoteID` if unset; preserving caller-supplied non-zero `CreatedAt`/`UpdatedAt` and falling back to DB `NOW()` when zero).
- `GetByIDWithMeta(ctx, noteID, viewerID)`: loads note, author, images (ordered `sort_order ASC, created_at ASC`), viewer's `NoteDiscovery` row (if any), and `IsFriend` (accepted friendship between `viewerID` and `note.AuthorID`). Returns `domain.ErrNotFound` if note does not exist.
- `Update(ctx, in)`: single GORM `Transaction`:
  1. Verifies note exists (`domain.ErrNotFound` if missing).
  2. Updates ONLY mutable fields on `notes`: `title`, `description`, `visibility`, `is_sneaky`, `updated_at = NOW()`, and if `in.UpdateAudio == true`, also updates `audio_storage_key`, `audio_mime_type`, `audio_size_bytes`. **NEVER modifies `latitude` or `longitude`.**
  3. If `len(in.RemoveImageIDs) > 0`: loads matching images belonging to `in.NoteID` to collect their `storage_key`s, deletes them.
  4. Resets `is_primary = FALSE` on ALL existing remaining images of `in.NoteID` BEFORE inserting `in.AddImages` and setting the final primary image (this guarantees the partial unique index `uq_note_images_one_primary` is NEVER transiently violated during a primary switch!).
  5. Inserts `in.AddImages` (with `is_primary = FALSE`).
  6. If `in.PrimaryImageID != nil`, sets `is_primary = TRUE` where `id = *in.PrimaryImageID AND note_id = in.NoteID`; if `RowsAffected == 0`, rolls back and returns `domain.ErrInvalidInput`.
  7. Returns `removedStorageKeys` (storage keys of deleted images).
- `SetPrimaryImage(ctx, noteID, imageID)`: single GORM `Transaction`:
  1. Verifies image `(id = imageID, note_id = noteID)` exists; otherwise returns `domain.ErrInvalidInput`.
  2. Sets `is_primary = FALSE` for all images of `noteID`.
  3. Sets `is_primary = TRUE` for `imageID`.
  4. Updates `notes.updated_at = NOW()`.
- `Delete(ctx, noteID)`: single GORM `Transaction`:
  1. Loads note (to get `audio_storage_key`) and all its `note_images` (to get all `storage_key`s). If note doesn't exist -> `domain.ErrNotFound`.
  2. Deletes note (DB cascades `note_images` and `note_discoveries`).
  3. Returns all collected storage keys (image keys + audio key if non-nil).
- `ListMapCandidates(ctx, viewerID, box)`:
  - Loads notes within `[box.MinLat..box.MaxLat, box.MinLng..box.MaxLng]` that are NOT strictly excluded at SQL level:
    - Include if `author_id = viewerID`
    - OR `visibility IN ('PUBLIC_GLOBAL', 'PUBLIC_ONSITE')`
    - OR (`visibility = 'FRIENDS_ONLY'` AND accepted friendship exists between `viewerID` and `author_id`).
    - Strictly NEVER returns another user's `PRIVATE_TOTAL` or a non-friend's `FRIENDS_ONLY`.
  - Attaches author, ordered images (`sort_order ASC, created_at ASC`), viewer's `NoteDiscovery`, and `IsFriend`.
  - Ordered by `created_at DESC`.
- `ListNearbySneakyCandidates(ctx, viewerID, center, radiusMeters)`:
  - Computes a conservative lat/lng degree bounding box `[minLat, maxLat]` around `center` covering `radiusMeters` (`latDelta = (radiusMeters / 111320.0) * 1.2 + 0.001`). Computes `maxAbsLat = max(|minLat|, |maxLat|)` and derives `lngDelta` using `cos(maxAbsLat)` so meridian convergence near high latitudes never underestimates the longitude span. Whenever `maxAbsLat >= 89.5` or `center.Longitude - lngDelta < -180` or `center.Longitude + lngDelta > 180` (polar or antimeridian crossing), omits the longitude clamp (widening to `[-180, 180]`) so nearby sneaky notes are never missed.
  - Returns eligible `is_sneaky = TRUE` notes where `author_id <> viewerID`, viewer does NOT yet have a `note_discoveries` row for that note, and visibility is `PUBLIC_GLOBAL`, `PUBLIC_ONSITE`, or (`FRIENDS_ONLY` and accepted friend).
- `ListByAuthorWithMeta(ctx, authorID, viewerID)`:
  - If `authorID == viewerID`: returns ALL notes of `authorID`.
  - If `authorID != viewerID`: returns ONLY `is_sneaky = FALSE` notes of `authorID` where `visibility IN ('PUBLIC_GLOBAL', 'PUBLIC_ONSITE')` OR (`visibility = 'FRIENDS_ONLY'` AND accepted friend).
  - Ordered by `created_at DESC`, with author, ordered images, viewer discovery, and `IsFriend`.
- `CountVisibleForProfile(ctx, authorID, viewerID)`:
  - Exact count matching the exact visibility filter of `ListByAuthorWithMeta`.
- `UpsertDiscovery(ctx, userID, noteID)`:
  - `INSERT INTO note_discoveries (user_id, note_id, discovered_at, content_unlocked_at) VALUES (?, ?, NOW(), NULL) ON CONFLICT (user_id, note_id) DO NOTHING`.
- `UpsertUnlock(ctx, userID, noteID)`:
  - `INSERT INTO note_discoveries (user_id, note_id, discovered_at, content_unlocked_at) VALUES (?, ?, NOW(), NOW()) ON CONFLICT (user_id, note_id) DO UPDATE SET content_unlocked_at = COALESCE(note_discoveries.content_unlocked_at, EXCLUDED.content_unlocked_at)`.
- `GetImage(ctx, noteID, imageID)`:
  - Returns `note_images` row where `id = imageID AND note_id = noteID`, or `domain.ErrNotFound`.

---

## 6. Services & Business Logic (`internal/service`)

### 6.1 `AuthService` (`auth_service.go`)
- **`Register(ctx, in)`**:
  - Trims `Username`, `Email`, `DisplayName`, `Bio`.
  - Validates:
    - `Username`: length 3..32, only ASCII letters, digits, `_`, `.`, `-` (no spaces).
    - `Email`: valid email format, max 255 chars, normalized lowercase for storage.
    - `Password`: byte length 8..72 (NOT trimmed; enforces `bcrypt`'s 72-byte maximum so `bcrypt.GenerateFromPassword` never fails with `bcrypt.ErrPasswordTooLong`).
    - `DisplayName`: non-empty after trim, max 80 chars.
    - `Bio`: max 500 chars.
    - Any violation -> `domain.ErrInvalidInput`.
  - Hashes password with `bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)`.
  - Persists user via `users.Create`. Duplicate username/email -> `domain.ErrConflict`.
  - Generates JWT via `GenerateToken(user.ID)`.
  - Returns `AuthResponse{Token, User}`.
- **`Login(ctx, in)`**:
  - Trims `Identifier`. If empty or `in.Password == ""` -> `domain.ErrInvalidCredentials` (at the HTTP layer, Fiber's `c.Bind().Body(&in)` validates `required` struct tags first and returns `400 INVALID_INPUT` for missing/empty fields or malformed JSON).
  - Looks up user via `users.GetByUsernameOrEmail(ctx, identifier)`. If `domain.ErrNotFound` -> `domain.ErrInvalidCredentials`.
  - Compares password via `bcrypt.CompareHashAndPassword`. Mismatch -> `domain.ErrInvalidCredentials`.
  - Generates JWT and returns `AuthResponse`.
- **`GenerateToken(userID)`**:
  - Creates HS256 JWT (`jwt.SigningMethodHS256`) with `jwt.RegisteredClaims{ Subject: userID.String(), IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(jwtExpiry)) }`.
- **`ParseToken(tokenString)`**:
  - Verifies signature strictly with `jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()})` and `jwtSecret`.
  - Validates expiration and parses `Subject` as `uuid.UUID`.
  - Any failure -> `domain.ErrUnauthorized`.

### 6.2 `UserService` (`user_service.go`)
- **`GetProfile(ctx, viewerID, targetUserID)`**:
  - Loads target user (`domain.ErrNotFound` if missing).
  - Loads `notesCount` via `notes.CountVisibleForProfile(ctx, targetUserID, viewerID)`.
  - Loads `friendsCount` via `friendships.CountAccepted(ctx, targetUserID)`.
  - Computes `isSelf = (viewerID == targetUserID)`.
  - Computes `friendshipStatus`:
    - If `isSelf`: `ProfileFriendshipNone`.
    - Else checks `friendships.GetBetween(ctx, viewerID, targetUserID)`:
      - Not found -> `ProfileFriendshipNone`
      - `accepted` -> `ProfileFriendshipAccepted`
      - `pending` & `RequesterID == viewerID` -> `ProfileFriendshipPendingSent`
      - `pending` & `AddresseeID == viewerID` -> `ProfileFriendshipPendingReceived`
  - Returns `UserProfileDTO`.
- **`UpdateProfile(ctx, userID, in)`**:
  - Trims `DisplayName` and `Bio`. Validates `DisplayName` length 1..80 and `Bio` length <= 500 -> else `domain.ErrInvalidInput`.
  - Calls `users.UpdateProfile` and returns updated `UserProfileDTO` (via `GetProfile(ctx, userID, userID)`).
- **`SearchUsers(ctx, viewerID, query)`**:
  - Trims `query`. If empty, returns empty non-nil slice `[]UserSearchResultDTO{}` without error.
  - Searches via `users.Search(ctx, trimmed, viewerID, 20)`.
  - Batch-loads friendship statuses via `friendships.GetStatusesWithUsers(ctx, viewerID, ids)`.
  - Maps to `[]UserSearchResultDTO` (never nil; empty slice `[]` if no matches).

### 6.3 `FriendshipService` (`friendship_service.go`)
- **`SendRequest(ctx, requesterID, addresseeID)`**:
  - Cannot befriend self (`requesterID == addresseeID`) -> `domain.ErrInvalidInput`.
  - Verifies `addresseeID` exists via `users.GetByID` -> `domain.ErrNotFound` if missing.
  - Checks existing row via `friendships.GetBetween(ctx, requesterID, addresseeID)`:
    - If found and `status == accepted` -> `domain.ErrAlreadyFriends`.
    - If found and `status == pending` -> `domain.ErrFriendRequestExists`.
  - Creates pending request via `friendships.CreateRequest`.
  - Returns `FriendRequestDTO` with `User` = addressee's summary.
- **`AcceptRequest(ctx, viewerID, requestID)`**:
  - Loads request via `friendships.GetByID` (`domain.ErrNotFound` if missing).
  - If `req.Status != FriendshipStatusPending` -> `domain.ErrConflict`.
  - Only `req.AddresseeID == viewerID` can accept; otherwise -> `domain.ErrForbidden`.
  - Calls `friendships.Accept(ctx, requestID)`.
  - Loads requester summary and returns `FriendRequestDTO` (`Status: accepted`, `User`: requester summary).
- **`RejectRequest(ctx, viewerID, requestID)`**:
  - Loads request via `friendships.GetByID` (`domain.ErrNotFound` if missing).
  - If `req.Status != FriendshipStatusPending` -> `domain.ErrConflict`.
  - Allowed if `viewerID == req.AddresseeID` (reject incoming) OR `viewerID == req.RequesterID` (cancel outgoing); otherwise -> `domain.ErrForbidden`.
  - Calls `friendships.DeleteByID(ctx, requestID)`.
- **`RemoveFriend(ctx, viewerID, friendUserID)`**:
  - If `viewerID == friendUserID` -> `domain.ErrInvalidInput`.
  - Checks `friendships.GetBetween(ctx, viewerID, friendUserID)`:
    - If not found or `status != accepted` -> `domain.ErrNotFound`.
  - Calls `friendships.DeleteBetween(ctx, viewerID, friendUserID)`. (Immediately revokes `FRIENDS_ONLY` note access!)
- **`ListFriends(ctx, userID)`**:
  - Calls `friendships.ListAcceptedFriends(ctx, userID)` and maps to non-nil `[]FriendDTO`.
- **`ListPendingRequests(ctx, userID)`**:
  - Calls `friendships.ListPendingRequests(ctx, userID)`.
  - Splits into `Incoming` (`AddresseeID == userID`) and `Outgoing` (`RequesterID == userID`), both initialized as non-nil empty slices `[]FriendRequestDTO{}`.

### 6.4 `NoteService` (`note_service.go`)

#### Upload & Media Validation Constants
- Max images per note: **10** (total after create or update). Exceeding -> `domain.ErrInvalidMedia`.
- Max single image size: **10 MB** (`10 * 1024 * 1024` bytes). Empty (0 bytes) or oversized -> `domain.ErrInvalidMedia`.
- Allowed image MIME types (detected via `http.DetectContentType(data)`): `image/jpeg`, `image/png`, `image/webp`, `image/gif`. Any other MIME -> `domain.ErrInvalidMedia`.
- Max raw audio upload size: **25 MB** (`25 * 1024 * 1024` bytes). Empty (0 bytes) or oversized -> `domain.ErrInvalidMedia`.
- Image URL in DTO: `fmt.Sprintf("/api/notes/%s/images/%s", noteID, imageID)`.
- Audio URL in DTO: `fmt.Sprintf("/api/notes/%s/audio", noteID)`.

#### Methods
- **`CreateNote(ctx, authorID, in)`**:
  1. Trims `Title` and `Description`. Both MUST be non-empty (`len(title) >= 1 && len(title) <= 200`, `len(description) >= 1 && len(description) <= 10000`) -> else `domain.ErrInvalidInput`.
  2. Validates `domain.ValidateCoordinates(Coordinates{in.Latitude, in.Longitude})` -> else `domain.ErrInvalidInput`.
  3. Validates `in.Visibility.IsValid()` -> else `domain.ErrInvalidInput`.
  4. Validates image count (<= 10), each image's `Origin.IsValid()`, size (1..10MB), and sniffed MIME type -> else `domain.ErrInvalidMedia` (or `ErrInvalidInput` for invalid origin).
  5. Resolves primary image index via `domain.ResolvePrimaryImageOnCreate(candidates, in.ExplicitPrimaryIndex)` -> error returns `domain.ErrInvalidInput`.
  6. If `in.Audio != nil`: validates audio size (1..25MB) and normalizes via `audioNormalizer.NormalizeToM4A(ctx, bytes.NewReader(in.Audio.Data), in.Audio.Filename)`.
  7. Generates `noteID = uuid.New()`, saves all images & normalized audio to `mediaStorage` under unique keys (e.g. `notes/<noteID>/images/<imageID>.<ext>` and `notes/<noteID>/audio.m4a`).
     - On any error after saving files (including DB error or canceled request context), best-effort deletes already-saved files from `mediaStorage` using `context.WithoutCancel(ctx)` so no orphan files remain.
  8. Verifies/loads the author via `users.GetByID(ctx, authorID)` (`domain.ErrNotFound` if missing) before persisting (or reloads via `notes.GetByIDWithMeta(ctx, note.ID, authorID)` after `notes.Create`), persists note + images via `notes.Create(ctx, &note, noteImages)`.
  9. Returns `NoteDetailDTO` (with populated `Author` (`ID`, `Username`, `DisplayName`), `IsOwner: true`, `IsUnlocked: true`, `Images` ordered by `sort_order ASC` as a non-nil slice, and `CreatedAt`/`UpdatedAt`).

- **`GetNote(ctx, viewerID, noteID, viewerLocation)`**:
  1. If `viewerLocation != nil`, validates coordinates via `domain.ValidateCoordinates(*viewerLocation)`.
  2. Loads `meta` via `notes.GetByIDWithMeta(ctx, noteID, viewerID)` (`domain.ErrNotFound` if missing).
  3. Computes `distanceMeters` if `viewerLocation != nil` via `domain.HaversineMeters`.
  4. Evaluates `decision := domain.EvaluateNoteAccess(accessInput)`.
  5. Authorization branching:
     - If `!decision.CanSeeOnMap`: return `nil, domain.ErrNotFound` (strictly hides existence of `PRIVATE_TOTAL`, non-friends' `FRIENDS_ONLY`, and undiscovered out-of-range `sneaky` notes!).
     - If `!decision.CanReadContent`: return `nil, domain.ErrNoteLocked` (viewer can see the pin, but content is locked until within proximity -> HTTP 403!).
  6. Persistence on read:
     - If `decision.ShouldRecordUnlock`: call `notes.UpsertUnlock(ctx, viewerID, noteID)`.
     - Else if `decision.ShouldRecordDiscovery`: call `notes.UpsertDiscovery(ctx, viewerID, noteID)`.
  7. Returns `NoteDetailDTO` with full content, `IsUnlocked: true`, `IsOwner`, and `DistanceMeters` (if `viewerLocation != nil`).

- **`UpdateNote(ctx, viewerID, noteID, in)`**:
  1. Loads `meta` via `notes.GetByIDWithMeta(ctx, noteID, viewerID)` (`domain.ErrNotFound` if missing).
  2. Checks `domain.CanEditOrDelete(...)` (owner only, completely location-independent). Non-owner -> `domain.ErrForbidden`.
  3. Validates trimmed `Title` (1..200), trimmed `Description` (1..10000), `in.Visibility.IsValid()`. Resolves `isSneaky`: if `in.IsSneaky != nil`, uses `*in.IsSneaky`; otherwise preserves `meta.Note.IsSneaky`.
  4. Rejects conflicting inputs:
     - Both `in.ExplicitPrimaryImageID != nil` AND `in.ExplicitPrimaryNewImageIndex != nil` -> `domain.ErrInvalidInput`.
     - Both `in.Audio != nil` AND `in.RemoveAudio == true` -> `domain.ErrInvalidInput`.
  5. Validates every UUID in `in.RemoveImageIDs` belongs to `meta.Images` (otherwise -> `domain.ErrInvalidInput`), and deduplicates `in.RemoveImageIDs`.
  6. Validates `in.AddImages` (origin, size, sniffed MIME) and total resulting image count (`len(keptExisting) + len(in.AddImages) <= 10`, else `domain.ErrInvalidMedia`).
  7. Assigns UUIDs and sequential `SortOrder` (continuing from `maxExistingSortOrder + 1`) to `in.AddImages`.
  8. Resolves explicit primary target UUID:
     - If `in.ExplicitPrimaryNewImageIndex != nil`: validates bounds against `in.AddImages` (`domain.ErrInvalidInput` if out of bounds) and selects that new image's UUID.
     - Else uses `in.ExplicitPrimaryImageID`.
  9. Calls `domain.ResolvePrimaryImageOnUpdate(allRemainingCandidates, explicitPrimaryUUID)` -> error returns `domain.ErrInvalidInput`.
  10. If `in.Audio != nil`, validates audio size (1..25MB -> else `domain.ErrInvalidMedia`) and normalizes via `audioNormalizer.NormalizeToM4A(...)`. Saves new image files & normalized new audio under a fresh key (e.g., `notes/<noteID>/audio-<uuid>.m4a` so old key can be safely deleted AFTER DB commit!).
  11. Calls `notes.Update(ctx, repoInput)` atomically. On DB error, best-effort deletes newly saved files.
  12. After DB commit succeeds, best-effort deletes `removedStorageKeys` (removed images) and previous `meta.Note.AudioStorageKey` (if audio was replaced or removed).
  13. Reloads updated note and returns `NoteDetailDTO`.

- **`SetPrimaryImage(ctx, viewerID, noteID, imageID)`**:
  1. Loads `meta` via `notes.GetByIDWithMeta(ctx, noteID, viewerID)` (`domain.ErrNotFound` if missing).
  2. Non-owner -> `domain.ErrForbidden`.
  3. Calls `notes.SetPrimaryImage(ctx, noteID, imageID)` (`domain.ErrInvalidInput` if `imageID` does not belong to `noteID`).
  4. Reloads and returns `NoteDetailDTO`.

- **`DeleteNote(ctx, viewerID, noteID)`**:
  1. Loads `meta` via `notes.GetByIDWithMeta(ctx, noteID, viewerID)` (`domain.ErrNotFound` if missing).
  2. Non-owner -> `domain.ErrForbidden` (owner can delete from anywhere regardless of location!).
  3. Calls `notes.Delete(ctx, noteID)` which returns all image + audio storage keys.
  4. Best-effort deletes every returned storage key via `mediaStorage.Delete(ctx, key)`.

- **`ListMapNotes(ctx, viewerID, query)`**:
  1. Validates `domain.ValidateBoundingBox(query.Viewport)` and `domain.ValidateCoordinates(query.UserLocation)`.
  2. **Sneaky discovery strictly against `UserLocation`**:
     - Calls `notes.ListNearbySneakyCandidates(ctx, viewerID, query.UserLocation, proximityRadiusMeters)`.
     - For each candidate, computes exact `HaversineMeters(query.UserLocation, noteCoords)` and evaluates `ShouldRecordDiscovery`; if true, calls `notes.UpsertDiscovery(ctx, viewerID, candidate.Note.ID)`.
  3. **Viewport candidates**:
     - Calls `notes.ListMapCandidates(ctx, viewerID, query.Viewport)`.
     - For each candidate, computes `distance = HaversineMeters(query.UserLocation, noteCoords)`.
     - Evaluates `decision := domain.EvaluateNoteAccess(...)` (marking `HasDiscovered = true` if just discovered in step 2 or if `meta.Discovery != nil`).
     - If `decision.ShouldRecordDiscovery` (e.g., if candidate was inside viewport and within proximity), calls `notes.UpsertDiscovery(ctx, viewerID, candidate.Note.ID)`.
     - **Important**: `ListMapNotes` persists sneaky discovery (`UpsertDiscovery`) ONLY — it does NOT call `UpsertUnlock` (`content_unlocked_at` is persisted only when the viewer explicitly opens/reads the note via `GetNote` or streams media via `MediaService`).
     - If `!decision.CanSeeOnMap`: omit from results!
     - Else map to `NotePinDTO`:
       - `DistanceMeters`: `&distance`
       - `IsOwner`: `meta.Note.AuthorID == viewerID`
       - `IsUnlocked`: `decision.CanReadContent`
       - **CRITICAL**: When `IsUnlocked == false`, `Title`, `Description`, `Images`, `Audio`, and `UpdatedAt` MUST all be `nil` (completely absent from JSON!).
       - When `IsUnlocked == true`, populate `Title`, `Description`, `Images` (pointer to non-nil slice), `Audio` (if present), and `UpdatedAt`.
  4. Returns non-nil `[]NotePinDTO`.

- **`ListProfileNotes(ctx, viewerID, targetUserID, viewerLocation)`**:
  1. If `viewerLocation != nil`, validates `domain.ValidateCoordinates(*viewerLocation)`.
  2. Verifies target user exists via `users.GetByID(ctx, targetUserID)` (`domain.ErrNotFound` if missing).
  3. Loads `notes.ListByAuthorWithMeta(ctx, targetUserID, viewerID)`.
  4. For each note, computes `distance` if `viewerLocation != nil`, evaluates `domain.EvaluateNoteAccess(...)`:
     - If `!decision.CanSeeOnProfile`: omit!
     - Maps to `NotePinDTO` respecting the exact Locked Pin DTO rule (if `!decision.CanReadContent`, `IsUnlocked: false` and `Title`/`Description`/`Images`/`Audio`/`UpdatedAt` MUST be `nil`!).
     - **Important**: `ListProfileNotes` is strictly read-only (does NOT persist discovery or unlock).
  5. Returns non-nil `[]NotePinDTO`.

### 6.5 `MediaService` (`media_service.go`)
- **`GetImage(ctx, viewerID, noteID, imageID, viewerLocation)`**:
  1. If `viewerLocation != nil`, validates coordinates.
  2. Loads `meta` via `notes.GetByIDWithMeta(ctx, noteID, viewerID)` (`domain.ErrNotFound` if missing).
  3. Evaluates `decision := domain.EvaluateNoteAccess(...)`:
     - If `!decision.CanSeeOnMap`: return `nil, domain.ErrNotFound`.
     - If `!decision.CanReadContent`: return `nil, domain.ErrNoteLocked` (MUST reject BEFORE opening file!).
  4. Finds `imageID` in `meta.Images` (or `notes.GetImage`); if missing -> `domain.ErrNotFound`.
  5. If `decision.ShouldRecordUnlock`: call `notes.UpsertUnlock(ctx, viewerID, noteID)`; else if `decision.ShouldRecordDiscovery`: call `notes.UpsertDiscovery(ctx, viewerID, noteID)`.
  6. Opens file via `mediaStorage.Open(ctx, img.StorageKey)` and returns `&MediaStream{Reader, MimeType: img.MimeType, SizeBytes: img.SizeBytes}`.
- **`GetAudio(ctx, viewerID, noteID, viewerLocation)`**:
  1. Same authorization & unlock/discovery persistence flow as `GetImage`.
  2. If `meta.Note.AudioStorageKey == nil || *meta.Note.AudioStorageKey == ""` -> `domain.ErrNotFound` (consistent with `NoteDetailDTO`/`NotePinDTO` audio omission).
  3. Opens file via `mediaStorage.Open(ctx, *meta.Note.AudioStorageKey)` and returns `&MediaStream{Reader, MimeType: *meta.Note.AudioMimeType, SizeBytes: *meta.Note.AudioSizeBytes}`.

---

## 7. Middleware & Error Mapping (`internal/middleware`)

### 7.1 `JWTAuth(secret string) fiber.Handler` & `CurrentUserID(c fiber.Ctx)`
- Uses official `github.com/gofiber/contrib/v3/jwt`:
  - `SigningKey: jwtware.SigningKey{JWTAlg: jwt.SigningMethodHS256.Alg(), Key: []byte(secret)}` (pins HS256 to match `AuthService.ParseToken`)
  - `ErrorHandler`: ALWAYS returns HTTP **`401 Unauthorized`** with JSON `ErrorResponse{Error: "unauthorized", Code: "UNAUTHORIZED"}` — including when the `Authorization` header is missing, malformed, expired, or signed with the wrong secret or wrong algorithm!
- `CurrentUserID(c)`:
  - Calls `jwtware.FromContext(c)`. If nil -> `domain.ErrUnauthorized`.
  - Extracts `"sub"` claim (handles both `jwt.MapClaims` and `*jwt.RegisteredClaims`), parses `uuid.Parse(sub)`. Any failure -> `domain.ErrUnauthorized`.

### 7.2 `ErrorHandler(c fiber.Ctx, err error) error`
Always returns JSON `ErrorResponse{"error": "...", "code": "...", "details": ...}`:

| Error Type / Sentinel | HTTP Status | `code` |
|---|---|---|
| `domain.ErrInvalidInput` | `400` | `"INVALID_INPUT"` |
| `domain.ErrImmutableCoordinates` | `400` | `"IMMUTABLE_COORDINATES"` |
| `domain.ErrInvalidMedia` | `400` | `"INVALID_MEDIA"` |
| `validator.ValidationErrors` | `400` | `"INVALID_INPUT"` (with `details` map) |
| `*fiber.BindError` | `400` | `"INVALID_INPUT"` |
| `domain.ErrUnauthorized` | `401` | `"UNAUTHORIZED"` |
| `domain.ErrInvalidCredentials` | `401` | `"INVALID_CREDENTIALS"` |
| `domain.ErrForbidden` | `403` | `"FORBIDDEN"` |
| `domain.ErrNoteLocked` | `403` | `"NOTE_LOCKED"` |
| `domain.ErrNotFound` | `404` | `"NOT_FOUND"` |
| `domain.ErrConflict` | `409` | `"CONFLICT"` |
| `domain.ErrAlreadyFriends` | `409` | `"ALREADY_FRIENDS"` |
| `domain.ErrFriendRequestExists` | `409` | `"FRIEND_REQUEST_EXISTS"` |
| `*fiber.Error` | `fiberErr.Code` | `"HTTP_ERROR"` |
| Any other error | `500` | `"INTERNAL_ERROR"` (`error`: `"internal server error"`) |

---

## 8. HTTP API Contract (`internal/handler` + `internal/server`)

All endpoints live under `/api`. All non-public endpoints require `Authorization: Bearer <token>`.
Invalid UUID path params (`:id`, `:userId`, `:imageId`) MUST return `400 Bad Request` (`INVALID_INPUT`).

### 8.1 Public Endpoints
1. **`GET /api/health`** -> `200 OK` `{"status": "ok"}`
2. **`POST /api/auth/register`** -> `201 Created` `AuthResponse`
   - JSON body: `{"username", "email", "password", "display_name", "bio"}`
   - Errors: `400` invalid input, `409` duplicate username/email.
3. **`POST /api/auth/login`** -> `200 OK` `AuthResponse`
   - JSON body: `{"identifier", "password"}`
   - Errors: `400` invalid/missing body, `401` invalid credentials (`INVALID_CREDENTIALS`).

### 8.2 Users & Profiles (JWT Required)
4. **`GET /api/users/me`** -> `200 OK` `UserProfileDTO` (`is_self: true`, `friendship_status: "none"`, `notes_count` = total own notes).
5. **`PUT /api/users/me`** -> `200 OK` `UserProfileDTO`
   - JSON body: `{"display_name", "bio"}`
   - Errors: `400` invalid input.
6. **`GET /api/users/search?q=<query>`** -> `200 OK` `[]UserSearchResultDTO` (excludes self, case-insensitive, limit 20).
7. **`GET /api/users/:id`** -> `200 OK` `UserProfileDTO`
   - Errors: `400` invalid UUID, `404` user not found.
8. **`GET /api/users/:id/notes`** -> `200 OK` `[]NotePinDTO`
   - Optional query params: `lat`, `lng`. If BOTH provided -> parse & validate; if ONLY ONE provided or non-numeric -> `400 Bad Request`.
   - Excludes `sneaky` and `PRIVATE_TOTAL` for non-owners, excludes `FRIENDS_ONLY` for non-friends. Returns Locked Pin DTO for visible locked notes.
   - Errors: `400` invalid UUID/coords, `404` target user not found.

### 8.3 Friends (JWT Required)
9. **`GET /api/friends`** -> `200 OK` `[]FriendDTO`
10. **`GET /api/friends/requests`** -> `200 OK` `PendingRequestsDTO` (`{"incoming": [...], "outgoing": [...]}`)
11. **`POST /api/friends/requests`** -> `201 Created` `FriendRequestDTO`
    - JSON body: `{"addressee_id": "<uuid>"}`
    - Errors: `400` invalid/self UUID, `404` addressee not found, `409` already friends (`ALREADY_FRIENDS`) or request exists (`FRIEND_REQUEST_EXISTS`).
12. **`POST /api/friends/requests/:id/accept`** -> `200 OK` `FriendRequestDTO`
    - Errors: `400` invalid UUID, `403` not addressee, `404` not found, `409` not pending.
13. **`POST /api/friends/requests/:id/reject`** -> `204 No Content`
    - Allowed for addressee (reject) or requester (cancel).
    - Errors: `400` invalid UUID, `403` unrelated user, `404` not found, `409` not pending.
14. **`DELETE /api/friends/:userId`** -> `204 No Content`
    - Errors: `400` invalid/self UUID, `404` not currently accepted friends.

### 8.4 Notes (JWT Required)
15. **`GET /api/notes/map`** -> `200 OK` `[]NotePinDTO`
    - **Required query params**: `min_lat`, `max_lat`, `min_lng`, `max_lng`, `user_lat`, `user_lng` (missing or non-numeric or invalid bounds/coords -> `400 Bad Request`).
    - Locked pins MUST omit `title`, `description`, `images`, `audio`, `updated_at` completely from JSON.
16. **`POST /api/notes`** -> `201 Created` `NoteDetailDTO`
    - Supports `multipart/form-data` AND `application/json` (for text-only notes without files):
      - `title` (required string, non-empty after trim)
      - `description` (required string, non-empty after trim)
      - `latitude` (required float64 `[-90, 90]`; omitting it in JSON or multipart MUST return `400 INVALID_INPUT` — do NOT default to `0`, though explicit `0` is valid)
      - `longitude` (required float64 `[-180, 180]`; omitting it in JSON or multipart MUST return `400 INVALID_INPUT` — do NOT default to `0`, though explicit `0` is valid)
      - `visibility` (required enum string)
      - `is_sneaky` (optional bool, default `false`; non-boolean multipart value -> `400 INVALID_INPUT`)
      - Multipart file fields:
        - `in_app_image`: optional single image file (`origin = "in_app"`; placed at index `0` in `CreateNoteInput.Images`; providing >1 file under `in_app_image` -> `400 INVALID_INPUT`)
        - `gallery_images`: optional repeated image files (`origin = "gallery"`; placed after `in_app_image` in upload order)
        - `primary_image_index`: optional integer string (0-based index into combined `[in_app_image?, gallery_images...]`; non-integer -> `400 INVALID_INPUT`)
        - `audio`: optional single audio file (normalized via `FFmpegNormalizer` to `.m4a` / `audio/mp4`)
    - Errors: `400` (`INVALID_INPUT` / `INVALID_MEDIA`).
17. **`GET /api/notes/:id`** -> `200 OK` `NoteDetailDTO`
    - Optional query params: `lat`, `lng` (must provide both or neither; partial/invalid -> `400`).
    - Errors: `400` invalid UUID/coords, `403` (`NOTE_LOCKED`) when pin is visible but content is locked, `404` (`NOT_FOUND`) when missing or strictly invisible (`PRIVATE_TOTAL`, non-friend `FRIENDS_ONLY`, undiscovered out-of-range `sneaky`).
18. **`PUT /api/notes/:id`** -> `200 OK` `NoteDetailDTO`
    - Owner only (remote editing allowed without location).
    - Supports `multipart/form-data` AND `application/json`:
      - **Immutability check**: if a non-null `latitude` OR `longitude` field is present in the JSON body (even `0` or equal to the note's existing coordinates) or a non-empty `latitude`/`longitude` field is present in multipart form data, MUST return `400 Bad Request` (`IMMUTABLE_COORDINATES`)!
      - `title` (required string, non-empty after trim)
      - `description` (required string, non-empty after trim)
      - `visibility` (required enum string)
      - `is_sneaky` (optional bool; if omitted, preserves existing value)
      - `remove_image_ids` (optional: repeated form fields or comma-separated UUIDs in multipart; `[]string` in JSON)
      - `in_app_image` (optional new `in_app` image file)
      - `gallery_images` (optional new `gallery` image files)
      - `primary_image_id` (optional UUID string of a remaining existing image)
      - `primary_new_image_index` (optional 0-based int index into newly uploaded `[in_app_image?, gallery_images...]`)
      - `audio` (optional replacement audio file)
      - `remove_audio` (optional bool, default `false`)
    - Errors: `400` (`INVALID_INPUT` / `IMMUTABLE_COORDINATES` / `INVALID_MEDIA`), `403` non-owner, `404` note not found.
19. **`PATCH /api/notes/:id/primary-image`** -> `200 OK` `NoteDetailDTO`
    - Owner only. JSON body: `{"image_id": "<uuid>"}`.
    - Errors: `400` invalid UUID or image does not belong to note, `403` non-owner, `404` note not found.
20. **`DELETE /api/notes/:id`** -> `204 No Content`
    - Owner only (remote deletion allowed without location). Deletes note, DB rows, and stored image/audio files.
    - Errors: `400` invalid UUID, `403` non-owner, `404` note not found.

### 8.5 Authenticated & Authorized Media Streaming (JWT Required)
Media is **NEVER** exposed as static files. Both endpoints enforce `CanReadContent` BEFORE streaming any bytes:
21. **`GET /api/notes/:id/images/:imageId`** -> `200 OK` raw image bytes
    - Optional query params: `lat`, `lng` (both or neither).
    - Response header: `Content-Type: <image.MimeType>`.
    - Errors: `400` invalid UUID/coords, `403` (`NOTE_LOCKED`), `404` (`NOT_FOUND` for missing/invisible note or image not belonging to note).
22. **`GET /api/notes/:id/audio`** -> `200 OK` raw audio bytes
    - Optional query params: `lat`, `lng` (both or neither).
    - Response header: `Content-Type: audio/mp4`.
    - Errors: `400` invalid UUID/coords, `403` (`NOTE_LOCKED`), `404` (`NOT_FOUND` for missing/invisible note or note without audio).

---

## 9. Key Behavioral Edge Cases (Must Pass Tests)
1. **Remote edit & delete**: Owner edits/deletes a `PUBLIC_ONSITE` or `sneaky` note from 10,000 km away (no location sent) -> succeeds.
2. **Coordinate immutability**: Attempting to send `latitude` or `longitude` in `PUT /api/notes/:id` -> `400 IMMUTABLE_COORDINATES` and DB coordinates remain unchanged.
3. **Locked Pin DTO leak prevention**: On `GET /api/notes/map` and `GET /api/users/:id/notes`, a locked note's JSON MUST NOT contain keys `"title"`, `"description"`, `"images"`, `"audio"`, or `"updated_at"`.
4. **Sneaky lifecycle**:
   - Out of range -> absent from map, absent from author profile, `GET /api/notes/:id` returns `404`.
   - Enters proximity on `GET /api/notes/map` -> discovered & persisted in `note_discoveries` (`discovered_at` set, `content_unlocked_at` still NULL).
   - Walks away WITHOUT opening note -> pin STILL appears on map (`is_unlocked: false` for `PUBLIC_ONSITE`/`FRIENDS_ONLY`, `is_unlocked: true` for `PUBLIC_GLOBAL`), STILL hidden on author's profile!
   - Enters proximity and opens `GET /api/notes/:id?lat=...&lng=...` -> `content_unlocked_at` persisted -> walks away -> `GET /api/notes/:id` (even without `lat`/`lng`) and media endpoints STILL return `200 OK`!
5. **Immediate revocation**:
   - Owner deletes previously unlocked note -> `404`.
   - Owner changes previously unlocked note to `PRIVATE_TOTAL` -> `404` immediately (even though `note_discoveries` row still exists!).
   - Unfriending on a previously unlocked `FRIENDS_ONLY` note -> `404` immediately on note detail & media, immediately gone from map and profile!
6. **Primary image transitions**:
   - `in_app` + `gallery` -> `in_app` is primary by default.
   - Only `gallery` (multi-upload) -> first gallery photo (`sort_order` lowest) is primary.
   - Explicit override on create or edit -> switches primary cleanly without violating `uq_note_images_one_primary`.
   - Deleting current primary while other images remain -> deterministically promotes next eligible image (`in_app` lowest `sort_order`, else lowest `sort_order`).
   - Deleting all images -> valid, 0 images left (`"images": []`).
7. **Media authorization**:
   - Unauthenticated request to image/audio -> `401`.
   - Out-of-range locked note image/audio -> `403 NOTE_LOCKED`, zero file bytes leaked.
   - `PRIVATE_TOTAL` or non-friend `FRIENDS_ONLY` image/audio -> `404 NOT_FOUND`.
   - Audio uploaded as `.wav`/`.webm`/`.ogg` -> normalized to valid playable MP4/AAC (`audio/mp4`).
8. **Friendship canonical uniqueness**:
   - User A sends request to User B -> User B sending request back to User A fails with `409 FRIEND_REQUEST_EXISTS` (cannot create inverse duplicate).
   - Self friend request -> `400 INVALID_INPUT`.
   - Requester attempting to accept own outgoing request -> `403 FORBIDDEN`.
