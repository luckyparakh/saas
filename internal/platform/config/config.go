package config

import (
	"errors"
	"fmt"
	"log/slog"
	"time"
)

const devDBURL = "postgres://pulse:pulse@localhost:5432/"

type Config struct {
	Service         string // billing or monitor
	Env             string //dev or prod
	HTTPAddr        string
	DatabaseURL     string
	LogLevel        slog.Level
	ShutdownTimeout time.Duration
}

func or(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

// Passing getEnv as param makes testing easy, while testing need any fake func can be passed.
// getENv has same signrature as that of os.Getenv
func Load(service, addr string, getenv func(string) string) (Config, error) {
	var errs []error
	c := Config{
		Service:     service,
		HTTPAddr:    or(getenv("HTTP_ADDR"), addr),
		Env:         or(getenv("PULSE_ENV"), "dev"),
		DatabaseURL: getenv("DATABASE_URL"),
	}

	//Validations
	if err := c.LogLevel.UnmarshalText([]byte(or(getenv("LOG_LEVEL"), "info"))); err != nil {
		errs = append(errs, fmt.Errorf("LOG_LEVEL: %w", err))
	}
	d, err := time.ParseDuration(or(getenv("SHUTDOWN_TIMEOUT"), "10s"))
	if err != nil {
		errs = append(errs, fmt.Errorf("SHUTDOWN_TIMEOUT: %w", err))
	}
	c.ShutdownTimeout = d
	switch c.Env {
	case "dev":
		c.DatabaseURL = or(c.DatabaseURL, devDBURL+service)
	case "prod":
		if c.DatabaseURL == "" {
			errs = append(errs, errors.New("DATABASE_URL is required in prod"))
		}
	default:
		errs = append(errs, fmt.Errorf("PULSE_ENV: %q is not dev or prod", c.Env))
	}
	return c, errors.Join(errs...)
}
