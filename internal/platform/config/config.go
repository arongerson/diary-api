package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	App      AppConfig
	Database DatabaseConfig
	Auth     AuthConfig
}

type AppConfig struct {
	Name        string
	Environment string
	Port        int
}

type DatabaseConfig struct {
	Host            string
	Port            int
	Name            string
	User            string
	Password        string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
	ConnMaxIdleTime time.Duration
}

type AuthConfig struct {
	JWTSecret       string
	JWTIssuer       string
	JWTAudience     string
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
}

func Load() (Config, error) {
	// Environment variables take precedence over .env.
	if err := godotenv.Load(); err != nil && !os.IsNotExist(err) {
		return Config{}, fmt.Errorf("load .env: %w", err)
	}

	cfg := Config{
		App: AppConfig{
			Name:        getEnv("APP_NAME", "diary-api"),
			Environment: getEnv("APP_ENV", "development"),
		},
		Database: DatabaseConfig{
			Host:     getEnv("DB_HOST", "127.0.0.1"),
			Name:     getEnv("DB_NAME", "diary_db"),
			User:     getEnv("DB_USER", "diary_user"),
			Password: os.Getenv("DB_PASSWORD"),
		},
	}

	var err error

	if cfg.App.Port, err = getInt("APP_PORT", 8080); err != nil {
		return Config{}, err
	}

	if cfg.Database.Port, err = getInt("DB_PORT", 3307); err != nil {
		return Config{}, err
	}

	if cfg.Database.MaxOpenConns, err = getInt("DB_MAX_OPEN_CONNS", 20); err != nil {
		return Config{}, err
	}

	if cfg.Database.MaxIdleConns, err = getInt("DB_MAX_IDLE_CONNS", 5); err != nil {
		return Config{}, err
	}

	if cfg.Database.ConnMaxLifetime, err = getDuration("DB_CONN_MAX_LIFETIME", 5*time.Minute); err != nil {
		return Config{}, err
	}

	if cfg.Database.ConnMaxIdleTime, err = getDuration("DB_CONN_MAX_IDLE_TIME", 2*time.Minute); err != nil {
		return Config{}, err
	}

	cfg.Auth.JWTSecret = os.Getenv("JWT_SECRET")
	cfg.Auth.JWTIssuer = getEnv("JWT_ISSUER", "diary-api")
	cfg.Auth.JWTAudience = getEnv("JWT_AUDIENCE", "diary-client")

	cfg.Auth.AccessTokenTTL, err = getDuration(
		"JWT_ACCESS_TOKEN_TTL",
		15*time.Minute,
	)

	if err != nil {
		return Config{}, err
	}
	cfg.Auth.RefreshTokenTTL, err = getDuration(
		"AUTH_REFRESH_TOKEN_TTL",
		30*24*time.Hour,
	)

	if err != nil {
		return Config{}, err
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func (c Config) Validate() error {
	if c.App.Port < 1 || c.App.Port > 65535 {
		return fmt.Errorf("invalid APP_PORT")
	}

	if c.Database.Port < 1 || c.Database.Port > 65535 {
		return fmt.Errorf("invalid DB_PORT")
	}

	if c.Database.Password == "" {
		return fmt.Errorf("DB_PASSWORD is required")
	}

	if c.Database.MaxOpenConns < 1 {
		return fmt.Errorf("DB_MAX_OPEN_CONNS must be positive")
	}

	if c.Database.MaxIdleConns < 0 ||
		c.Database.MaxIdleConns > c.Database.MaxOpenConns {
		return fmt.Errorf("invalid DB_MAX_IDLE_CONNS")
	}

	if c.Database.ConnMaxLifetime < 0 ||
		c.Database.ConnMaxIdleTime < 0 {
		return fmt.Errorf("invalid database connection duration")
	}

	if len(c.Auth.JWTSecret) < 32 {
		return fmt.Errorf("JWT_SECRET must be at least 32 bytes")
	}

	if c.Auth.JWTIssuer == "" || c.Auth.JWTAudience == "" {
		return fmt.Errorf("JWT issuer and audience are required")
	}

	if c.Auth.AccessTokenTTL <= 0 ||
		c.Auth.AccessTokenTTL > time.Hour {
		return fmt.Errorf("invalid JWT_ACCESS_TOKEN_TTL")
	}

	if c.Auth.RefreshTokenTTL <= c.Auth.AccessTokenTTL {
		return errors.New(
			"refresh token TTL must exceed access token TTL",
		)
	}

	if c.Auth.RefreshTokenTTL > 90*24*time.Hour {
		return errors.New(
			"refresh token TTL must not exceed 90 days",
		)
	}

	return nil
}

func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}

	return fallback
}

func getInt(key string, fallback int) (int, error) {
	value, exists := os.LookupEnv(key)
	if !exists {
		return fallback, nil
	}

	result, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer: %w", key, err)
	}

	return result, nil
}

func getDuration(key string, fallback time.Duration) (time.Duration, error) {
	value, exists := os.LookupEnv(key)
	if !exists {
		return fallback, nil
	}

	result, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be a duration: %w", key, err)
	}

	return result, nil
}
