package storage

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"airnotes/backend/internal/domain"
)

// NormalizedAudio holds transcoded audio bytes ready to be stored and served cross-platform.
type NormalizedAudio struct {
	Data      []byte
	MimeType  string // Always "audio/mp4"
	Extension string // Always ".m4a"
}

// AudioNormalizer transcodes uploaded audio into cross-platform MP4/AAC (.m4a) for Android & iOS playback.
type AudioNormalizer interface {
	NormalizeToM4A(ctx context.Context, input io.Reader, originalFilename string) (NormalizedAudio, error)
}

// FFmpegNormalizer implements AudioNormalizer using a local ffmpeg binary.
type FFmpegNormalizer struct {
	ffmpegPath string
}

// NewFFmpegNormalizer creates an FFmpegNormalizer invoking the given ffmpeg binary path (default "ffmpeg").
func NewFFmpegNormalizer(ffmpegPath string) *FFmpegNormalizer {
	return &FFmpegNormalizer{ffmpegPath: ffmpegPath}
}

// sanitizeAudioExt preserves a safe ASCII extension (e.g. ".wav", ".ogg") so ffmpeg format probing has a hint.
func sanitizeAudioExt(filename string) string {
	ext := strings.ToLower(filepath.Ext(filepath.Base(filename)))
	if len(ext) < 2 || len(ext) > 10 || ext[0] != '.' {
		return ""
	}
	for i := 1; i < len(ext); i++ {
		ch := ext[i]
		isLower := ch >= 'a' && ch <= 'z'
		isDigit := ch >= '0' && ch <= '9'
		if !isLower && !isDigit {
			return ""
		}
	}
	return ext
}

// NormalizeToM4A invokes ffmpeg to convert input audio into MP4/AAC (.m4a, audio/mp4).
func (n *FFmpegNormalizer) NormalizeToM4A(ctx context.Context, input io.Reader, originalFilename string) (NormalizedAudio, error) {
	if err := ctx.Err(); err != nil {
		return NormalizedAudio{}, err
	}
	if input == nil {
		return NormalizedAudio{}, domain.ErrInvalidMedia
	}

	raw, err := io.ReadAll(input)
	if err != nil {
		if ctx.Err() != nil {
			return NormalizedAudio{}, ctx.Err()
		}
		return NormalizedAudio{}, domain.ErrInvalidMedia
	}
	if len(raw) == 0 {
		return NormalizedAudio{}, domain.ErrInvalidMedia
	}

	tmpDir, err := os.MkdirTemp("", "airnotes-audio-*")
	if err != nil {
		return NormalizedAudio{}, err
	}
	defer os.RemoveAll(tmpDir)

	inPath := filepath.Join(tmpDir, "input"+sanitizeAudioExt(originalFilename))
	outPath := filepath.Join(tmpDir, "output.m4a")

	if err := os.WriteFile(inPath, raw, 0o600); err != nil {
		return NormalizedAudio{}, err
	}

	bin := strings.TrimSpace(n.ffmpegPath)
	if bin == "" {
		bin = "ffmpeg"
	}

	// Transcode to AAC in an MP4 container with +faststart (moov atom up front) for cross-platform iOS/Android streaming.
	cmd := exec.CommandContext(
		ctx,
		bin,
		"-y",
		"-i", inPath,
		"-vn",
		"-c:a", "aac",
		"-b:a", "128k",
		"-movflags", "+faststart",
		outPath,
	)
	if _, err := cmd.CombinedOutput(); err != nil {
		if ctx.Err() != nil {
			return NormalizedAudio{}, ctx.Err()
		}
		return NormalizedAudio{}, domain.ErrInvalidMedia
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil || len(outBytes) == 0 {
		return NormalizedAudio{}, domain.ErrInvalidMedia
	}

	return NormalizedAudio{
		Data:      outBytes,
		MimeType:  "audio/mp4",
		Extension: ".m4a",
	}, nil
}
