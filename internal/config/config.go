package config

import (
	"log"
	"os"
	"strconv"
	"time"
)

type Config struct {
	HTTPPort     string
	GRPCPort     string
	MetricsPort  string
	DBDSN        string
	JWTSecret    string
	JWTTTL       time.Duration
	LogLevel     string
	ShutdownWait time.Duration
}

func Load() Config {
	cfg := Config{
		HTTPPort:     envOr("HTTP_PORT", "8080"),
		GRPCPort:     envOr("GRPC_PORT", "3000"),
		MetricsPort:  envOr("METRICS_PORT", "9000"),
		DBDSN:        envOr("DB_DSN", "postgres://postgres:postgres@localhost:5432/pvz?sslmode=disable"),
		JWTSecret:    envOr("JWT_SECRET", "dev-secret"),
		JWTTTL:       time.Hour * 24,
		LogLevel:     envOr("LOG_LEVEL", "info"),
		ShutdownWait: time.Second * 10,
	}
	if ttl := os.Getenv("JWT_TTL"); ttl != "" {
		if d, err := time.ParseDuration(ttl); err == nil {
			cfg.JWTTTL = d
		}
	}
	if v := os.Getenv("SHUTDOWN_WAIT_SECONDS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.ShutdownWait = time.Duration(n) * time.Second
		}
	}
	if cfg.JWTSecret == "" {
		log.Fatal("JWT_SECRET cannot be empty")
	}
	return cfg
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
