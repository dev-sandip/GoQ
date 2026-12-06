package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/joho/godotenv"
)

// Config contains the settings needed to start the server or run migrations.
type Config struct {
	DatabaseURL string
	RedisURL    string
	HTTPAddr    string
	ServiceName string
}

// loadEnvFile sets defaults for both GoQ and libraries that read the process environment.
// Already exported variables take precedence over values in the file.
func loadEnvFile(path string) error {
	explicit := path != ""
	if !explicit {
		path = ".env"
	}
	err := godotenv.Load(path)
	if err == nil || (!explicit && errors.Is(err, os.ErrNotExist)) {
		return nil
	}
	var pathErr *os.PathError
	if errors.As(err, &pathErr) {
		return fmt.Errorf("load env file: %w", err)
	}
	// Parser errors can include file contents, including credentials.
	return fmt.Errorf("load env file %q: invalid dotenv syntax", path)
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
