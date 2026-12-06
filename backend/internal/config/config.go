// Package config loads the gateway configuration from environment variables.
package config

import (
	"crypto/sha256"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Addr                 string        // GATEWAY_ADDR, e.g. ":8080"; defaults to ":$PORT" (Railway)
	PublicURL            string        // GATEWAY_PUBLIC_URL, used in the virtual cards
	DatabaseURL          string        // DATABASE_URL
	DatabaseSchema       string        // DATABASE_SCHEMA: schema for the gateway's tables; empty uses the user's default (public)
	SecretKey            [32]byte      // derived from GATEWAY_SECRET_KEY; encrypts outbound credentials
	AllowPrivateNetworks bool          // ALLOW_PRIVATE_NETWORKS; true only in development
	RefreshInterval      time.Duration // REFRESH_INTERVAL, e.g. "5m"
	SessionTTL           time.Duration // SESSION_TTL, e.g. "12h"
	CookieSecure         bool          // COOKIE_SECURE
	CallLogRetention     time.Duration // CALL_LOG_RETENTION, e.g. "720h"; 0 keeps everything
	MetricsToken         string        // METRICS_TOKEN: when set, /metrics requires "Authorization: Bearer <token>"
	LogLevel             string        // LOG_LEVEL: debug, info, warn or error
	HealthInterval       time.Duration // HEALTH_CHECK_INTERVAL, e.g. "30s"
	HealthTimeout        time.Duration // HEALTH_CHECK_TIMEOUT, e.g. "5s"
	HealthThreshold      int           // HEALTH_FAILURE_THRESHOLD: failures in a row before a service goes unavailable

	// Admin user created on first start, if no user exists yet.
	BootstrapAdminEmail    string
	BootstrapAdminPassword string
	BootstrapAdminHandle   string
}

func Load() (Config, error) {
	c := Config{
		Addr:                   env("GATEWAY_ADDR", ":"+env("PORT", "8080")),
		PublicURL:              strings.TrimRight(env("GATEWAY_PUBLIC_URL", "http://localhost:8080"), "/"),
		DatabaseURL:            env("DATABASE_URL", "postgres://gateway:gateway@localhost:5432/gateway?sslmode=disable"),
		DatabaseSchema:         os.Getenv("DATABASE_SCHEMA"),
		AllowPrivateNetworks:   envBool("ALLOW_PRIVATE_NETWORKS", false),
		CookieSecure:           envBool("COOKIE_SECURE", false),
		BootstrapAdminEmail:    os.Getenv("BOOTSTRAP_ADMIN_EMAIL"),
		BootstrapAdminPassword: os.Getenv("BOOTSTRAP_ADMIN_PASSWORD"),
		BootstrapAdminHandle:   env("BOOTSTRAP_ADMIN_HANDLE", "admin"),
		MetricsToken:           os.Getenv("METRICS_TOKEN"),
		LogLevel:               env("LOG_LEVEL", "info"),
	}
	var err error
	if c.RefreshInterval, err = time.ParseDuration(env("REFRESH_INTERVAL", "5m")); err != nil {
		return c, fmt.Errorf("REFRESH_INTERVAL: %w", err)
	}
	if c.SessionTTL, err = time.ParseDuration(env("SESSION_TTL", "12h")); err != nil {
		return c, fmt.Errorf("SESSION_TTL: %w", err)
	}
	if c.CallLogRetention, err = time.ParseDuration(env("CALL_LOG_RETENTION", "720h")); err != nil {
		return c, fmt.Errorf("CALL_LOG_RETENTION: %w", err)
	}
	if c.HealthInterval, err = time.ParseDuration(env("HEALTH_CHECK_INTERVAL", "30s")); err != nil || c.HealthInterval < time.Second {
		return c, fmt.Errorf("HEALTH_CHECK_INTERVAL must be a duration of at least 1s")
	}
	if c.HealthTimeout, err = time.ParseDuration(env("HEALTH_CHECK_TIMEOUT", "5s")); err != nil || c.HealthTimeout <= 0 {
		return c, fmt.Errorf("HEALTH_CHECK_TIMEOUT must be a positive duration")
	}
	if c.HealthThreshold, err = strconv.Atoi(env("HEALTH_FAILURE_THRESHOLD", "2")); err != nil || c.HealthThreshold < 1 {
		return c, fmt.Errorf("HEALTH_FAILURE_THRESHOLD must be a positive integer")
	}
	secret := os.Getenv("GATEWAY_SECRET_KEY")
	if len(secret) < 16 {
		return c, fmt.Errorf("GATEWAY_SECRET_KEY must be at least 16 characters long")
	}
	c.SecretKey = sha256.Sum256([]byte(secret))
	return c, nil
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func envBool(k string, def bool) bool {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}
