package service_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"io"
	"sort"
	"strings"
	"sync"
	"time"

	"airnotes/backend/internal/domain"
	"airnotes/backend/internal/repository"
	"airnotes/backend/internal/storage"
	"github.com/google/uuid"
)

// makeValidPNG generates a real 1x1 PNG byte slice that passes http.DetectContentType as image/png.
func makeValidPNG() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

type fakeUserRepo struct {
	mu    sync.Mutex
	users map[uuid.UUID]domain.User
}

func newFakeUserRepo() *fakeUserRepo {
	return &fakeUserRepo{users: make(map[uuid.UUID]domain.User)}
}

func (r *fakeUserRepo) Create(_ context.Context, user *domain.User) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range r.users {
		if strings.EqualFold(existing.Username, user.Username) || strings.EqualFold(existing.Email, user.Email) {
			return domain.ErrConflict
		}
	}
	if user.ID == uuid.Nil {
		user.ID = uuid.New()
	}
	now := time.Now().UTC()
	if user.CreatedAt.IsZero() {
		user.CreatedAt = now
	}
	if user.UpdatedAt.IsZero() {
		user.UpdatedAt = now
	}
	r.users[user.ID] = *user
	return nil
}

func (r *fakeUserRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := u
	return &cp, nil
}

func (r *fakeUserRepo) GetByUsernameOrEmail(_ context.Context, identifier string) (*domain.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, u := range r.users {
		if strings.EqualFold(u.Username, identifier) || strings.EqualFold(u.Email, identifier) {
			cp := u
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (r *fakeUserRepo) UpdateProfile(_ context.Context, id uuid.UUID, displayName, bio string) (*domain.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	u.DisplayName = displayName
	u.Bio = bio
	u.UpdatedAt = time.Now().UTC()
	r.users[id] = u
	cp := u
	return &cp, nil
}

func (r *fakeUserRepo) Search(_ context.Context, query string, excludeUserID uuid.UUID, limit int) ([]domain.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if limit <= 0 {
		limit = 20
	}
	q := strings.ToLower(query)
	var out []domain.User
	for _, u := range r.users {
		if u.ID == excludeUserID {
			continue
		}
		if strings.Contains(strings.ToLower(u.Username), q) || strings.Contains(strings.ToLower(u.DisplayName), q) {
			out = append(out, u)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Username < out[j].Username })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

type fakeFriendshipRepo struct {
	mu          sync.Mutex
	users       *fakeUserRepo
	friendships map[uuid.UUID]domain.Friendship
}

func newFakeFriendshipRepo(users *fakeUserRepo) *fakeFriendshipRepo {
	return &fakeFriendshipRepo{
		users:       users,
		friendships: make(map[uuid.UUID]domain.Friendship),
	}
}

func (r *fakeFriendshipRepo) CreateRequest(_ context.Context, requesterID, addresseeID uuid.UUID) (*domain.Friendship, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, f := range r.friendships {
		if (f.RequesterID == requesterID && f.AddresseeID == addresseeID) ||
			(f.RequesterID == addresseeID && f.AddresseeID == requesterID) {
			return nil, domain.ErrConflict
		}
	}
	now := time.Now().UTC()
	f := domain.Friendship{
		ID:          uuid.New(),
		RequesterID: requesterID,
		AddresseeID: addresseeID,
		Status:      domain.FriendshipStatusPending,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	r.friendships[f.ID] = f
	cp := f
	return &cp, nil
}

func (r *fakeFriendshipRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.Friendship, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	f, ok := r.friendships[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := f
	return &cp, nil
}

func (r *fakeFriendshipRepo) GetBetween(_ context.Context, userA, userB uuid.UUID) (*domain.Friendship, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, f := range r.friendships {
		if (f.RequesterID == userA && f.AddresseeID == userB) ||
			(f.RequesterID == userB && f.AddresseeID == userA) {
			cp := f
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (r *fakeFriendshipRepo) Accept(_ context.Context, id uuid.UUID) (*domain.Friendship, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	f, ok := r.friendships[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	f.Status = domain.FriendshipStatusAccepted
	f.UpdatedAt = time.Now().UTC()
	r.friendships[id] = f
	cp := f
	return &cp, nil
}

func (r *fakeFriendshipRepo) DeleteByID(_ context.Context, id uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.friendships[id]; !ok {
		return domain.ErrNotFound
	}
	delete(r.friendships, id)
	return nil
}

func (r *fakeFriendshipRepo) DeleteBetween(_ context.Context, userA, userB uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, f := range r.friendships {
		if (f.RequesterID == userA && f.AddresseeID == userB) ||
			(f.RequesterID == userB && f.AddresseeID == userA) {
			delete(r.friendships, id)
			return nil
		}
	}
	return domain.ErrNotFound
}

func (r *fakeFriendshipRepo) AreFriends(_ context.Context, userA, userB uuid.UUID) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, f := range r.friendships {
		if f.Status == domain.FriendshipStatusAccepted &&
			((f.RequesterID == userA && f.AddresseeID == userB) || (f.RequesterID == userB && f.AddresseeID == userA)) {
			return true, nil
		}
	}
	return false, nil
}

func (r *fakeFriendshipRepo) CountAccepted(_ context.Context, userID uuid.UUID) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cnt := 0
	for _, f := range r.friendships {
		if f.Status == domain.FriendshipStatusAccepted && (f.RequesterID == userID || f.AddresseeID == userID) {
			cnt++
		}
	}
	return cnt, nil
}

func (r *fakeFriendshipRepo) ListAcceptedFriends(ctx context.Context, userID uuid.UUID) ([]domain.User, error) {
	r.mu.Lock()
	var otherIDs []uuid.UUID
	for _, f := range r.friendships {
		if f.Status != domain.FriendshipStatusAccepted {
			continue
		}
		if f.RequesterID == userID {
			otherIDs = append(otherIDs, f.AddresseeID)
		} else if f.AddresseeID == userID {
			otherIDs = append(otherIDs, f.RequesterID)
		}
	}
	r.mu.Unlock()

	var out []domain.User
	for _, oid := range otherIDs {
		if u, err := r.users.GetByID(ctx, oid); err == nil {
			out = append(out, *u)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Username < out[j].Username })
	return out, nil
}

func (r *fakeFriendshipRepo) ListPendingRequests(ctx context.Context, userID uuid.UUID) ([]repository.PendingFriendshipRecord, error) {
	r.mu.Lock()
	var pending []domain.Friendship
	for _, f := range r.friendships {
		if f.Status == domain.FriendshipStatusPending && (f.RequesterID == userID || f.AddresseeID == userID) {
			pending = append(pending, f)
		}
	}
	r.mu.Unlock()

	sort.Slice(pending, func(i, j int) bool { return pending[i].CreatedAt.After(pending[j].CreatedAt) })
	out := make([]repository.PendingFriendshipRecord, 0, len(pending))
	for _, f := range pending {
		otherID := f.RequesterID
		if f.RequesterID == userID {
			otherID = f.AddresseeID
		}
		u, err := r.users.GetByID(ctx, otherID)
		if err != nil {
			continue
		}
		out = append(out, repository.PendingFriendshipRecord{Friendship: f, OtherUser: *u})
	}
	return out, nil
}

func (r *fakeFriendshipRepo) GetStatusesWithUsers(_ context.Context, viewerID uuid.UUID, targetIDs []uuid.UUID) (map[uuid.UUID]domain.ProfileFriendshipStatus, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(map[uuid.UUID]domain.ProfileFriendshipStatus, len(targetIDs))
	targetSet := make(map[uuid.UUID]bool, len(targetIDs))
	for _, id := range targetIDs {
		targetSet[id] = true
	}
	for _, f := range r.friendships {
		var other uuid.UUID
		var isRequester bool
		if f.RequesterID == viewerID && targetSet[f.AddresseeID] {
			other = f.AddresseeID
			isRequester = true
		} else if f.AddresseeID == viewerID && targetSet[f.RequesterID] {
			other = f.RequesterID
			isRequester = false
		} else {
			continue
		}
		if f.Status == domain.FriendshipStatusAccepted {
			out[other] = domain.ProfileFriendshipAccepted
		} else if isRequester {
			out[other] = domain.ProfileFriendshipPendingSent
		} else {
			out[other] = domain.ProfileFriendshipPendingReceived
		}
	}
	return out, nil
}

type discoveryKey struct {
	userID uuid.UUID
	noteID uuid.UUID
}

type fakeNoteRepo struct {
	mu             sync.Mutex
	users          *fakeUserRepo
	friendships    *fakeFriendshipRepo
	notes          map[uuid.UUID]domain.Note
	images         map[uuid.UUID][]domain.NoteImage
	discoveries    map[discoveryKey]domain.NoteDiscovery
	createErr      error
	updateErr      error
	discoveryCalls int
	unlockCalls    int
}

func newFakeNoteRepo(users *fakeUserRepo, friendships *fakeFriendshipRepo) *fakeNoteRepo {
	return &fakeNoteRepo{
		users:       users,
		friendships: friendships,
		notes:       make(map[uuid.UUID]domain.Note),
		images:      make(map[uuid.UUID][]domain.NoteImage),
		discoveries: make(map[discoveryKey]domain.NoteDiscovery),
	}
}

func (r *fakeNoteRepo) Create(_ context.Context, note *domain.Note, images []domain.NoteImage) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.createErr != nil {
		return r.createErr
	}
	if note.ID == uuid.Nil {
		note.ID = uuid.New()
	}
	now := time.Now().UTC()
	if note.CreatedAt.IsZero() {
		note.CreatedAt = now
	}
	if note.UpdatedAt.IsZero() {
		note.UpdatedAt = now
	}
	r.notes[note.ID] = *note
	copied := make([]domain.NoteImage, len(images))
	for i, img := range images {
		if img.ID == uuid.Nil {
			img.ID = uuid.New()
		}
		if img.NoteID == uuid.Nil {
			img.NoteID = note.ID
		}
		if img.CreatedAt.IsZero() {
			img.CreatedAt = now
		}
		copied[i] = img
	}
	sort.Slice(copied, func(i, j int) bool {
		if copied[i].SortOrder != copied[j].SortOrder {
			return copied[i].SortOrder < copied[j].SortOrder
		}
		return copied[i].CreatedAt.Before(copied[j].CreatedAt)
	})
	r.images[note.ID] = copied
	return nil
}

func (r *fakeNoteRepo) buildMeta(ctx context.Context, note domain.Note, viewerID uuid.UUID) repository.NoteWithMeta {
	author, _ := r.users.GetByID(ctx, note.AuthorID)
	var authorVal domain.User
	if author != nil {
		authorVal = *author
	}
	imgs := append([]domain.NoteImage(nil), r.images[note.ID]...)
	sort.Slice(imgs, func(i, j int) bool {
		if imgs[i].SortOrder != imgs[j].SortOrder {
			return imgs[i].SortOrder < imgs[j].SortOrder
		}
		return imgs[i].CreatedAt.Before(imgs[j].CreatedAt)
	})
	var disc *domain.NoteDiscovery
	if d, ok := r.discoveries[discoveryKey{userID: viewerID, noteID: note.ID}]; ok {
		cp := d
		disc = &cp
	}
	isFriend, _ := r.friendships.AreFriends(ctx, viewerID, note.AuthorID)
	return repository.NoteWithMeta{
		Note:      note,
		Author:    authorVal,
		Images:    imgs,
		Discovery: disc,
		IsFriend:  isFriend,
	}
}

func (r *fakeNoteRepo) GetByIDWithMeta(ctx context.Context, noteID, viewerID uuid.UUID) (*repository.NoteWithMeta, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n, ok := r.notes[noteID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	m := r.buildMeta(ctx, n, viewerID)
	return &m, nil
}

func (r *fakeNoteRepo) Update(_ context.Context, in repository.UpdateNoteRepoInput) ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.updateErr != nil {
		return nil, r.updateErr
	}
	n, ok := r.notes[in.NoteID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	removeSet := make(map[uuid.UUID]bool, len(in.RemoveImageIDs))
	for _, id := range in.RemoveImageIDs {
		removeSet[id] = true
	}
	var kept []domain.NoteImage
	var removedKeys []string
	for _, img := range r.images[in.NoteID] {
		if removeSet[img.ID] {
			removedKeys = append(removedKeys, img.StorageKey)
			continue
		}
		img.IsPrimary = false
		kept = append(kept, img)
	}
	now := time.Now().UTC()
	for _, add := range in.AddImages {
		if add.ID == uuid.Nil {
			add.ID = uuid.New()
		}
		add.NoteID = in.NoteID
		add.IsPrimary = false
		if add.CreatedAt.IsZero() {
			add.CreatedAt = now
		}
		kept = append(kept, add)
	}
	if in.PrimaryImageID != nil {
		found := false
		for i := range kept {
			if kept[i].ID == *in.PrimaryImageID {
				kept[i].IsPrimary = true
				found = true
				break
			}
		}
		if !found {
			return nil, domain.ErrInvalidInput
		}
	}

	n.Title = in.Title
	n.Description = in.Description
	n.Visibility = in.Visibility
	n.IsSneaky = in.IsSneaky
	if in.UpdateAudio {
		n.AudioStorageKey = in.AudioStorageKey
		n.AudioMimeType = in.AudioMimeType
		n.AudioSizeBytes = in.AudioSizeBytes
	}
	n.UpdatedAt = now
	r.notes[in.NoteID] = n
	r.images[in.NoteID] = kept
	return removedKeys, nil
}

func (r *fakeNoteRepo) SetPrimaryImage(_ context.Context, noteID, imageID uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	n, ok := r.notes[noteID]
	if !ok {
		return domain.ErrNotFound
	}
	imgs := r.images[noteID]
	found := false
	for _, img := range imgs {
		if img.ID == imageID {
			found = true
			break
		}
	}
	if !found {
		return domain.ErrInvalidInput
	}
	for i := range imgs {
		imgs[i].IsPrimary = imgs[i].ID == imageID
	}
	n.UpdatedAt = time.Now().UTC()
	r.notes[noteID] = n
	r.images[noteID] = imgs
	return nil
}

func (r *fakeNoteRepo) Delete(_ context.Context, noteID uuid.UUID) ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n, ok := r.notes[noteID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	var keys []string
	for _, img := range r.images[noteID] {
		keys = append(keys, img.StorageKey)
	}
	if n.AudioStorageKey != nil {
		keys = append(keys, *n.AudioStorageKey)
	}
	delete(r.notes, noteID)
	delete(r.images, noteID)
	for k := range r.discoveries {
		if k.noteID == noteID {
			delete(r.discoveries, k)
		}
	}
	return keys, nil
}

func (r *fakeNoteRepo) ListMapCandidates(ctx context.Context, viewerID uuid.UUID, box domain.BoundingBox) ([]repository.NoteWithMeta, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []repository.NoteWithMeta
	for _, n := range r.notes {
		if n.Latitude < box.MinLat || n.Latitude > box.MaxLat || n.Longitude < box.MinLng || n.Longitude > box.MaxLng {
			continue
		}
		isFriend, _ := r.friendships.AreFriends(ctx, viewerID, n.AuthorID)
		allowed := n.AuthorID == viewerID ||
			n.Visibility == domain.VisibilityPublicGlobal ||
			n.Visibility == domain.VisibilityPublicOnsite ||
			(n.Visibility == domain.VisibilityFriendsOnly && isFriend)
		if !allowed {
			continue
		}
		out = append(out, r.buildMeta(ctx, n, viewerID))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Note.CreatedAt.After(out[j].Note.CreatedAt) })
	return out, nil
}

func (r *fakeNoteRepo) ListNearbySneakyCandidates(ctx context.Context, viewerID uuid.UUID, center domain.Coordinates, radiusMeters float64) ([]repository.NoteWithMeta, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []repository.NoteWithMeta
	for _, n := range r.notes {
		if !n.IsSneaky || n.AuthorID == viewerID {
			continue
		}
		if _, discovered := r.discoveries[discoveryKey{userID: viewerID, noteID: n.ID}]; discovered {
			continue
		}
		isFriend, _ := r.friendships.AreFriends(ctx, viewerID, n.AuthorID)
		allowed := n.Visibility == domain.VisibilityPublicGlobal ||
			n.Visibility == domain.VisibilityPublicOnsite ||
			(n.Visibility == domain.VisibilityFriendsOnly && isFriend)
		if !allowed {
			continue
		}
		// Conservative filter covering radiusMeters
		if domain.HaversineMeters(center, domain.Coordinates{Latitude: n.Latitude, Longitude: n.Longitude}) <= radiusMeters*2+1000 {
			out = append(out, r.buildMeta(ctx, n, viewerID))
		}
	}
	return out, nil
}

func (r *fakeNoteRepo) ListByAuthorWithMeta(ctx context.Context, authorID, viewerID uuid.UUID) ([]repository.NoteWithMeta, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	isFriend, _ := r.friendships.AreFriends(ctx, viewerID, authorID)
	var out []repository.NoteWithMeta
	for _, n := range r.notes {
		if n.AuthorID != authorID {
			continue
		}
		if authorID != viewerID {
			if n.IsSneaky {
				continue
			}
			allowed := n.Visibility == domain.VisibilityPublicGlobal ||
				n.Visibility == domain.VisibilityPublicOnsite ||
				(n.Visibility == domain.VisibilityFriendsOnly && isFriend)
			if !allowed {
				continue
			}
		}
		out = append(out, r.buildMeta(ctx, n, viewerID))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Note.CreatedAt.After(out[j].Note.CreatedAt) })
	return out, nil
}

func (r *fakeNoteRepo) CountVisibleForProfile(ctx context.Context, authorID, viewerID uuid.UUID) (int, error) {
	list, err := r.ListByAuthorWithMeta(ctx, authorID, viewerID)
	if err != nil {
		return 0, err
	}
	return len(list), nil
}

func (r *fakeNoteRepo) UpsertDiscovery(_ context.Context, userID, noteID uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.discoveryCalls++
	k := discoveryKey{userID: userID, noteID: noteID}
	if _, exists := r.discoveries[k]; !exists {
		r.discoveries[k] = domain.NoteDiscovery{
			UserID:       userID,
			NoteID:       noteID,
			DiscoveredAt: time.Now().UTC(),
		}
	}
	return nil
}

func (r *fakeNoteRepo) UpsertUnlock(_ context.Context, userID, noteID uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.unlockCalls++
	k := discoveryKey{userID: userID, noteID: noteID}
	now := time.Now().UTC()
	d, exists := r.discoveries[k]
	if !exists {
		r.discoveries[k] = domain.NoteDiscovery{
			UserID:            userID,
			NoteID:            noteID,
			DiscoveredAt:      now,
			ContentUnlockedAt: &now,
		}
		return nil
	}
	if d.ContentUnlockedAt == nil {
		d.ContentUnlockedAt = &now
		r.discoveries[k] = d
	}
	return nil
}

func (r *fakeNoteRepo) GetImage(_ context.Context, noteID, imageID uuid.UUID) (*domain.NoteImage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, img := range r.images[noteID] {
		if img.ID == imageID {
			cp := img
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}

type fakeMediaStorage struct {
	mu          sync.Mutex
	files       map[string][]byte
	openCalls   int
	saveCalls   int
	deleteCalls int
}

func newFakeMediaStorage() *fakeMediaStorage {
	return &fakeMediaStorage{files: make(map[string][]byte)}
}

func (s *fakeMediaStorage) Save(_ context.Context, key string, r io.Reader) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saveCalls++
	data, err := io.ReadAll(r)
	if err != nil {
		return 0, err
	}
	s.files[key] = data
	return int64(len(data)), nil
}

func (s *fakeMediaStorage) Open(_ context.Context, key string) (io.ReadCloser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.openCalls++
	data, ok := s.files[key]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (s *fakeMediaStorage) Delete(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deleteCalls++
	delete(s.files, key)
	return nil
}

type fakeAudioNormalizer struct {
	err error
}

func (n *fakeAudioNormalizer) NormalizeToM4A(_ context.Context, input io.Reader, _ string) (storage.NormalizedAudio, error) {
	if n.err != nil {
		return storage.NormalizedAudio{}, n.err
	}
	if input == nil {
		return storage.NormalizedAudio{}, domain.ErrInvalidMedia
	}
	raw, err := io.ReadAll(input)
	if err != nil || len(raw) == 0 {
		return storage.NormalizedAudio{}, domain.ErrInvalidMedia
	}
	out := append([]byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p'}, raw...)
	return storage.NormalizedAudio{
		Data:      out,
		MimeType:  "audio/mp4",
		Extension: ".m4a",
	}, nil
}
