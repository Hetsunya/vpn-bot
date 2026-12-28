package config

import (
	"strings"
	"testing"
)

func TestValidateReportsNamesNotValues(t *testing.T) {
	c := Config{}
	err := c.Validate()
	if err == nil || !strings.Contains(err.Error(), "BOT_TOKEN") || strings.Contains(err.Error(), "password") {
		t.Fatalf("unexpected validation error: %v", err)
	}
}

func TestDatabaseDSNEscapesCredentials(t *testing.T) {
	c := Config{DBHost: "db", DBPort: "5432", DBUser: "user@x", DBPassword: "p/a?", DBName: "vpn", DBSSLMode: "disable"}
	if got := c.DatabaseDSN(); !strings.Contains(got, "user%40x") || !strings.Contains(got, "sslmode=disable") {
		t.Fatalf("unexpected dsn %q", got)
	}
}
