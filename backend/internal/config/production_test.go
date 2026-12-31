package config

import "testing"

func TestValidateJWTSecret(t *testing.T) {
	tests := []struct {
		name, env, secret string
		wantErr           bool
	}{
		{"production, empty", "production", "", true},
		{"production, blank", "production", "  ", true},
		{"production, old image default", "production", "change-me", true},
		{"production, code default", "production", "dev-secret-change-me", true},
		{"production, compose value", "production", "super-secret-change-me", true},
		{"production, other case and spaces", "production", " Change-Me ", true},
		{"production, private value", "production", "0f3c9a5d7b1e4826", false},
		{"development, code default", "development", "dev-secret-change-me", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Config{AppEnv: tt.env, JWTSecret: tt.secret}.ValidateJWTSecret()
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateJWTSecret() = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestLoadProductionWithoutJWTSecretIsRejected(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", "")
	if err := Load().ValidateJWTSecret(); err == nil {
		t.Error("expected an error when JWT_SECRET is unset in production")
	}
}

func TestDefaultCORSOrigins(t *testing.T) {
	tests := []struct{ name, env, baseURL, cors, want string }{
		{"production uses the public origin", "production", "https://kegel.example.org/app", "", "https://kegel.example.org"},
		{"development uses the Vite dev server", "development", "https://kegel.example.org", "", "http://localhost:5173"},
		{"explicit value wins", "production", "https://kegel.example.org", "https://*.example.org", "https://*.example.org"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("APP_ENV", tt.env)
			t.Setenv("PUBLIC_BASE_URL", tt.baseURL)
			t.Setenv("CORS_ALLOW_ORIGINS", tt.cors)
			if got := Load().CORSOrigins; got != tt.want {
				t.Errorf("CORSOrigins = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestValidateCORSOrigins(t *testing.T) {
	for origins, wantErr := range map[string]bool{
		"*":                                true,
		"https://a.example.org, *":         true,
		"https://*.example.org":            false,
		"https://a.example.org,http://b:1": false,
	} {
		if err := (Config{CORSOrigins: origins}).ValidateCORSOrigins(); (err != nil) != wantErr {
			t.Errorf("ValidateCORSOrigins(%q) = %v, wantErr %v", origins, err, wantErr)
		}
	}
}
