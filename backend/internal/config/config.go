package config

import (
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	Port           int
	DatabaseURL    string
	RedisURL       string
	JWTSecret      string
	BattleDevMode  bool
	EloKFactor     int
	BattleStateTTL int
}

const (
	defaultPort       = 3001
	defaultEloKFactor = 32
)

func Load() (Config, error) {
	cfg := Config{
		Port:          parseInt("PORT", defaultPort),
		DatabaseURL:   os.Getenv("DATABASE_URL"),
		RedisURL:      os.Getenv("REDIS_URL"),
		JWTSecret:     os.Getenv("JWT_SECRET"),
		BattleDevMode: parseBool("BATTLE_DEV_MODE", true),
		EloKFactor:    parseInt("ELO_K_FACTOR", defaultEloKFactor),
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
