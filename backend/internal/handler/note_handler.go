package handler

import (
	"encoding/json"
	"io"
	"mime/multipart"
	"strconv"
	"strings"

	"airnotes/backend/internal/domain"
	"airnotes/backend/internal/middleware"
	"airnotes/backend/internal/service"
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

// NoteHandler handles note CRUD, primary image selection, map queries, and profile note listing.
type NoteHandler struct {
	notes *service.NoteService
}

// NewNoteHandler constructs a NoteHandler.
func NewNoteHandler(notes *service.NoteService) *NoteHandler {
	return &NoteHandler{notes: notes}
}

type createNoteJSONBody struct {
	Title       string                `json:"title"`
	Description string                `json:"description"`
	Latitude    *float64              `json:"latitude"`
	Longitude   *float64              `json:"longitude"`
	Visibility  domain.NoteVisibility `json:"visibility"`
	IsSneaky    bool                  `json:"is_sneaky"`
}

type updateNoteJSONBody struct {
	Title                string                `json:"title"`
	Description          string                `json:"description"`
	Visibility           domain.NoteVisibility `json:"visibility"`
	IsSneaky             *bool                 `json:"is_sneaky"`
	Latitude             *json.RawMessage      `json:"latitude"`
	Longitude            *json.RawMessage      `json:"longitude"`
	RemoveImageIDs       []string              `json:"remove_image_ids"`
	PrimaryImageID       *string               `json:"primary_image_id"`
	PrimaryNewImageIndex *int                  `json:"primary_new_image_index"`
	RemoveAudio          bool                  `json:"remove_audio"`
}

type setPrimaryImageBody struct {
	ImageID string `json:"image_id" validate:"required"`
}

func isMultipartRequest(c fiber.Ctx) bool {
	ct := strings.ToLower(strings.TrimSpace(c.Get(fiber.HeaderContentType)))
	return strings.HasPrefix(ct, "multipart/form-data")
}

func lookupFormValue(form *multipart.Form, key string) (string, bool) {
	vals := form.Value[key]
	if len(vals) == 0 {
		return "", false
	}
	return vals[0], true
}

func readFileHeaderBytes(fh *multipart.FileHeader) ([]byte, error) {
	f, err := fh.Open()
	if err != nil {
		return nil, domain.ErrInvalidMedia
	}
	defer f.Close()

	data, err := io.ReadAll(f)
	if err != nil {
		return nil, domain.ErrInvalidMedia
	}
	return data, nil
}

func readImageUpload(fh *multipart.FileHeader, origin domain.ImageOrigin) (service.ImageUpload, error) {
	data, err := readFileHeaderBytes(fh)
	if err != nil {
		return service.ImageUpload{}, err
	}
	return service.ImageUpload{
		Filename: fh.Filename,
		Origin:   origin,
		Data:     data,
	}, nil
}

func parseOptionalFormBool(form *multipart.Form, key string) (*bool, error) {
	raw, ok := lookupFormValue(form, key)
	if !ok || strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	parsed, err := strconv.ParseBool(strings.TrimSpace(raw))
	if err != nil {
		return nil, domain.ErrInvalidInput
	}
	return &parsed, nil
}

func parseOptionalFormInt(form *multipart.Form, key string) (*int, error) {
	raw, ok := lookupFormValue(form, key)
	if !ok || strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	parsed, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return nil, domain.ErrInvalidInput
	}
	return &parsed, nil
}

// parseMultipartMedia extracts optional in_app_image (at most 1, index 0), gallery_images, and audio (at most 1).
func parseMultipartMedia(form *multipart.Form) ([]service.ImageUpload, *service.AudioUpload, error) {
	inAppFiles := form.File["in_app_image"]
	if len(inAppFiles) > 1 {
		return nil, nil, domain.ErrInvalidInput
	}
	galleryFiles := form.File["gallery_images"]
	audioFiles := form.File["audio"]
	if len(audioFiles) > 1 {
		return nil, nil, domain.ErrInvalidInput
	}

	images := make([]service.ImageUpload, 0, len(inAppFiles)+len(galleryFiles))
	if len(inAppFiles) == 1 {
		img, err := readImageUpload(inAppFiles[0], domain.ImageOriginInApp)
		if err != nil {
			return nil, nil, err
		}
		images = append(images, img)
	}
	for _, fh := range galleryFiles {
		img, err := readImageUpload(fh, domain.ImageOriginGallery)
		if err != nil {
			return nil, nil, err
		}
		images = append(images, img)
	}

	var audio *service.AudioUpload
	if len(audioFiles) == 1 {
		data, err := readFileHeaderBytes(audioFiles[0])
		if err != nil {
			return nil, nil, err
		}
		audio = &service.AudioUpload{
			Filename: audioFiles[0].Filename,
			Data:     data,
		}
	}

	return images, audio, nil
}

