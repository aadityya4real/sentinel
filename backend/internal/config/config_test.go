package config

import (
	"strings"
	"testing"
	"time"
)

func TestValidateAcceptsCompleteConfig(t *testing.T) {
	cfg := &Config{
		Port:          "8080",
		Environment:   "development",
		APIToken:      strings.Repeat("t", 32),
		AdminPassword: strings.Repeat("a", 32),
		SessionTTL:    8 * time.Hour,
		DatabaseURL:   "postgres://sentinel:sentinel@localhost:5432/sentinel?sslmode=disable",
		RedisAddress:  "localhost:6379",
		AIEnabled:     false,
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() error = %v, want nil", err)
	}
}

func TestValidateAcceptsAIEnabledWhenAllFieldsSet(t *testing.T) {
	cfg := &Config{
		Port:          "8080",
		Environment:   "development",
		APIToken:      strings.Repeat("t", 32),
		AdminPassword: strings.Repeat("a", 32),
		SessionTTL:    8 * time.Hour,
		DatabaseURL:   "postgres://sentinel:sentinel@localhost:5432/sentinel",
		RedisAddress:  "localhost:6379",
		AIEnabled:     true,
		AIBaseURL:     "https://api.openai.com/v1",
		AIAPIKey:      "sk-test",
		AIModel:       "gpt-5-mini",
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() error = %v, want nil", err)
	}
}

func TestValidateRejectsMissingPort(t *testing.T) {
	cfg := &Config{
		Port:          "",
		Environment:   "development",
		APIToken:      strings.Repeat("t", 32),
		AdminPassword: strings.Repeat("a", 32),
		SessionTTL:    8 * time.Hour,
		DatabaseURL:   "postgres://localhost/sentinel",
		RedisAddress:  "localhost:6379",
	}
	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "port") {
		t.Fatalf("Validate() error = %v, want port error", err)
	}
}

func TestValidateRejectsMissingDatabaseURL(t *testing.T) {
	cfg := &Config{
		Port:          "8080",
		Environment:   "development",
		APIToken:      strings.Repeat("t", 32),
		AdminPassword: strings.Repeat("a", 32),
		SessionTTL:    8 * time.Hour,
		DatabaseURL:   "",
		RedisAddress:  "localhost:6379",
	}
	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "database URL") {
		t.Fatalf("Validate() error = %v, want database URL error", err)
	}
}

func TestValidateRejectsMissingRedisAddress(t *testing.T) {
	cfg := &Config{
		Port:          "8080",
		Environment:   "development",
		APIToken:      strings.Repeat("t", 32),
		AdminPassword: strings.Repeat("a", 32),
		SessionTTL:    8 * time.Hour,
		DatabaseURL:   "postgres://localhost/sentinel",
		RedisAddress:  "",
	}
	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "Redis") {
		t.Fatalf("Validate() error = %v, want Redis address error", err)
	}
}

func TestValidateRejectsAIEnabledWithoutAPIKey(t *testing.T) {
	cfg := &Config{
		Port:          "8080",
		Environment:   "development",
		APIToken:      strings.Repeat("t", 32),
		AdminPassword: strings.Repeat("a", 32),
		SessionTTL:    8 * time.Hour,
		DatabaseURL:   "postgres://localhost/sentinel",
		RedisAddress:  "localhost:6379",
		AIEnabled:     true,
		AIBaseURL:     "https://api.openai.com/v1",
		AIModel:       "gpt-5-mini",
	}
	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "AI API key") {
		t.Fatalf("Validate() error = %v, want AI API key error", err)
	}
}

func TestValidateRequiresConfiguredOriginsInProduction(t *testing.T) {
	cfg := &Config{Port: "8080", Environment: "production", APIToken: strings.Repeat("x", 32), AdminPassword: strings.Repeat("a", 32), SessionTTL: 8 * time.Hour, DatabaseURL: "postgres://localhost/sentinel", RedisAddress: "localhost:6379"}
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "SENTINEL_ALLOWED_ORIGINS") {
		t.Fatalf("Validate() error=%v, want production origins error", err)
	}
	cfg.AllowedOrigins = []string{"https://dashboard.example"}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() error=%v, want nil", err)
	}
}

func TestValidateRejectsLocalPostgreSQLPasswordInProduction(t *testing.T) {
	cfg := &Config{
		Port:           "8080",
		Environment:    "production",
		APIToken:       strings.Repeat("x", 32),
		AdminPassword:  strings.Repeat("a", 32),
		SessionTTL:     8 * time.Hour,
		AllowedOrigins: []string{"https://dashboard.example"},
		DatabaseURL:    "postgres://sentinel:sentinel@db.example/sentinel?sslmode=require",
		RedisAddress:   "redis.example:6379",
	}
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "local development password") {
		t.Fatalf("Validate() error=%v, want local development password error", err)
	}
	cfg.DatabaseURL = "postgres://sentinel:replace-me@db.example/sentinel?sslmode=require"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() error=%v, want secure production config accepted", err)
	}
}

