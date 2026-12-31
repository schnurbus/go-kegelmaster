package config

import (
	"errors"
	"net/url"
	"strings"
)

// minJWTSecretLength is the recommended minimum for the HMAC-SHA256 key.
const minJWTSecretLength = 32

const devCORSOrigin = "http://localhost:5173"

// publicJWTSecrets are placeholder values that appear (or appeared) in this
// public repository. Anyone could sign valid sessions with them.
var publicJWTSecrets = map[string]bool{
	"change-me":              true,
	"dev-secret-change-me":   true,
	"super-secret-change-me": true,
}

// IsProduction reports whether APP_ENV is "production".
func (c Config) IsProduction() bool {
	return c.AppEnv == "production"
}

// ValidateJWTSecret rejects a missing or publicly known JWT_SECRET in
// production.
func (c Config) ValidateJWTSecret() error {
	if !c.IsProduction() {
		return nil
	}
	secret := strings.ToLower(strings.TrimSpace(c.JWTSecret))
	if secret == "" || publicJWTSecrets[secret] {
		return errors.New("JWT_SECRET must be set to a private random value in production (e.g. openssl rand -hex 32)")
	}
	return nil
}

// JWTSecretIsShort reports a production secret below the recommended length.
// It is only worth a warning: existing deployments must keep starting.
func (c Config) JWTSecretIsShort() bool {
	return c.IsProduction() && len(c.JWTSecret) < minJWTSecretLength
}

// ValidateCORSOrigins rejects the bare wildcard: requests carry the session
// cookie, and any origin plus credentials is not allowed.
func (c Config) ValidateCORSOrigins() error {
	for _, o := range splitList(c.CORSOrigins) {
		if o == "*" {
			return errors.New(`CORS_ALLOW_ORIGINS must not be "*"; list the allowed origins or leave it empty`)
		}
	}
	return nil
}

// defaultCORSOrigins is used when CORS_ALLOW_ORIGINS is not set: the app's own
// origin in production, the Vite dev server otherwise.
func defaultCORSOrigins(appEnv, baseURL string) string {
	if appEnv != "production" {
		return devCORSOrigin
	}
	base, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || base.Scheme == "" || base.Host == "" {
		return devCORSOrigin
	}
	return base.Scheme + "://" + base.Host
}
