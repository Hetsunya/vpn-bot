package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
	"github.com/shopspring/decimal"
)

type Config struct {
	BOTtoken                string
	BOTName                 string
	BotUsername, SupportURL string
	CryptoEnabled           bool
	AdminIDs                []int64

	DefaultSubPrice        string
	DefaultSubDurationDays int
	DefaultSubTrafficGB    int64
	WebhookAddr            string
	PublicBaseURL          string
	PanelSubPort           int

	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string
	DBSSLMode  string

	CryptoAPIURL   string
	CryptoAPIToken string
}

// Root resolves bundled migrations beside the executable or, for go run,
// from the package location. The launching directory is never searched.
func Root() string {
	exe, _ := os.Executable()
	dir := filepath.Dir(exe)
	if st, err := os.Stat(filepath.Join(dir, "migrations")); err == nil && st.IsDir() {
		return dir
	}
	if _, file, _, ok := runtime.Caller(0); ok && filepath.IsAbs(file) {
		return filepath.Clean(filepath.Join(filepath.Dir(file), "../.."))
	}
	return dir
}

func Load() (*Config, error) {
	path := os.Getenv("BOT_ENV_FILE")
	if path != "" && !filepath.IsAbs(path) {
		return nil, errors.New("BOT_ENV_FILE must be an absolute path")
	}
	if path == "" {
		path = filepath.Join(Root(), ".env")
		if _, err := os.Stat(path); os.IsNotExist(err) {
			return parse(nil, os.LookupEnv)
		}
	}
	values, err := godotenv.Read(path)
	if err != nil {
		return nil, errors.New("cannot read or parse .env; check BOT_ENV_FILE, permissions and syntax")
	}
	return parse(values, os.LookupEnv)
}

func parse(values map[string]string, lookup func(string) (string, bool)) (*Config, error) {
	get := func(keys ...string) string {
		for _, k := range keys {
			if v, ok := lookup(k); ok {
				return v
			}
		}
		for _, k := range keys {
			if v, ok := values[k]; ok {
				return v
			}
		}
		return ""
	}
	defaulted := func(key, fallback string) string {
		if v := get(key); v != "" {
			return v
		}
		return fallback
	}
	days, err := strconv.Atoi(defaulted("DEFAULT_SUB_DURATION_DAYS", "30"))
	if err != nil || days <= 0 {
		return nil, errors.New("invalid DEFAULT_SUB_DURATION_DAYS")
	}
	traffic, err := strconv.ParseInt(defaulted("DEFAULT_SUB_TRAFFIC_GB", "0"), 10, 64)
	if err != nil || traffic < 0 {
		return nil, errors.New("invalid DEFAULT_SUB_TRAFFIC_GB")
	}
	panelPort, _ := strconv.Atoi(defaulted("PANEL_SUB_PORT", "2096"))
	adminIDs, err := parseAdminIDs(get("ADMIN_IDS"))
	if err != nil {
		return nil, errors.New("invalid ADMIN_IDS")
	}

	enabled, err := strconv.ParseBool(defaulted("CRYPTO_ENABLED", "true"))
	if err != nil {
		return nil, errors.New("invalid CRYPTO_ENABLED")
	}
	config := Config{
		CryptoEnabled: enabled,
		BotUsername:   strings.TrimPrefix(get("BOT_USERNAME"), "@"),
		SupportURL:    get("SUPPORT_URL"),
		BOTtoken:      get("BOT_TOKEN"),
		BOTName:       get("BOT_NAME"),
		AdminIDs:      adminIDs,

		DefaultSubPrice:        get("DEFAULT_SUB_PRICE"),
		DefaultSubDurationDays: days,
		DefaultSubTrafficGB:    traffic,
		WebhookAddr:            defaulted("WEBHOOK_ADDR", ":8080"),
		PublicBaseURL:          strings.TrimRight(get("PUBLIC_BASE_URL"), "/"),
		PanelSubPort:           panelPort,

		DBHost:     get("DB_HOST"),
		DBPort:     get("DB_PORT"),
		DBUser:     get("DB_USER"),
		DBPassword: get("DB_PASSWORD"),
		DBName:     get("DB_NAME"),
		DBSSLMode:  get("DB_SSL_MODE", "DB_SSLMODE"),

		CryptoAPIURL:   get("CRYPTO_API_URL", "CRYPTOBOT_API_URL"),
		CryptoAPIToken: get("CRYPTO_API_TOKEN", "CRYPTOBOT_TOKEN"),
	}

	if err := config.Validate(); err != nil {
		return nil, err
	}
	return &config, nil
}