func TestParseAllowedOrigins(t *testing.T) {
	origins, err := parseAllowedOrigins(" https://dashboard.example, http://localhost:3000,https://dashboard.example ")
	if err != nil {
		t.Fatal(err)
	}
	if len(origins) != 2 || origins[0] != "https://dashboard.example" || origins[1] != "http://localhost:3000" {
		t.Fatalf("origins=%v", origins)
	}
	for _, invalid := range []string{"*", "https://dashboard.example/path", "javascript:alert(1)"} {
		if _, err := parseAllowedOrigins(invalid); err == nil {
			t.Errorf("accepted invalid origin %q", invalid)
		}
	}
	const marker = "audit-only-origin-secret"
	if _, err := parseAllowedOrigins("https://user:" + marker + "@dashboard.example"); err == nil || strings.Contains(err.Error(), marker) {
		t.Fatalf("invalid origin error=%v, must not echo possible credentials", err)
	}
}

func TestParseTrustedProxies(t *testing.T) {
	prefixes, err := parseTrustedProxies("10.0.0.1, 192.168.0.0/16")
	if err != nil {
		t.Fatal(err)
	}
	if len(prefixes) != 2 || prefixes[0].String() != "10.0.0.1/32" || prefixes[1].String() != "192.168.0.0/16" {
		t.Fatalf("trusted proxies=%v", prefixes)
	}
	if _, err := parseTrustedProxies("proxy.example"); err == nil {
		t.Fatal("accepted non-IP trusted proxy")
	}
}

func TestParseExcludedHostnames(t *testing.T) {
	hostnames := parseExcludedHostnames(" Collector-Integration-Test, event-store-integration-test, ,COLLECTOR-INTEGRATION-TEST ")
	if len(hostnames) != 2 || hostnames[0] != "collector-integration-test" || hostnames[1] != "event-store-integration-test" {
		t.Fatalf("excluded hostnames = %v, want normalized, unique entries", hostnames)
	}
	if got := parseExcludedHostnames(" , "); len(got) != 0 {
		t.Fatalf("empty exclusion list = %v, want no exclusions", got)
	}
}

func TestLoadReadsDashboardExcludedHostsFromEnvironment(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("APP_PORT", "8080")
	t.Setenv("SENTINEL_API_TOKEN", strings.Repeat("t", 32))
	t.Setenv("SENTINEL_ADMIN_PASSWORD", strings.Repeat("a", 32))
	t.Setenv("SENTINEL_SESSION_TTL", "8h")
	t.Setenv("SENTINEL_ALLOWED_ORIGINS", "")
	t.Setenv("SENTINEL_TRUSTED_PROXIES", "")
	t.Setenv("DATABASE_URL", "postgres://localhost/sentinel")
	t.Setenv("REDIS_HOST", "localhost")
	t.Setenv("REDIS_PORT", "6379")
	t.Setenv("REDIS_PASSWORD", "")
	t.Setenv("SENTINEL_DASHBOARD_EXCLUDED_HOSTS", "Fixture-A, fixture-b")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.DashboardExcludedHosts) != 2 || cfg.DashboardExcludedHosts[0] != "fixture-a" || cfg.DashboardExcludedHosts[1] != "fixture-b" {
		t.Fatalf("DashboardExcludedHosts = %v, want normalized environment values", cfg.DashboardExcludedHosts)
	}
}

func TestValidateRejectsPlaceholderAdminPasswordAndInvalidSessionTTL(t *testing.T) {
	cfg := &Config{
		Port: "8080", Environment: "development", APIToken: strings.Repeat("t", 32),
		AdminPassword: "replace-with-a-unique-admin-secret-at-least-32-characters", SessionTTL: 8 * time.Hour,
		DatabaseURL: "postgres://localhost/sentinel", RedisAddress: "localhost:6379",
	}
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "SENTINEL_ADMIN_PASSWORD") {
		t.Fatalf("placeholder admin password accepted: %v", err)
	}
	cfg.AdminPassword = strings.Repeat("a", 32)
	cfg.SessionTTL = 25 * time.Hour
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "SENTINEL_SESSION_TTL") {
		t.Fatalf("invalid session TTL accepted: %v", err)
	}
}

func TestValidateRejectsPlaceholderAPIToken(t *testing.T) {
	cfg := &Config{
		Port: "8080", Environment: "development", APIToken: "replace-with-a-random-secret-at-least-32-characters",
		AdminPassword: strings.Repeat("a", 32), SessionTTL: 8 * time.Hour,
		DatabaseURL: "postgres://localhost/sentinel", RedisAddress: "localhost:6379",
	}
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "SENTINEL_API_TOKEN") {
		t.Fatalf("placeholder API token accepted: %v", err)
	}
}