func hasNonNullRawJSON(raw *json.RawMessage) bool {
	if raw == nil {
		return false
	}
	trimmed := strings.TrimSpace(string(*raw))
	return trimmed != "" && trimmed != "null"
}

func hasNonEmptyFormField(form *multipart.Form, key string) bool {
	for _, v := range form.Value[key] {
		if strings.TrimSpace(v) != "" {
			return true
		}
	}
	return false
}

func parseCreateNoteRequest(c fiber.Ctx) (service.CreateNoteInput, error) {
	if isMultipartRequest(c) {
		return parseCreateNoteMultipart(c)
	}
	return parseCreateNoteJSON(c)
}

func parseCreateNoteJSON(c fiber.Ctx) (service.CreateNoteInput, error) {
	var body createNoteJSONBody
	if err := json.Unmarshal(c.Body(), &body); err != nil {
		return service.CreateNoteInput{}, domain.ErrInvalidInput
	}
	// Pointer fields distinguish an explicit 0 coordinate from an omitted field.
	if body.Latitude == nil || body.Longitude == nil {
		return service.CreateNoteInput{}, domain.ErrInvalidInput
	}
	return service.CreateNoteInput{
		Title:       body.Title,
		Description: body.Description,
		Latitude:    *body.Latitude,
		Longitude:   *body.Longitude,
		Visibility:  body.Visibility,
		IsSneaky:    body.IsSneaky,
	}, nil
}

func parseMultipartNoteFields(form *multipart.Form) (title, description string, visibility domain.NoteVisibility) {
	title, _ = lookupFormValue(form, "title")
	description, _ = lookupFormValue(form, "description")
	visRaw, _ := lookupFormValue(form, "visibility")
	return title, description, domain.NoteVisibility(strings.TrimSpace(visRaw))
}

