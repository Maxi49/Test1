package storage_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"math"
	"testing"
	"time"

	"airnotes/backend/internal/domain"
	"airnotes/backend/internal/storage"
)

// generateTestWAV builds a valid 16-bit mono 8000 Hz PCM WAV file with a short 440 Hz tone.
func generateTestWAV(durationSec float64) []byte {
	const (
		sampleRate    = 8000
		numChannels   = 1
		bitsPerSample = 16
	)
	numSamples := int(float64(sampleRate) * durationSec)
	dataSize := numSamples * numChannels * (bitsPerSample / 8)
	byteRate := sampleRate * numChannels * (bitsPerSample / 8)
	blockAlign := numChannels * (bitsPerSample / 8)

	buf := bytes.NewBuffer(make([]byte, 0, 44+dataSize))
	// RIFF chunk descriptor
	buf.WriteString("RIFF")
	_ = binary.Write(buf, binary.LittleEndian, uint32(36+dataSize))
	buf.WriteString("WAVE")
	// fmt sub-chunk
	buf.WriteString("fmt ")
	_ = binary.Write(buf, binary.LittleEndian, uint32(16))            // PCM chunk size
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))             // AudioFormat = 1 (PCM)
	_ = binary.Write(buf, binary.LittleEndian, uint16(numChannels))   // NumChannels
	_ = binary.Write(buf, binary.LittleEndian, uint32(sampleRate))    // SampleRate
	_ = binary.Write(buf, binary.LittleEndian, uint32(byteRate))      // ByteRate
	_ = binary.Write(buf, binary.LittleEndian, uint16(blockAlign))    // BlockAlign
	_ = binary.Write(buf, binary.LittleEndian, uint16(bitsPerSample)) // BitsPerSample
	// data sub-chunk
	buf.WriteString("data")
	_ = binary.Write(buf, binary.LittleEndian, uint32(dataSize))

	for i := 0; i < numSamples; i++ {
		sample := int16(12000 * math.Sin(2*math.Pi*440*float64(i)/float64(sampleRate)))
		_ = binary.Write(buf, binary.LittleEndian, sample)
	}
	return buf.Bytes()
}

func TestFFmpegNormalizer_NormalizeToM4A(t *testing.T) {
	normalizer := storage.NewFFmpegNormalizer("ffmpeg")
	wavBytes := generateTestWAV(0.25)

	t.Run("valid WAV normalizes to valid MP4/AAC (.m4a, audio/mp4)", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		res, err := normalizer.NormalizeToM4A(ctx, bytes.NewReader(wavBytes), "voice-note.wav")
		if err != nil {
			t.Fatalf("NormalizeToM4A failed: %v", err)
		}
		if res.MimeType != "audio/mp4" {
			t.Errorf("MimeType = %q, want %q", res.MimeType, "audio/mp4")
		}
		if res.Extension != ".m4a" {
			t.Errorf("Extension = %q, want %q", res.Extension, ".m4a")
		}
		if len(res.Data) < 16 {
			t.Fatalf("output data too small (%d bytes)", len(res.Data))
		}
		// ISO Base Media File Format (MP4/M4A) begins with a size + "ftyp" box.
		if !bytes.Equal(res.Data[4:8], []byte("ftyp")) {
			t.Errorf("expected MP4 ftyp box at bytes 4..8, got %q", res.Data[4:8])
		}
	})

	t.Run("empty or traversal originalFilename is safely sanitized", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		for _, name := range []string{"", "../../evil.wav", "clip"} {
			res, err := normalizer.NormalizeToM4A(ctx, bytes.NewReader(wavBytes), name)
			if err != nil {
				t.Fatalf("NormalizeToM4A(%q) failed: %v", name, err)
			}
			if res.MimeType != "audio/mp4" || res.Extension != ".m4a" || len(res.Data) < 16 {
				t.Errorf("NormalizeToM4A(%q) returned invalid result: mime=%q ext=%q len=%d", name, res.MimeType, res.Extension, len(res.Data))
			}
		}
	})

	t.Run("nil reader returns ErrInvalidMedia", func(t *testing.T) {
		_, err := normalizer.NormalizeToM4A(context.Background(), nil, "voice.wav")
		if !errors.Is(err, domain.ErrInvalidMedia) {
			t.Errorf("err = %v, want ErrInvalidMedia", err)
		}
	})

	t.Run("empty input returns ErrInvalidMedia", func(t *testing.T) {
		_, err := normalizer.NormalizeToM4A(context.Background(), bytes.NewReader(nil), "empty.wav")
		if !errors.Is(err, domain.ErrInvalidMedia) {
			t.Errorf("err = %v, want ErrInvalidMedia", err)
		}
	})

	t.Run("corrupted non-audio bytes return ErrInvalidMedia", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		_, err := normalizer.NormalizeToM4A(ctx, bytes.NewReader([]byte("definitely not valid audio bytes")), "bad.wav")
		if !errors.Is(err, domain.ErrInvalidMedia) {
			t.Errorf("err = %v, want ErrInvalidMedia", err)
		}
	})

	t.Run("cancelled context returns context.Canceled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		_, err := normalizer.NormalizeToM4A(ctx, bytes.NewReader(wavBytes), "voice.wav")
		if !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v, want context.Canceled", err)
		}
	})
}
