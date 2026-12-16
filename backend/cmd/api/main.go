package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"airnotes/backend/internal/config"
	"airnotes/backend/internal/db"
	"airnotes/backend/internal/handler"
	"airnotes/backend/internal/repository"
	"airnotes/backend/internal/server"
	"airnotes/backend/internal/service"
	"airnotes/backend/internal/storage"
	"github.com/gofiber/fiber/v3"
)

func main() {
	cfg := config.Load()

	startupCtx, cancelStartup := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancelStartup()

	gormDB, err := db.Connect(startupCtx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("connect database: %v", err)
	}
	defer func() {
		if closeErr := db.Close(gormDB); closeErr != nil {
			log.Printf("close database: %v", closeErr)
		}
	}()

	if err := db.RunMigrations(startupCtx, gormDB); err != nil {
		log.Fatalf("run migrations: %v", err)
	}

	mediaStorage := storage.NewLocalStorage(cfg.MediaStorageDir)
	audioNormalizer := storage.NewFFmpegNormalizer(cfg.FFmpegPath)

	userRepo := repository.NewPGUserRepository(gormDB)
	friendshipRepo := repository.NewPGFriendshipRepository(gormDB)
	noteRepo := repository.NewPGNoteRepository(gormDB)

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

	sigCtx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()

	log.Printf("AirNotes API listening on :%s", cfg.Port)
	if err := app.Listen(":"+cfg.Port, fiber.ListenConfig{
		GracefulContext: sigCtx,
		ShutdownTimeout: 10 * time.Second,
	}); err != nil {
		log.Fatalf("listen: %v", err)
	}
}
