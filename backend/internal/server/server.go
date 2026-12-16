package server

import (
	"airnotes/backend/internal/config"
	"airnotes/backend/internal/handler"
	"airnotes/backend/internal/middleware"
	"airnotes/backend/internal/validation"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/gofiber/fiber/v3/middleware/recover"
)

// Dependencies groups all HTTP handlers wired into the Fiber v3 application.
type Dependencies struct {
	AuthHandler       *handler.AuthHandler
	UserHandler       *handler.UserHandler
	FriendshipHandler *handler.FriendshipHandler
	NoteHandler       *handler.NoteHandler
	MediaHandler      *handler.MediaHandler
}

// NewApp creates and configures the Fiber v3 application with StructValidator, ErrorHandler,
// recover, CORS, and all public + JWT-protected AirNotes API routes.
func NewApp(cfg config.Config, deps Dependencies) *fiber.App {
	app := fiber.New(fiber.Config{
		BodyLimit:       50 * 1024 * 1024, // 50 MB for multi-image + audio note uploads
		StructValidator: validation.NewStructValidator(),
		ErrorHandler:    middleware.ErrorHandler,
	})

	app.Use(recover.New())
	app.Use(cors.New(cors.Config{
		AllowOrigins: cfg.CORSAllowOrigins,
		AllowMethods: []string{
			fiber.MethodGet,
			fiber.MethodPost,
			fiber.MethodPut,
			fiber.MethodPatch,
			fiber.MethodDelete,
			fiber.MethodOptions,
		},
		AllowHeaders: []string{
			"Origin",
			"Content-Type",
			"Accept",
			"Authorization",
		},
	}))

	api := app.Group("/api")

	// Public endpoints
	api.Get("/health", func(c fiber.Ctx) error {
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"status": "ok"})
	})
	api.Post("/auth/register", deps.AuthHandler.Register)
	api.Post("/auth/login", deps.AuthHandler.Login)

	// Protected endpoints (JWT Bearer required), scoped to protected resource groups
	// so unknown /api/* paths return 404 and wrong methods on public auth routes return 405.
	jwtAuth := middleware.JWTAuth(cfg.JWTSecret)

	// Users & Profiles (static routes registered before :id)
	users := api.Group("/users", jwtAuth)
	users.Get("/me", deps.UserHandler.GetMe)
	users.Put("/me", deps.UserHandler.UpdateMe)
	users.Get("/search", deps.UserHandler.SearchUsers)
	users.Get("/:id", deps.UserHandler.GetProfile)
	users.Get("/:id/notes", deps.NoteHandler.ListProfileNotes)

	// Friends (static /requests routes registered before :userId)
	friends := api.Group("/friends", jwtAuth)
	friends.Get("", deps.FriendshipHandler.ListFriends)
	friends.Get("/requests", deps.FriendshipHandler.ListPendingRequests)
	friends.Post("/requests", deps.FriendshipHandler.SendRequest)
	friends.Post("/requests/:id/accept", deps.FriendshipHandler.AcceptRequest)
	friends.Post("/requests/:id/reject", deps.FriendshipHandler.RejectRequest)
	friends.Delete("/:userId", deps.FriendshipHandler.RemoveFriend)

	// Notes & Authorized Media (static /map registered before :id)
	notes := api.Group("/notes", jwtAuth)
	notes.Get("/map", deps.NoteHandler.ListMapNotes)
	notes.Post("", deps.NoteHandler.CreateNote)
	notes.Get("/:id", deps.NoteHandler.GetNote)
	notes.Put("/:id", deps.NoteHandler.UpdateNote)
	notes.Patch("/:id/primary-image", deps.NoteHandler.SetPrimaryImage)
	notes.Delete("/:id", deps.NoteHandler.DeleteNote)
	notes.Get("/:id/images/:imageId", deps.MediaHandler.GetImage)
	notes.Get("/:id/audio", deps.MediaHandler.GetAudio)

	return app
}
