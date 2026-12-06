package main

import "errors"

// Config contains the settings needed to start the server or run migrations.
type Config struct {
	DatabaseURL string
	RedisURL    string
	HTTPAddr    string
	ServiceName string
}

// loadConfig reads service-specific settings through the supplied environment lookup.
func loadConfig(getenv func(string) string) (Config, error) {
	cfg := Config{
		DatabaseURL: getenv("DATABASE_URL"),
		RedisURL:    getenv("REDIS_URL"),
		HTTPAddr:    getenv("HTTP_ADDR"),
		ServiceName: getenv("OTEL_SERVICE_NAME"),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = "127.0.0.1:8080"
	}
	if cfg.ServiceName == "" {
		cfg.ServiceName = "goq"
	}
	return cfg, nil
}
