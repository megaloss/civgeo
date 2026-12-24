package config

import "testing"

func TestLoadRequiresUniqueJWTSecret(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://example")
	for _, secret := range []string{
		"",
		"short",
		"dev_only_secret_change_me_32_chars_min",
		"change_me_in_production_min_32_chars",
		"prefix-change_me-suffix-1234567890",
	} {
		t.Run(secret, func(t *testing.T) {
			t.Setenv("JWT_SECRET", secret)
			t.Setenv("APP_ENV", "production")
			t.Setenv("DEV_MODE", "false")
			if _, err := Load(); err == nil {
				t.Fatalf("Load accepted unsafe JWT secret %q", secret)
			}
		})
	}

	t.Setenv("JWT_SECRET", "6f42c89f0c6a46f4a0f54f0f38f46f0d8f0d48f34f0a4f0c8f0a4f0c8f0a4f0c")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load rejected random-looking secret: %v", err)
	}
	if cfg.DevMode {
		t.Fatal("development mode must default to false")
	}
}

func TestLoadRejectsDevModeOutsideExplicitDevelopment(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://example")
	t.Setenv("JWT_SECRET", "6f42c89f0c6a46f4a0f54f0f38f46f0d8f0d48f34f0a4f0c8f0a4f0c8f0a4f0c")
	t.Setenv("DEV_MODE", "true")
	for _, environment := range []string{"", "production", "staging"} {
		t.Run(environment, func(t *testing.T) {
			if environment == "" {
				t.Setenv("APP_ENV", "")
			} else {
				t.Setenv("APP_ENV", environment)
			}
			if _, err := Load(); err == nil {
				t.Fatalf("Load accepted DEV_MODE with APP_ENV=%q", environment)
			}
		})
	}
	t.Setenv("APP_ENV", "development")
	if _, err := Load(); err != nil {
		t.Fatalf("explicit local development should allow DEV_MODE: %v", err)
	}
}

func TestLoadRejectsInvalidExplicitValues(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://example")
	t.Setenv("JWT_SECRET", "6f42c89f0c6a46f4a0f54f0f38f46f0d8f0d48f34f0a4f0c8f0a4f0c8f0a4f0c")
	t.Setenv("APP_ENV", "production")
	for key, value := range map[string]string{
		"DEV_MODE": "not-a-bool", "MAX_SPEED_MPS": "fast", "MAX_ACCURACY_M": "NaN",
		"VISION_RADIUS": "-1", "INTERACTION_RADIUS": "many",
	} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, value)
			if _, err := Load(); err == nil {
				t.Fatalf("Load accepted %s=%q", key, value)
			}
		})
	}
}
