package repository_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"airnotes/backend/internal/db"
	"airnotes/backend/internal/domain"
	"airnotes/backend/internal/repository"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	defaultTestDatabaseURL = "postgres://maxigimenez@127.0.0.1:5432/airnotes_test?sslmode=disable"
	// Shared advisory lock key across all test packages touching airnotes_test so `go test ./...`
	// never races on TRUNCATE across packages.
	testDBAdvisoryLockKey int64 = 84729103
)

var testDB *gorm.DB

func TestMain(m *testing.M) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = defaultTestDatabaseURL
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	gormDB, err := db.Connect(ctx, dbURL)
	cancel()
	if err != nil {
		fmt.Fprintf(os.Stderr, "connect test db: %v\n", err)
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

	testDB = gormDB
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

func resetDB(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.TruncateAll(ctx, testDB); err != nil {
		t.Fatalf("TruncateAll failed: %v", err)
	}
}

// seedUser inserts a user directly via GORM so friendship and note repo tests do not depend on PGUserRepository.
func seedUser(t *testing.T, username, email, displayName string) domain.User {
	t.Helper()
	m := repository.UserModel{
		ID:           uuid.New(),
		Username:     username,
		Email:        email,
		PasswordHash: "$2a$10$dummyhashfordatabaseintegrationtests000000000000000000",
		DisplayName:  displayName,
		Bio:          "bio for " + username,
	}
	if err := testDB.Create(&m).Error; err != nil {
		t.Fatalf("seedUser(%s): %v", username, err)
	}
	return domain.User{
		ID:           m.ID,
		Username:     m.Username,
		Email:        m.Email,
		PasswordHash: m.PasswordHash,
		DisplayName:  m.DisplayName,
		Bio:          m.Bio,
		CreatedAt:    m.CreatedAt,
		UpdatedAt:    m.UpdatedAt,
	}
}

// seedAcceptedFriendship inserts an accepted friendship directly via GORM for note repo isolation.
func seedAcceptedFriendship(t *testing.T, requesterID, addresseeID uuid.UUID) {
	t.Helper()
	m := repository.FriendshipModel{
		ID:          uuid.New(),
		RequesterID: requesterID,
		AddresseeID: addresseeID,
		Status:      string(domain.FriendshipStatusAccepted),
	}
	if err := testDB.Create(&m).Error; err != nil {
		t.Fatalf("seedAcceptedFriendship: %v", err)
	}
}

// seedPendingFriendship inserts a pending friendship directly via GORM to ensure pending rows never grant FRIENDS_ONLY access.
func seedPendingFriendship(t *testing.T, requesterID, addresseeID uuid.UUID) {
	t.Helper()
	m := repository.FriendshipModel{
		ID:          uuid.New(),
		RequesterID: requesterID,
		AddresseeID: addresseeID,
		Status:      string(domain.FriendshipStatusPending),
	}
	if err := testDB.Create(&m).Error; err != nil {
		t.Fatalf("seedPendingFriendship: %v", err)
	}
}
