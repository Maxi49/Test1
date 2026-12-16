package handler

import (
	"airnotes/backend/internal/domain"
	"airnotes/backend/internal/middleware"
	"airnotes/backend/internal/service"
	"github.com/gofiber/fiber/v3"
)

// MediaHandler streams authorized note images and audio directly through authenticated endpoints.
type MediaHandler struct {
	media *service.MediaService
}

// NewMediaHandler constructs a MediaHandler.
func NewMediaHandler(media *service.MediaService) *MediaHandler {
	return &MediaHandler{media: media}
}

// sendMediaStream writes the authorized media stream response.
// Do not defer stream.Reader.Close() here: fasthttp's SetBodyStream reads the stream after the handler returns
// and closes any io.Closer automatically once streaming completes.
func sendMediaStream(c fiber.Ctx, stream *service.MediaStream) error {
	if stream == nil || stream.Reader == nil {
		return domain.ErrNotFound
	}
	c.Set(fiber.HeaderContentType, stream.MimeType)
	c.Status(fiber.StatusOK)
	if stream.SizeBytes > 0 {
		return c.SendStream(stream.Reader, int(stream.SizeBytes))
	}
	return c.SendStream(stream.Reader)
}

// GetImage handles GET /api/notes/:id/images/:imageId and streams the image only if content read is authorized.
func (h *MediaHandler) GetImage(c fiber.Ctx) error {
	viewerID, err := middleware.CurrentUserID(c)
	if err != nil {
		return err
	}

	noteID, err := parseUUIDParam(c, "id")
	if err != nil {
		return err
	}

	imageID, err := parseUUIDParam(c, "imageId")
	if err != nil {
		return err
	}

	loc, err := parseOptionalLocation(c)
	if err != nil {
		return err
	}

	stream, err := h.media.GetImage(c.Context(), viewerID, noteID, imageID, loc)
	if err != nil {
		return err
	}
	return sendMediaStream(c, stream)
}

// GetAudio handles GET /api/notes/:id/audio and streams the normalized audio only if content read is authorized.
func (h *MediaHandler) GetAudio(c fiber.Ctx) error {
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

	stream, err := h.media.GetAudio(c.Context(), viewerID, noteID, loc)
	if err != nil {
		return err
	}
	return sendMediaStream(c, stream)
}
