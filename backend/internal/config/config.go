package config

import (
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	Port            int
	DatabaseURL     string
	RedisURL        string
	JWTSecret       string
	BattleDevMode   bool
	EloKFactor      int
	BattleStateTTL  int
	FrontendOrigin  string
	SessionTTLHours int
}

const (
	defaultPort            = 3001
	defaultEloKFactor      = 32
	defaultSessionTTLHours = 24
)

func Load() (Config, error) {
	cfg := Config{
		Port:            parseInt("PORT", defaultPort),
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		RedisURL:        os.Getenv("REDIS_URL"),
		JWTSecret:       os.Getenv("JWT_SECRET"),
		BattleDevMode:   parseBool("BATTLE_DEV_MODE", true),
		EloKFactor:      parseInt("ELO_K_FACTOR", defaultEloKFactor),
		FrontendOrigin:  parseString("FRONTEND_ORIGIN", "http://localhost:5173"),
		SessionTTLHours: parseInt("SESSION_TTL_HOURS", defaultSessionTTLHours),
	}

	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if cfg.RedisURL == "" {
		return Config{}, fmt.Errorf("REDIS_URL is required")
	}
	if cfg.EloKFactor <= 0 {
		cfg.EloKFactor = defaultEloKFactor
	}
	if cfg.SessionTTLHours <= 0 {
		cfg.SessionTTLHours = defaultSessionTTLHours
	}
	return cfg, nil
}

func parseInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func parseBool(key string, fallback bool) bool {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func parseString(key string, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}
