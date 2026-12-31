package config

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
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

func TestLocalEnvironment(t *testing.T) {
	// Run in a child with no inherited application variables or repository secrets.
	if os.Getenv("VPNBOT_CONFIG_TEST") == "1" {
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.PublicBaseURL != "http://localhost:8080" || cfg.DBHost != "localhost" {
			t.Fatal("file configuration not loaded")
		}
		t.Setenv("PUBLIC_BASE_URL", "https://vpn.example.org/base/")
		t.Setenv("DB_HOST", "postgres")
		t.Setenv("CRYPTOBOT_TOKEN", "override")
		cfg, err = Load()
		if err != nil || cfg.PublicBaseURL != "https://vpn.example.org/base" || cfg.DBHost != "postgres" || cfg.CryptoAPIToken != "override" {
			t.Fatalf("process override failed: %v", err)
		}
		if _, err := os.Stat(filepath.Join(Root(), "migrations", "00001_init_schema.up.sql")); err != nil {
			t.Fatal(err)
		}
		t.Setenv("MASTER_SUB_URL", "http://master.example/private")
		if _, err = Load(); err == nil || !strings.Contains(err.Error(), "MASTER_SUB_URL") || strings.Contains(err.Error(), "private") {
			t.Fatal("unsafe master URL")
		}
		t.Setenv("MASTER_SUB_URL", "https://master.example/feed")
		t.Setenv("PANEL_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
		if cfg, err = Load(); err != nil || cfg.MasterSubURL != "https://master.example/feed" {
			t.Fatal("master URL not loaded", err)
		}
		t.Setenv("MASTER_SUB_URL", "")
		if _, err = Load(); err == nil {
			t.Fatal("missing master accepted")
		}
		t.Setenv("MASTER_SUB_URL", "https://master.example/feed")
		t.Setenv("BOT_USERNAME", "@ExampleBot")
		t.Setenv("SUPPORT_URL", "https://t.me/support")
		t.Setenv("CRYPTO_ENABLED", "false")
		t.Setenv("CRYPTO_API_TOKEN", "")
		t.Setenv("CRYPTO_API_URL", "")
		cfg, err = Load()
		if err != nil || cfg.CryptoEnabled || cfg.BotUsername != "ExampleBot" || cfg.SupportURL != "https://t.me/support" {
			t.Fatalf("disabled provider or bot configuration: %v", err)
		}
		t.Setenv("SUPPORT_URL", "http://example.org")
		if _, err = Load(); err == nil || !strings.Contains(err.Error(), "SUPPORT_URL") {
			t.Fatal("unsafe support URL accepted")
		}
		return
	}
	dir := t.TempDir()
	env := filepath.Join(dir, "test.env")
	data := `DB_HOST=localhost
DB_PORT=5432
DB_NAME=test
DB_USER=test
DB_PASSWORD=test
BOT_TOKEN=test
CRYPTO_API_TOKEN=test
CRYPTO_API_URL=https://testnet-pay.crypt.bot/api
CRYPTO_APP_ID=1
MASTER_TOPOLOGY=combined
MASTER_TARGETS=1=one.example:443
MASTER_SUB_URL=https://master.example/feed
PANEL_KEY=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=
DEFAULT_SUB_PRICE=1
PUBLIC_BASE_URL=http://localhost:8080/`
	if err := os.WriteFile(env, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestLocalEnvironment$")
	cmd.Dir = t.TempDir()
	cmd.Env = []string{"TEMP=" + dir, "TMP=" + dir, "TMPDIR=" + dir, "VPNBOT_CONFIG_TEST=1", "BOT_ENV_FILE=" + env}
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, output)
	}
}

func TestPublicBaseURL(t *testing.T) {
	for _, raw := range []string{"", "/relative", "file:///tmp", "https:opaque", "ftp://host", "http://", "http://:80", "http://user:secret@localhost", "https://host:99999", "https://host/path?token=secret", "https://host/#secret", "http://bad host"} {
		c := Config{PublicBaseURL: raw, BotToken: "test", DBHost: "localhost", DBPort: "5432", DBName: "db", DBUser: "u", DBPassword: "p", DefaultSubDurationDays: 30, DefaultSubPrice: "1", CryptoAPIToken: "test", CryptoAPIURL: "https://example.invalid", WebhookAddr: ":8080"}
		if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "PUBLIC_BASE_URL") || strings.Contains(err.Error(), "secret") {
			t.Errorf("validation error: %v", err)
		}
	}
}

func TestComposeDatabaseAddress(t *testing.T) {
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("Docker CLI unavailable")
	}
	if err := exec.Command("docker", "compose", "version").Run(); err != nil {
		t.Skip("Compose unavailable")
	}
	cmd := exec.Command("docker", "compose", "--env-file", ".env.example", "config", "--format", "json")
	cmd.Dir = Root()
	cmd.Env = append(os.Environ(), "DB_HOST=localhost", "DB_PORT=1234", "DB_PASSWORD=test", "PUBLIC_BASE_URL=https://override.example")
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Services map[string]struct{ Environment map[string]string }
	}
	if err := json.Unmarshal(out, &result); err != nil {
		t.Fatal(err)
	}
	env := result.Services["bot"].Environment
	if env["DB_HOST"] != "postgres" || env["DB_PORT"] != "5432" || env["PUBLIC_BASE_URL"] != "https://override.example" {
		t.Fatal("Compose host, port or public URL override failed")
	}
}

func TestNativeOnly(t *testing.T) {
	base := map[string]string{"BOT_TOKEN": "t", "DB_NAME": "db", "DB_HOST": "db", "DB_USER": "u", "DB_PASSWORD": "p", "DB_PORT": "5432", "DEFAULT_SUB_PRICE": "1", "PUBLIC_BASE_URL": "https://vpn.test", "MASTER_TOPOLOGY": "combined", "MASTER_TARGETS": "1=one.example:443", "MASTER_SUB_URL": "https://master.example/feed", "PANEL_KEY": base64.StdEncoding.EncodeToString(make([]byte, 32)), "CRYPTO_API_URL": "https://testnet-pay.crypt.bot/api", "CRYPTO_API_TOKEN": "t", "CRYPTO_APP_ID": "1"}
	for k, v := range map[string]string{"MASTER_SUB_URL": "", "PANEL_KEY": "bad", "MASTER_TOPOLOGY": "", "MASTER_TARGETS": "", "DEFAULT_SUB_TRAFFIC_GB": "100", "PUBLIC_BASE_URL": "http://vpn.test", "CRYPTO_APP_ID": "0", "CRYPTO_API_URL": "https://untrusted.test"} {
		_, err := parse(base, func(key string) (string, bool) { return v, key == k })
		if err == nil {
			t.Errorf("accepted %s", k)
		}
	}
}
