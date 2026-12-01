package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	Addr            string
	DatabasePath    string
	SessionSecret   string
	AppName         string
	AppURL          string
	CheckInterval   time.Duration
	RequestTimeout  time.Duration
	CookieSecure    bool
	SeedOnStart     bool
}

func Load() Config {
	return Config{
		Addr:           env("FLARE_ADDR", ":8080"),
		DatabasePath:   env("FLARE_DB", "flare.db"),
		SessionSecret:  env("FLARE_SESSION_SECRET", "flare-dev-secret-change-in-production-32b"),
		AppName:        env("FLARE_APP_NAME", "Flare"),
		AppURL:         env("FLARE_APP_URL", "http://localhost:8080"),
		CheckInterval:  envDuration("FLARE_CHECK_INTERVAL", 30*time.Second),
		RequestTimeout: envDuration("FLARE_REQUEST_TIMEOUT", 10*time.Second),
		CookieSecure:   envBool("FLARE_COOKIE_SECURE", false),
		SeedOnStart:    envBool("FLARE_SEED", true),
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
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

func envDuration(key string, fallback time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return fallback
	}
	return d
}
