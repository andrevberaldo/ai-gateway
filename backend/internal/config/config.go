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
	SecretKey            [32]byte      // derived from GATEWAY_SECRET_KEY; encrypts outbound credentials
	AllowPrivateNetworks bool          // ALLOW_PRIVATE_NETWORKS; true only in development
	RefreshInterval      time.Duration // REFRESH_INTERVAL, e.g. "5m"
	SessionTTL           time.Duration // SESSION_TTL, e.g. "12h"
	CookieSecure         bool          // COOKIE_SECURE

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
		AllowPrivateNetworks:   envBool("ALLOW_PRIVATE_NETWORKS", false),
		CookieSecure:           envBool("COOKIE_SECURE", false),
		BootstrapAdminEmail:    os.Getenv("BOOTSTRAP_ADMIN_EMAIL"),
		BootstrapAdminPassword: os.Getenv("BOOTSTRAP_ADMIN_PASSWORD"),
		BootstrapAdminHandle:   env("BOOTSTRAP_ADMIN_HANDLE", "admin"),
	}
	var err error
	if c.RefreshInterval, err = time.ParseDuration(env("REFRESH_INTERVAL", "5m")); err != nil {
		return c, fmt.Errorf("REFRESH_INTERVAL: %w", err)
	}
	if c.SessionTTL, err = time.ParseDuration(env("SESSION_TTL", "12h")); err != nil {
		return c, fmt.Errorf("SESSION_TTL: %w", err)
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
