package config

import (
	"fmt"
	"os"
	"strconv"
)

// Config holds runtime settings for the API server.
type Config struct {
	DatabaseURL       string
	JWTSecret         string
	Port              string
	DevMode           bool
	VisionRadius      int
	InteractionRadius int
	MaxAccuracyM      float64
	MaxSpeedMPS       float64
	APKFilePath           string
	TilesDir              string
	BuildRadiusHut        int
	BuildRadiusFarm       int
	BuildRadiusMarket     int
	BuildRadiusWatchtower int
	BuildRadiusOutpost    int
	BuildRadiusMonument   int
}

// Load reads server configuration from environment variables with safe defaults.
func Load() (Config, error) {
	cfg := Config{
		DatabaseURL:           os.Getenv("DATABASE_URL"),
		JWTSecret:             getEnvOrDefault("JWT_SECRET", "dev_only_secret_change_me_32_chars_min"),
		Port:                  getEnvOrDefault("PORT", "8080"),
		DevMode:               getEnvBool("DEV_MODE", false),
		VisionRadius:          getEnvInt("VISION_RADIUS", 1),
		InteractionRadius:     getEnvInt("INTERACTION_RADIUS", 1),
		MaxAccuracyM:          getEnvFloat("MAX_ACCURACY_M", 100.0),
		MaxSpeedMPS:           getEnvFloat("MAX_SPEED_MPS", 35.0),
		APKFilePath:           os.Getenv("APK_FILE_PATH"),
		TilesDir:              os.Getenv("TILES_DIR"),
		BuildRadiusHut:        getEnvInt("BUILD_RADIUS_HUT", 8),
		BuildRadiusFarm:       getEnvInt("BUILD_RADIUS_FARM", 4),
		BuildRadiusMarket:     getEnvInt("BUILD_RADIUS_MARKET", 4),
		BuildRadiusWatchtower: getEnvInt("BUILD_RADIUS_WATCHTOWER", 8),
		BuildRadiusOutpost:    getEnvInt("BUILD_RADIUS_OUTPOST", 12),
		BuildRadiusMonument:   getEnvInt("BUILD_RADIUS_MONUMENT", 25),
	}

	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if len(cfg.JWTSecret) < 16 {
		return Config{}, fmt.Errorf("JWT_SECRET must be at least 16 characters")
	}

	return cfg, nil
}

// BuildRadiusFor returns the configured build-extension radius for a structure kind.
func (c Config) BuildRadiusFor(kind string) int {
	switch kind {
	case "hut":
		if c.BuildRadiusHut > 0 {
			return c.BuildRadiusHut
		}
		return 8
	case "farm":
		if c.BuildRadiusFarm > 0 {
			return c.BuildRadiusFarm
		}
		return 4
	case "market":
		if c.BuildRadiusMarket > 0 {
			return c.BuildRadiusMarket
		}
		return 4
	case "watchtower":
		if c.BuildRadiusWatchtower > 0 {
			return c.BuildRadiusWatchtower
		}
		return 8
	case "outpost":
		if c.BuildRadiusOutpost > 0 {
			return c.BuildRadiusOutpost
		}
		return 12
	case "monument":
		if c.BuildRadiusMonument > 0 {
			return c.BuildRadiusMonument
		}
		return 25
	default:
		return 0
	}
}

func getEnvOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}

func getEnvInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func getEnvFloat(key string, fallback float64) float64 {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return fallback
	}
	return f
}
