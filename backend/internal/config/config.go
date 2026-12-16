package config

import (
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds runtime configuration loaded from environment variables.
type Config struct {
	Port                  string
	DatabaseURL           string
	JWTSecret             string
	JWTExpiry             time.Duration
	ProximityRadiusMeters float64
	MediaStorageDir       string
	FFmpegPath            string
	CORSAllowOrigins      []string
}

// Load reads configuration from environment variables with safe local defaults.
func Load() Config {
	expiryHours := getEnvInt("JWT_EXPIRY_HOURS", 168)
	if expiryHours <= 0 {
		expiryHours = 168
	}

	proximity := getEnvFloat("PROXIMITY_RADIUS_METERS", 150)
	if proximity <= 0 || math.IsNaN(proximity) || math.IsInf(proximity, 0) {
		proximity = 150
	}

	rawOrigins := getEnvString("CORS_ALLOW_ORIGINS", "*")
	origins := parseCSV(rawOrigins)
	if len(origins) == 0 {
		origins = []string{"*"}
	}

	return Config{
		Port:                  getEnvString("PORT", "8080"),
		DatabaseURL:           getEnvString("DATABASE_URL", "postgres://maxigimenez@127.0.0.1:5432/airnotes_dev?sslmode=disable"),
		JWTSecret:             getEnvString("JWT_SECRET", "airnotes-dev-secret-change-in-production"),
		JWTExpiry:             time.Duration(expiryHours) * time.Hour,
		ProximityRadiusMeters: proximity,
		MediaStorageDir:       getEnvString("MEDIA_STORAGE_DIR", "./data/media"),
		FFmpegPath:            getEnvString("FFMPEG_PATH", "ffmpeg"),
		CORSAllowOrigins:      origins,
	}
}

func getEnvString(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	v, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}
	parsed, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return fallback
	}
	return parsed
}

func getEnvFloat(key string, fallback float64) float64 {
	v, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}
	parsed, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil {
		return fallback
	}
	return parsed
}

func parseCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
