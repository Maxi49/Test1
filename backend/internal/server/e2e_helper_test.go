package server_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"airnotes/backend/internal/config"
	"airnotes/backend/internal/db"
	"airnotes/backend/internal/handler"
	"airnotes/backend/internal/middleware"
	"airnotes/backend/internal/repository"
	"airnotes/backend/internal/server"
	"airnotes/backend/internal/service"
	"airnotes/backend/internal/storage"
	"github.com/gofiber/fiber/v3"
	"gorm.io/gorm"
)

const (
	defaultTestDatabaseURL       = "postgres://maxigimenez@127.0.0.1:5432/airnotes_test?sslmode=disable"
	testDBAdvisoryLockKey  int64 = 84729103
	testJWTSecret                = "e2e-test-jwt-secret-key"
)

var sharedTestDB *gorm.DB

func TestMain(m *testing.M) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = defaultTestDatabaseURL
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	gormDB, err := db.Connect(ctx, dbURL)
	cancel()
	if err != nil {
		fmt.Fprintf(os.Stderr, "connect e2e test db: %v\n", err)
		os.Exit(1)
	}

	sqlDB, err := gormDB.DB()
	if err != nil {
		fmt.Fprintf(os.Stderr, "extract sql.DB: %v\n", err)
		_ = db.Close(gormDB)
		os.Exit(1)
	}

	lockCtx, lockCancel := context.WithTimeout(context.Background(), 60*time.Second)
	lockConn, err := sqlDB.Conn(lockCtx)
	if err != nil {
		lockCancel()
		fmt.Fprintf(os.Stderr, "acquire lock conn: %v\n", err)
		_ = db.Close(gormDB)
		os.Exit(1)
	}
	if _, err := lockConn.ExecContext(lockCtx, "SELECT pg_advisory_lock($1)", testDBAdvisoryLockKey); err != nil {
		lockCancel()
		_ = lockConn.Close()
		fmt.Fprintf(os.Stderr, "acquire advisory lock: %v\n", err)
		_ = db.Close(gormDB)
		os.Exit(1)
	}
	lockCancel()

	migCtx, migCancel := context.WithTimeout(context.Background(), 30*time.Second)
	err = db.RunMigrations(migCtx, gormDB)
	migCancel()
	if err != nil {
		releaseLock(lockConn)
		_ = db.Close(gormDB)
		fmt.Fprintf(os.Stderr, "run migrations: %v\n", err)
		os.Exit(1)
	}

	sharedTestDB = gormDB
	code := m.Run()

	releaseLock(lockConn)
	_ = db.Close(gormDB)
	os.Exit(code)
}

func releaseLock(conn *sql.Conn) {
	if conn == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _ = conn.ExecContext(ctx, "SELECT pg_advisory_unlock($1)", testDBAdvisoryLockKey)
	_ = conn.Close()
}

type testEnv struct {
	app       *fiber.App
	mediaDir  string
	jwtSecret string
	db        *gorm.DB
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.TruncateAll(ctx, sharedTestDB); err != nil {
		t.Fatalf("TruncateAll failed: %v", err)
	}

	mediaDir := t.TempDir()
	cfg := config.Config{
		Port:                  "0",
		JWTSecret:             testJWTSecret,
		JWTExpiry:             24 * time.Hour,
		ProximityRadiusMeters: 150,
		MediaStorageDir:       mediaDir,
		FFmpegPath:            "ffmpeg",
		CORSAllowOrigins:      []string{"*"},
	}

	mediaStorage := storage.NewLocalStorage(mediaDir)
	audioNormalizer := storage.NewFFmpegNormalizer(cfg.FFmpegPath)

	userRepo := repository.NewPGUserRepository(sharedTestDB)
	friendshipRepo := repository.NewPGFriendshipRepository(sharedTestDB)
	noteRepo := repository.NewPGNoteRepository(sharedTestDB)

	authSvc := service.NewAuthService(userRepo, cfg.JWTSecret, cfg.JWTExpiry)
	userSvc := service.NewUserService(userRepo, friendshipRepo, noteRepo)
	friendshipSvc := service.NewFriendshipService(userRepo, friendshipRepo)
	noteSvc := service.NewNoteService(noteRepo, userRepo, mediaStorage, audioNormalizer, cfg.ProximityRadiusMeters)
	mediaSvc := service.NewMediaService(noteRepo, mediaStorage, cfg.ProximityRadiusMeters)

	app := server.NewApp(cfg, server.Dependencies{
		AuthHandler:       handler.NewAuthHandler(authSvc),
		UserHandler:       handler.NewUserHandler(userSvc),
		FriendshipHandler: handler.NewFriendshipHandler(friendshipSvc),
		NoteHandler:       handler.NewNoteHandler(noteSvc),
		MediaHandler:      handler.NewMediaHandler(mediaSvc),
	})

	return &testEnv{
		app:       app,
		mediaDir:  mediaDir,
		jwtSecret: cfg.JWTSecret,
		db:        sharedTestDB,
	}
}