func (c Config) Validate() error {
	missing := []string{}
	for _, p := range []struct{ k, v string }{{"BOT_TOKEN", c.BOTtoken}, {"DB_HOST", c.DBHost}, {"DB_PORT", c.DBPort}, {"DB_USER", c.DBUser}, {"DB_PASSWORD", c.DBPassword}, {"DB_NAME", c.DBName}, {"DEFAULT_SUB_PRICE", c.DefaultSubPrice}, {"PUBLIC_BASE_URL", c.PublicBaseURL}} {
		if strings.TrimSpace(p.v) == "" {
			missing = append(missing, p.k)
		}
	}
	if c.CryptoEnabled {
		if c.CryptoAPIURL == "" {
			missing = append(missing, "CRYPTO_API_URL")
		}
		if strings.TrimSpace(c.CryptoAPIToken) == "" {
			missing = append(missing, "CRYPTO_API_TOKEN")
		}
	}
	if c.DefaultSubDurationDays <= 0 {
		missing = append(missing, "DEFAULT_SUB_DURATION_DAYS")
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing required configuration: %s", strings.Join(missing, ", "))
	}
	if !httpURL(c.PublicBaseURL) {
		return fmt.Errorf("invalid PUBLIC_BASE_URL")
	}
	if c.SupportURL != "" && (!httpURL(c.SupportURL) || !strings.HasPrefix(c.SupportURL, "https://")) {
		return errors.New("invalid SUPPORT_URL")
	}
	if c.CryptoEnabled && !httpURL(c.CryptoAPIURL) {
		return errors.New("invalid CRYPTO_API_URL")
	}
	if !portOK(c.DBPort) {
		return errors.New("invalid DB_PORT")
	}
	if strings.ContainsAny(c.DBHost, " /@?#\t\n") {
		return errors.New("invalid DB_HOST")
	}
	if price, err := decimal.NewFromString(c.DefaultSubPrice); err != nil || !price.IsPositive() {
		return errors.New("invalid DEFAULT_SUB_PRICE")
	}
	addr := c.WebhookAddr
	if !strings.Contains(addr, ":") {
		addr = ":" + addr
	}
	if _, port, err := net.SplitHostPort(addr); err != nil || !portOK(port) {
		return errors.New("invalid WEBHOOK_ADDR")
	}
	return nil
}

func portOK(s string) bool { v, err := strconv.ParseUint(s, 10, 16); return err == nil && v != 0 }

func httpURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || strings.ContainsAny(raw, "?#") || strings.HasSuffix(u.Host, ":") {
		return false
	}
	if strings.ContainsAny(u.Hostname(), "<>\\") || strings.ContainsAny(u.Path, " \t\r\n<>") {
		return false
	}
	return u.Port() == "" || portOK(u.Port())
}

func parseAdminIDs(value string) ([]int64, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	parts := strings.Split(value, ",")
	ids := make([]int64, 0, len(parts))
	for _, part := range parts {
		id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("parse ADMIN_IDS: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// DatabaseDSN returns a safely escaped PostgreSQL connection string.
func (c Config) DatabaseDSN() string {
	u := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(c.DBUser, c.DBPassword),
		Host:   net.JoinHostPort(c.DBHost, c.DBPort),
		Path:   c.DBName,
	}
	query := u.Query()
	query.Set("sslmode", c.DBSSLMode)
	u.RawQuery = query.Encode()
	return u.String()
}
