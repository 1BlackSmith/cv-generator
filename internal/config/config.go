package config

import (
	"bufio"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Address       string
	DistDir       string
	ChromePath    string
	PDFWorkers    int
	PDFQueueSize  int
	PDFTimeout    time.Duration
	ShutdownDelay time.Duration
	Database      DatabaseConfig
	Auth          AuthConfig
	Email         EmailConfig
	Captcha       CaptchaConfig
	RateLimit     RateLimitConfig
	S3            S3Config
}

type DatabaseConfig struct {
	URL      string
	MaxConns int32
}

type AuthConfig struct {
	AdminEmail      string
	AdminPassword   string
	SessionTTL      time.Duration
	CookieSecure    bool
	VerificationTTL time.Duration
	MCPTokenTTL     time.Duration
}

type EmailConfig struct {
	SMTPAddress   string
	SMTPUsername  string
	SMTPPassword  string
	From          string
	PublicBaseURL string
}

type CaptchaConfig struct {
	SiteKey          string
	SecretKey        string
	MinimumScore     float64
	AllowedHostnames []string
}

type RateLimitConfig struct {
	WebPerMinute      int
	AuthPer15Minutes  int
	PDFPerMinute      int
	MCPPerMinute      int
	MCPToolsPerMinute int
}

type S3Config struct {
	Bucket          string
	Region          string
	Endpoint        string
	PublicEndpoint  string
	Prefix          string
	TemplatesBucket string
	TemplatesPrefix string
	ForcePathStyle  bool
	ManageLifecycle bool
	LinkTTL         time.Duration
}

func Load() Config {
	loadDotEnv(".env")
	workers := min(max(runtime.NumCPU()/2, 2), 8)
	workers = envInt("PDF_WORKERS", workers)

	endpoint := firstNonEmpty(os.Getenv("S3_ENDPOINT"), os.Getenv("AWS_ENDPOINT_URL_S3"))
	return Config{
		Address:       ":" + envString("PORT", "3001"),
		DistDir:       envString("DIST_DIR", "dist"),
		ChromePath:    os.Getenv("CHROME_PATH"),
		PDFWorkers:    max(workers, 1),
		PDFQueueSize:  max(envInt("PDF_QUEUE_SIZE", workers*4), 1),
		PDFTimeout:    envDuration("PDF_TIMEOUT", 45*time.Second),
		ShutdownDelay: envDuration("SHUTDOWN_TIMEOUT", 20*time.Second),
		Database: DatabaseConfig{
			URL:      os.Getenv("DATABASE_URL"),
			MaxConns: int32(max(envInt("DATABASE_MAX_CONNS", 20), 2)),
		},
		Auth: AuthConfig{
			AdminEmail: os.Getenv("ADMIN_EMAIL"), AdminPassword: os.Getenv("ADMIN_PASSWORD"),
			SessionTTL: envDuration("SESSION_TTL", 7*24*time.Hour), CookieSecure: envBool("COOKIE_SECURE", false),
			VerificationTTL: envDuration("EMAIL_VERIFICATION_TTL", time.Hour), MCPTokenTTL: envDuration("MCP_TOKEN_TTL", 90*24*time.Hour),
		},
		Email: EmailConfig{
			SMTPAddress: os.Getenv("SMTP_ADDRESS"), SMTPUsername: os.Getenv("SMTP_USERNAME"), SMTPPassword: os.Getenv("SMTP_PASSWORD"),
			From: envString("EMAIL_FROM", "Folio <no-reply@folio.local>"), PublicBaseURL: envString("PUBLIC_BASE_URL", "http://localhost:3001"),
		},
		Captcha: CaptchaConfig{
			SiteKey: os.Getenv("RECAPTCHA_SITE_KEY"), SecretKey: os.Getenv("RECAPTCHA_SECRET_KEY"),
			MinimumScore: envFloat("RECAPTCHA_MIN_SCORE", 0.5), AllowedHostnames: splitCSV(os.Getenv("RECAPTCHA_ALLOWED_HOSTNAMES")),
		},
		RateLimit: RateLimitConfig{
			WebPerMinute: max(envInt("RATE_WEB_PER_MINUTE", 120), 1), AuthPer15Minutes: max(envInt("RATE_AUTH_PER_15_MINUTES", 20), 1),
			PDFPerMinute: max(envInt("RATE_PDF_PER_MINUTE", 5), 1), MCPPerMinute: max(envInt("RATE_MCP_PER_MINUTE", 60), 1),
			MCPToolsPerMinute: max(envInt("RATE_MCP_TOOLS_PER_MINUTE", 5), 1),
		},
		S3: S3Config{
			Bucket:          os.Getenv("S3_BUCKET"),
			Region:          firstNonEmpty(os.Getenv("S3_REGION"), os.Getenv("AWS_REGION"), "us-east-1"),
			Endpoint:        endpoint,
			PublicEndpoint:  os.Getenv("S3_PUBLIC_ENDPOINT"),
			Prefix:          envString("S3_PREFIX", "cv/"),
			TemplatesBucket: os.Getenv("S3_TEMPLATES_BUCKET"),
			TemplatesPrefix: envString("S3_TEMPLATES_PREFIX", "templates/"),
			ForcePathStyle:  envBool("S3_FORCE_PATH_STYLE", endpoint != ""),
			ManageLifecycle: envBool("S3_MANAGE_LIFECYCLE", true),
			LinkTTL:         24 * time.Hour,
		},
	}
}

func loadDotEnv(filename string) {
	file, err := os.Open(filename)
	if err != nil {
		return
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(strings.TrimPrefix(line, "export "), "=")
		if !ok || os.Getenv(strings.TrimSpace(key)) != "" {
			continue
		}
		value = strings.Trim(strings.TrimSpace(value), "\"'")
		_ = os.Setenv(strings.TrimSpace(key), value)
	}
}

func envString(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	value, err := strconv.Atoi(os.Getenv(key))
	if err != nil {
		return fallback
	}
	return value
}

func envBool(key string, fallback bool) bool {
	value := strings.ToLower(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value != "false" && value != "0" && value != "no"
}

func envDuration(key string, fallback time.Duration) time.Duration {
	value, err := time.ParseDuration(os.Getenv(key))
	if err != nil {
		return fallback
	}
	return value
}

func envFloat(key string, fallback float64) float64 {
	value, err := strconv.ParseFloat(os.Getenv(key), 64)
	if err != nil {
		return fallback
	}
	return value
}

func splitCSV(value string) []string {
	var result []string
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			result = append(result, item)
		}
	}
	return result
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