func (e *testEnv) doJSON(t *testing.T, method, path, token string, body any) *http.Response {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request body: %v", err)
		}
		r = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, r)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := e.app.Test(req, fiber.TestConfig{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("app.Test(%s %s): %v", method, path, err)
	}
	return resp
}

type multipartFile struct {
	FieldName string
	FileName  string
	Data      []byte
}

func (e *testEnv) doMultipart(t *testing.T, method, path, token string, fields map[string][]string, files []multipartFile) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, vals := range fields {
		for _, v := range vals {
			if err := w.WriteField(k, v); err != nil {
				t.Fatalf("WriteField(%s): %v", k, err)
			}
		}
	}
	for _, f := range files {
		part, err := w.CreateFormFile(f.FieldName, f.FileName)
		if err != nil {
			t.Fatalf("CreateFormFile(%s): %v", f.FieldName, err)
		}
		if _, err := part.Write(f.Data); err != nil {
			t.Fatalf("write file %s: %v", f.FileName, err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	// Longer timeout for multipart requests that invoke ffmpeg audio normalization.
	resp, err := e.app.Test(req, fiber.TestConfig{Timeout: 15 * time.Second})
	if err != nil {
		t.Fatalf("app.Test multipart(%s %s): %v", method, path, err)
	}
	return resp
}

func (e *testEnv) registerUser(t *testing.T, username, email, password, displayName string) service.AuthResponse {
	t.Helper()
	resp := e.doJSON(t, http.MethodPost, "/api/auth/register", "", map[string]any{
		"username":     username,
		"email":        email,
		"password":     password,
		"display_name": displayName,
		"bio":          "bio of " + username,
	})
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		raw, _ := io.ReadAll(resp.Body)
		t.Fatalf("registerUser(%s) status=%d body=%s", username, resp.StatusCode, raw)
	}
	var out service.AuthResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode AuthResponse: %v", err)
	}
	return out
}

func decodeJSON[T any](t *testing.T, resp *http.Response) T {
	t.Helper()
	var out T
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal %T from %q: %v", out, string(raw), err)
	}
	return out
}

func assertErrorResponse(t *testing.T, resp *http.Response, wantStatus int, wantCode string) {
	t.Helper()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != wantStatus {
		t.Fatalf("status = %d, want %d (body=%s)", resp.StatusCode, wantStatus, string(raw))
	}
	var errResp middleware.ErrorResponse
	if err := json.Unmarshal(raw, &errResp); err != nil {
		t.Fatalf("unmarshal ErrorResponse from %q: %v", string(raw), err)
	}
	if errResp.Code != wantCode {
		t.Errorf("error code = %q, want %q (body=%s)", errResp.Code, wantCode, string(raw))
	}
}

func makePNG(r, g, b uint8) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	c := color.RGBA{R: r, G: g, B: b, A: 255}
	img.Set(0, 0, c)
	img.Set(1, 0, c)
	img.Set(0, 1, c)
	img.Set(1, 1, c)
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func makeWAV(durationSec float64) []byte {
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
	buf.WriteString("RIFF")
	_ = binary.Write(buf, binary.LittleEndian, uint32(36+dataSize))
	buf.WriteString("WAVE")
	buf.WriteString("fmt ")
	_ = binary.Write(buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(buf, binary.LittleEndian, uint16(numChannels))
	_ = binary.Write(buf, binary.LittleEndian, uint32(sampleRate))
	_ = binary.Write(buf, binary.LittleEndian, uint32(byteRate))
	_ = binary.Write(buf, binary.LittleEndian, uint16(blockAlign))
	_ = binary.Write(buf, binary.LittleEndian, uint16(bitsPerSample))
	buf.WriteString("data")
	_ = binary.Write(buf, binary.LittleEndian, uint32(dataSize))

	for i := 0; i < numSamples; i++ {
		sample := int16(10000 * math.Sin(2*math.Pi*440*float64(i)/float64(sampleRate)))
		_ = binary.Write(buf, binary.LittleEndian, sample)
	}
	return buf.Bytes()
}