// parseFormUUIDList parses repeated or comma-separated UUID form fields into a slice of UUIDs.
func parseFormUUIDList(form *multipart.Form, key string) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, 0)
	for _, entry := range form.Value[key] {
		for _, part := range strings.Split(entry, ",") {
			if strings.TrimSpace(part) == "" {
				continue
			}
			id, err := parseUUID(part)
			if err != nil {
				return nil, err
			}
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func parseCreateNoteMultipart(c fiber.Ctx) (service.CreateNoteInput, error) {
	form, err := c.MultipartForm()
	if err != nil {
		return service.CreateNoteInput{}, domain.ErrInvalidInput
	}

	title, description, visibility := parseMultipartNoteFields(form)

	latRaw, hasLat := lookupFormValue(form, "latitude")
	lngRaw, hasLng := lookupFormValue(form, "longitude")
	if !hasLat || !hasLng {
		return service.CreateNoteInput{}, domain.ErrInvalidInput
	}
	lat, err := parseFiniteFloat(latRaw)
	if err != nil {
		return service.CreateNoteInput{}, err
	}
	lng, err := parseFiniteFloat(lngRaw)
	if err != nil {
		return service.CreateNoteInput{}, err
	}

	isSneakyPtr, err := parseOptionalFormBool(form, "is_sneaky")
	if err != nil {
		return service.CreateNoteInput{}, err
	}
	isSneaky := isSneakyPtr != nil && *isSneakyPtr

	explicitPrimaryIdx, err := parseOptionalFormInt(form, "primary_image_index")
	if err != nil {
		return service.CreateNoteInput{}, err
	}

	images, audio, err := parseMultipartMedia(form)
	if err != nil {
		return service.CreateNoteInput{}, err
	}

	return service.CreateNoteInput{
		Title:                title,
		Description:          description,
		Latitude:             lat,
		Longitude:            lng,
		Visibility:           visibility,
		IsSneaky:             isSneaky,
		Images:               images,
		ExplicitPrimaryIndex: explicitPrimaryIdx,
		Audio:                audio,
	}, nil
}

func parseUpdateNoteRequest(c fiber.Ctx) (service.UpdateNoteInput, error) {
	if isMultipartRequest(c) {
		return parseUpdateNoteMultipart(c)
	}
	return parseUpdateNoteJSON(c)
}

func parseUpdateNoteJSON(c fiber.Ctx) (service.UpdateNoteInput, error) {
	var body updateNoteJSONBody
	if err := json.Unmarshal(c.Body(), &body); err != nil {
		return service.UpdateNoteInput{}, domain.ErrInvalidInput
	}
	// RawMessage detects any non-null coordinate field (even 0 or unchanged) to enforce coordinate immutability.
	if hasNonNullRawJSON(body.Latitude) || hasNonNullRawJSON(body.Longitude) {
		return service.UpdateNoteInput{}, domain.ErrImmutableCoordinates
	}

	removeIDs := make([]uuid.UUID, 0, len(body.RemoveImageIDs))
	for _, raw := range body.RemoveImageIDs {
		id, err := parseUUID(raw)
		if err != nil {
			return service.UpdateNoteInput{}, err
		}
		removeIDs = append(removeIDs, id)
	}

	var primaryImageID *uuid.UUID
	if body.PrimaryImageID != nil {
		id, err := parseUUID(*body.PrimaryImageID)
		if err != nil {
			return service.UpdateNoteInput{}, err
		}
		primaryImageID = &id
	}

	return service.UpdateNoteInput{
		Title:                        body.Title,
		Description:                  body.Description,
		Visibility:                   body.Visibility,
		IsSneaky:                     body.IsSneaky,
		RemoveImageIDs:               removeIDs,
		ExplicitPrimaryImageID:       primaryImageID,
		ExplicitPrimaryNewImageIndex: body.PrimaryNewImageIndex,
		RemoveAudio:                  body.RemoveAudio,
	}, nil
}

func parseUpdateNoteMultipart(c fiber.Ctx) (service.UpdateNoteInput, error) {
	form, err := c.MultipartForm()
	if err != nil {
		return service.UpdateNoteInput{}, domain.ErrInvalidInput
	}

	if hasNonEmptyFormField(form, "latitude") || hasNonEmptyFormField(form, "longitude") {
		return service.UpdateNoteInput{}, domain.ErrImmutableCoordinates
	}

	title, description, visibility := parseMultipartNoteFields(form)

	isSneaky, err := parseOptionalFormBool(form, "is_sneaky")
	if err != nil {
		return service.UpdateNoteInput{}, err
	}

	removeAudioPtr, err := parseOptionalFormBool(form, "remove_audio")
	if err != nil {
		return service.UpdateNoteInput{}, err
	}
	removeAudio := removeAudioPtr != nil && *removeAudioPtr

	removeIDs, err := parseFormUUIDList(form, "remove_image_ids")
	if err != nil {
		return service.UpdateNoteInput{}, err
	}

	var primaryImageID *uuid.UUID
	if pIDRaw, ok := lookupFormValue(form, "primary_image_id"); ok && strings.TrimSpace(pIDRaw) != "" {
		id, err := parseUUID(pIDRaw)
		if err != nil {
			return service.UpdateNoteInput{}, err
		}
		primaryImageID = &id
	}

	primaryNewIdx, err := parseOptionalFormInt(form, "primary_new_image_index")
	if err != nil {
		return service.UpdateNoteInput{}, err
	}

	addImages, audio, err := parseMultipartMedia(form)
	if err != nil {
		return service.UpdateNoteInput{}, err
	}

	return service.UpdateNoteInput{
		Title:                        title,
		Description:                  description,
		Visibility:                   visibility,
		IsSneaky:                     isSneaky,
		RemoveImageIDs:               removeIDs,
		AddImages:                    addImages,
		ExplicitPrimaryImageID:       primaryImageID,
		ExplicitPrimaryNewImageIndex: primaryNewIdx,
		Audio:                        audio,
		RemoveAudio:                  removeAudio,
	}, nil
}

// CreateNote handles POST /api/notes (JSON or multipart/form-data) and returns 201 Created.
func (h *NoteHandler) CreateNote(c fiber.Ctx) error {
	authorID, err := middleware.CurrentUserID(c)
	if err != nil {
		return err
	}

	in, err := parseCreateNoteRequest(c)
	if err != nil {
		return err
	}

	detail, err := h.notes.CreateNote(c.Context(), authorID, in)
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusCreated).JSON(detail)
}

// GetNote handles GET /api/notes/:id with optional lat/lng proximity query parameters.
func (h *NoteHandler) GetNote(c fiber.Ctx) error {
	viewerID, err := middleware.CurrentUserID(c)
	if err != nil {
		return err
	}

	noteID, err := parseUUIDParam(c, "id")
	if err != nil {
		return err
	}

	loc, err := parseOptionalLocation(c)
	if err != nil {
		return err
	}

	detail, err := h.notes.GetNote(c.Context(), viewerID, noteID, loc)
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusOK).JSON(detail)
}

