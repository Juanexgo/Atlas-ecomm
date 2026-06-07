// Package config loads typed configuration from the environment (12-factor).
package config

import (
	"fmt"
	"os"
	"time"
)

type Config struct {
	Env            string
	HTTPAddr       string
	DatabaseDSN    string
	RedisAddr      string
	MeiliHost      string
	MeiliKey       string
	ReservationTTL time.Duration
	SweepInterval  time.Duration
	StorefrontURL  string
	StorefrontDist string
	AdminDist      string

	AutoMigrate    bool
	AutoSeed       bool
	MigrationsPath string

	StripeSecretKey     string
	StripeWebhookSecret string
	StripeInstallments  bool

	JWTPrivateKeyPath string
	JWTPublicKeyPath  string
	JWTPrivateKeyPEM  string
	JWTPublicKeyPEM   string
	AccessTokenTTL    time.Duration
	RefreshTokenTTL   time.Duration

	SupabaseURL string // e.g. https://project.supabase.co; empty disables Supabase Auth
}

func Load() (Config, error) {
	httpAddr := env("ATLAS_HTTP_ADDR", "")
	if httpAddr == "" {
		if port := os.Getenv("PORT"); port != "" {
			httpAddr = ":" + port
		} else {
			httpAddr = ":8080"
		}
	}

	c := Config{
		Env:            env("ATLAS_ENV", "development"),
		HTTPAddr:       httpAddr,
		DatabaseDSN:    env("ATLAS_DB_DSN", ""),
		RedisAddr:      env("ATLAS_REDIS_ADDR", "localhost:6379"),
		MeiliHost:      env("ATLAS_MEILI_HOST", "http://localhost:7700"),
		MeiliKey:       env("ATLAS_MEILI_KEY", ""),
		ReservationTTL: dur("ATLAS_RESERVATION_TTL", 35*time.Minute),
		SweepInterval:  dur("ATLAS_RESERVATION_SWEEP_INTERVAL", 30*time.Second),
		StorefrontURL:  env("ATLAS_STOREFRONT_URL", "http://localhost:5173"),
		StorefrontDist: env("ATLAS_STOREFRONT_DIST", ""),
		AdminDist:      env("ATLAS_ADMIN_DIST", ""),
		AutoMigrate:    boolEnv("ATLAS_AUTO_MIGRATE", false),
		AutoSeed:       boolEnv("ATLAS_AUTO_SEED", false),
		MigrationsPath: env("ATLAS_MIGRATIONS_PATH", "./db/migrations"),

		StripeSecretKey:     env("ATLAS_STRIPE_SECRET_KEY", ""),
		StripeWebhookSecret: env("ATLAS_STRIPE_WEBHOOK_SECRET", ""),
		StripeInstallments:  boolEnv("ATLAS_STRIPE_INSTALLMENTS_ENABLED", false),

		JWTPrivateKeyPath: env("ATLAS_JWT_PRIVATE_KEY_PATH", "./secrets/jwt_private.pem"),
		JWTPublicKeyPath:  env("ATLAS_JWT_PUBLIC_KEY_PATH", "./secrets/jwt_public.pem"),
		JWTPrivateKeyPEM:  env("ATLAS_JWT_PRIVATE_KEY_PEM", ""),
		JWTPublicKeyPEM:   env("ATLAS_JWT_PUBLIC_KEY_PEM", ""),
		AccessTokenTTL:    dur("ATLAS_ACCESS_TOKEN_TTL", 15*time.Minute),
		RefreshTokenTTL:   dur("ATLAS_REFRESH_TOKEN_TTL", 168*time.Hour),

		SupabaseURL: env("ATLAS_SUPABASE_URL", ""),
	}
	if c.DatabaseDSN == "" {
		return c, fmt.Errorf("ATLAS_DB_DSN is required")
	}
	return c, nil
}

func (c Config) StripeEnabled() bool {
	return c.StripeSecretKey != ""
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func boolEnv(k string, def bool) bool {
	if v := os.Getenv(k); v != "" {
		return v == "1" || v == "true" || v == "TRUE" || v == "yes" || v == "YES"
	}
	return def
}

func dur(k string, def time.Duration) time.Duration {
	if v := os.Getenv(k); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return def
}
