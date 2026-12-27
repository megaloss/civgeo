package config

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
)

// Config holds runtime settings for the API server.
type Config struct {
	DatabaseURL           string
	JWTSecret             string
	Port                  string
	DevMode               bool
	VisionRadius          int
	InteractionRadius     int
	MaxAccuracyM          float64
	MaxSpeedMPS           float64
	APKFilePath           string
	TilesDir              string
	SeasonTheme           string
	SeasonTilesDir        string
	FeedbackDir           string
	FeedbackAllowedUsers  []string
	BuildRadiusHut        int
	BuildRadiusFarm       int
	BuildRadiusMarket     int
	BuildRadiusWatchtower int
	BuildRadiusOutpost    int
	BuildRadiusMonument   int
}

// Load reads server configuration from environment variables with safe defaults.
// Invalid explicit values fail startup instead of silently weakening validation.
func Load() (Config, error) {
	var err error
	cfg := Config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		JWTSecret:   os.Getenv("JWT_SECRET"),
		Port:        getEnvOrDefault("PORT", "8080"),
		APKFilePath:    os.Getenv("APK_FILE_PATH"),
		TilesDir:       os.Getenv("TILES_DIR"),
		SeasonTheme:    strings.ToLower(strings.TrimSpace(os.Getenv("SEASON_THEME"))),
		SeasonTilesDir: strings.TrimSpace(os.Getenv("SEASON_TILES_DIR")),
		FeedbackDir:    strings.TrimSpace(os.Getenv("FEEDBACK_DIR")),
	}
	if rawUsers, ok := os.LookupEnv("FEEDBACK_ALLOWED_USERS"); ok {
		cfg.FeedbackAllowedUsers = parseCSVList(rawUsers)
	} else {
		cfg.FeedbackAllowedUsers = parseCSVList("yurick,Mikhail,Tom,Serge")
	}
	if cfg.DevMode, err = getEnvBool("DEV_MODE", false); err != nil {
		return Config{}, err
	}
	if cfg.VisionRadius, err = getEnvInt("VISION_RADIUS", 1); err != nil {
		return Config{}, err
	}
	if cfg.InteractionRadius, err = getEnvInt("INTERACTION_RADIUS", 1); err != nil {
		return Config{}, err
	}
	if cfg.MaxAccuracyM, err = getEnvFloat("MAX_ACCURACY_M", 100.0); err != nil {
		return Config{}, err
	}
	if cfg.MaxSpeedMPS, err = getEnvFloat("MAX_SPEED_MPS", 35.0); err != nil {
		return Config{}, err
	}
	if cfg.BuildRadiusHut, err = getEnvInt("BUILD_RADIUS_HUT", 8); err != nil {
		return Config{}, err
	}
	if cfg.BuildRadiusFarm, err = getEnvInt("BUILD_RADIUS_FARM", 4); err != nil {
		return Config{}, err
	}
	if cfg.BuildRadiusMarket, err = getEnvInt("BUILD_RADIUS_MARKET", 4); err != nil {
		return Config{}, err
	}
	if cfg.BuildRadiusWatchtower, err = getEnvInt("BUILD_RADIUS_WATCHTOWER", 8); err != nil {
		return Config{}, err
	}
	if cfg.BuildRadiusOutpost, err = getEnvInt("BUILD_RADIUS_OUTPOST", 12); err != nil {
		return Config{}, err
	}
	if cfg.BuildRadiusMonument, err = getEnvInt("BUILD_RADIUS_MONUMENT", 25); err != nil {
		return Config{}, err
	}

	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if err := validateJWTSecret(cfg.JWTSecret); err != nil {
		return Config{}, err
	}
	appEnv := strings.ToLower(strings.TrimSpace(getEnvOrDefault("APP_ENV", "production")))
	if appEnv != "development" && cfg.DevMode {
		return Config{}, fmt.Errorf("DEV_MODE requires APP_ENV=development")
	}
	if cfg.MaxAccuracyM <= 0 || math.IsNaN(cfg.MaxAccuracyM) || math.IsInf(cfg.MaxAccuracyM, 0) {
		return Config{}, fmt.Errorf("MAX_ACCURACY_M must be a finite positive number")
	}
	if cfg.MaxSpeedMPS <= 0 || math.IsNaN(cfg.MaxSpeedMPS) || math.IsInf(cfg.MaxSpeedMPS, 0) {
		return Config{}, fmt.Errorf("MAX_SPEED_MPS must be a finite positive number")
	}
	for name, value := range map[string]int{
		"VISION_RADIUS": cfg.VisionRadius, "INTERACTION_RADIUS": cfg.InteractionRadius,
		"BUILD_RADIUS_HUT": cfg.BuildRadiusHut, "BUILD_RADIUS_FARM": cfg.BuildRadiusFarm,
		"BUILD_RADIUS_MARKET": cfg.BuildRadiusMarket, "BUILD_RADIUS_WATCHTOWER": cfg.BuildRadiusWatchtower,
		"BUILD_RADIUS_OUTPOST": cfg.BuildRadiusOutpost, "BUILD_RADIUS_MONUMENT": cfg.BuildRadiusMonument,
	} {
		if value < 0 {
			return Config{}, fmt.Errorf("%s must not be negative", name)
		}
	}
	return cfg, nil
}

func validateJWTSecret(secret string) error {
	if len(secret) < 32 {
		return fmt.Errorf("JWT_SECRET is required and must be at least 32 characters")
	}
	if strings.TrimSpace(secret) != secret {
		return fmt.Errorf("JWT_SECRET must not contain leading or trailing whitespace")
	}
	lower := strings.ToLower(secret)
	knownDefaults := map[string]struct{}{
		"dev_only_secret_change_me_32_chars_min": {},
		"change_me_in_production_min_32_chars":   {},
		"change_me_in_production":                {},
		"changeme":                               {},
	}
	if _, known := knownDefaults[lower]; known || strings.Contains(lower, "change_me") || strings.Contains(lower, "change-me") || strings.Contains(lower, "dev_only") {
		return fmt.Errorf("JWT_SECRET must be a unique cryptographically random value, not a known default")
	}
	return nil
}

// IsFeedbackAllowed reports whether feedback storage is configured and username is allowlisted.
func (c Config) IsFeedbackAllowed(username string) bool {
	if strings.TrimSpace(c.FeedbackDir) == "" {
		return false
	}
	u := strings.ToLower(strings.TrimSpace(username))
	if u == "" {
		return false
	}
	for _, allowed := range c.FeedbackAllowedUsers {
		if strings.ToLower(strings.TrimSpace(allowed)) == u {
			return true
		}
	}
	return false
}

func parseCSVList(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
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
	case "workshop":
		return 4
	case "warehouse":
		return 4
	case "academy":
		return 6
	case "harbor":
		return 5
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

func getEnvBool(key string, fallback bool) (bool, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("%s must be a boolean: %w", key, err)
	}
	return b, nil
}

func getEnvInt(key string, fallback int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer: %w", key, err)
	}
	return n, nil
}

func getEnvFloat(key string, fallback float64) (float64, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0, fmt.Errorf("%s must be a number: %w", key, err)
	}
	return f, nil
}