// UpdateNote handles PUT /api/notes/:id (JSON or multipart/form-data), enforcing coordinate immutability.
func (h *NoteHandler) UpdateNote(c fiber.Ctx) error {
	viewerID, err := middleware.CurrentUserID(c)
	if err != nil {
		return err
	}

	noteID, err := parseUUIDParam(c, "id")
	if err != nil {
		return err
	}

	in, err := parseUpdateNoteRequest(c)
	if err != nil {
		return err
	}

	detail, err := h.notes.UpdateNote(c.Context(), viewerID, noteID, in)
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusOK).JSON(detail)
}

// SetPrimaryImage handles PATCH /api/notes/:id/primary-image to switch the note's primary image.
func (h *NoteHandler) SetPrimaryImage(c fiber.Ctx) error {
	viewerID, err := middleware.CurrentUserID(c)
	if err != nil {
		return err
	}

	noteID, err := parseUUIDParam(c, "id")
	if err != nil {
		return err
	}

	var body setPrimaryImageBody
	if err := c.Bind().JSON(&body); err != nil {
		return err
	}

	imageID, err := parseUUID(body.ImageID)
	if err != nil {
		return err
	}

	detail, err := h.notes.SetPrimaryImage(c.Context(), viewerID, noteID, imageID)
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusOK).JSON(detail)
}

// DeleteNote handles DELETE /api/notes/:id and removes the note and its stored media.
func (h *NoteHandler) DeleteNote(c fiber.Ctx) error {
	viewerID, err := middleware.CurrentUserID(c)
	if err != nil {
		return err
	}

	noteID, err := parseUUIDParam(c, "id")
	if err != nil {
		return err
	}

	if err := h.notes.DeleteNote(c.Context(), viewerID, noteID); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// ListMapNotes handles GET /api/notes/map for a required viewport bounding box and viewer coordinates.
func (h *NoteHandler) ListMapNotes(c fiber.Ctx) error {
	viewerID, err := middleware.CurrentUserID(c)
	if err != nil {
		return err
	}

	queries := c.Queries()
	minLat, err := parseRequiredFloatQuery(queries, "min_lat")
	if err != nil {
		return err
	}
	maxLat, err := parseRequiredFloatQuery(queries, "max_lat")
	if err != nil {
		return err
	}
	minLng, err := parseRequiredFloatQuery(queries, "min_lng")
	if err != nil {
		return err
	}
	maxLng, err := parseRequiredFloatQuery(queries, "max_lng")
	if err != nil {
		return err
	}
	userLat, err := parseRequiredFloatQuery(queries, "user_lat")
	if err != nil {
		return err
	}
	userLng, err := parseRequiredFloatQuery(queries, "user_lng")
	if err != nil {
		return err
	}

	pins, err := h.notes.ListMapNotes(c.Context(), viewerID, service.MapQueryInput{
		Viewport: domain.BoundingBox{
			MinLat: minLat,
			MaxLat: maxLat,
			MinLng: minLng,
			MaxLng: maxLng,
		},
		UserLocation: domain.Coordinates{
			Latitude:  userLat,
			Longitude: userLng,
		},
	})
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusOK).JSON(pins)
}

// ListProfileNotes handles GET /api/users/:id/notes with optional lat/lng query parameters.
func (h *NoteHandler) ListProfileNotes(c fiber.Ctx) error {
	viewerID, err := middleware.CurrentUserID(c)
	if err != nil {
		return err
	}

	targetID, err := parseUUIDParam(c, "id")
	if err != nil {
		return err
	}

	loc, err := parseOptionalLocation(c)
	if err != nil {
		return err
	}

	pins, err := h.notes.ListProfileNotes(c.Context(), viewerID, targetID, loc)
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusOK).JSON(pins)
}
