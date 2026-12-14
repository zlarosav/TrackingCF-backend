package config

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
)

// Config holds all runtime configuration loaded from environment variables and optional .env file.
type Config struct {
	Port                   string
	Env                    string
	DBHost                 string
	DBPort                 int
	DBUser                 string
	DBPassword             string
	DBName                 string
	DBPoolSize             int
	DBSSL                  bool
	CFAPIKey               string
	CFAPISecret            string
	JWTSecret              string
	JWTSecretIsDefault     bool
	GeminiAPIKey           string
	GeminiModel            string
	GeminiFallbackModel    string
	ChatRateLimitPerMin    int
	ChatDailyLimitUser     int
	ChatDailyLimitGlobal   int
	Timezone               string
	Location               *time.Location
	FrontendURL            string
	AllowedOrigins         []string
	AllowCloudflarePages   bool
	BootstrapAdminUser     string
	BootstrapAdminPassword string
}

// Load reads optional .env file (without overriding OS environment variables) and builds Config.
func Load(envFiles ...string) (*Config, error) {
	if len(envFiles) == 0 {
		envFiles = []string{".env"}
	}
	for _, path := range envFiles {
		loadEnvFile(path)
	}

	tz := getEnv("TZ", "America/Lima")
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.UTC
		tz = "UTC"
	}

	env := getEnv("ENV", getEnv("NODE_ENV", "development"))
	jwtSecret := getEnv("JWT_SECRET", "")
	jwtIsDefault := false
	if jwtSecret == "" {
		jwtSecret = "secret_key_change_me"
		jwtIsDefault = true
	}

	frontendURL := strings.TrimRight(getEnv("FRONTEND_URL", ""), "/")

	origins := []string{
		"http://localhost:3000",
		"https://tracking-cf-frontend.vercel.app",
		"https://trackingcf.vercel.app",
	}
	if frontendURL != "" {
		origins = append(origins, frontendURL)
	}
	if extra := getEnv("ALLOWED_ORIGINS", ""); extra != "" {
		for _, item := range strings.Split(extra, ",") {
			trimmed := strings.TrimRight(strings.TrimSpace(item), "/")
			if trimmed != "" {
				origins = append(origins, trimmed)
			}
		}
	}

	allowCFPages := parseBool(getEnv("ALLOW_CLOUDFLARE_PAGES", "false")) || strings.HasSuffix(frontendURL, ".pages.dev")

	return &Config{
		Port:                   getEnv("PORT", "3001"),
		Env:                    env,
		DBHost:                 getEnv("DB_HOST", "localhost"),
		DBPort:                 getEnvInt("DB_PORT", 5432),
		DBUser:                 getEnv("DB_USER", "postgres"),
		DBPassword:             getEnv("DB_PASSWORD", ""),
		DBName:                 getEnv("DB_NAME", "tracking_cf"),
		DBPoolSize:             getEnvInt("DB_POOL_SIZE", 10),
		DBSSL:                  parseBool(getEnv("DB_SSL", "false")),
		CFAPIKey:               getEnv("API_KEY_CF", ""),
		CFAPISecret:            getEnv("API_SECRET_CF", ""),
		JWTSecret:              jwtSecret,
		JWTSecretIsDefault:     jwtIsDefault,
		GeminiAPIKey:           getEnv("GEMINI_API_KEY", ""),
		GeminiModel:            getEnv("GEMINI_MODEL", "gemini-3.5-flash-lite"),
		GeminiFallbackModel:    getEnv("GEMINI_FALLBACK_MODEL", "gemini-3.1-flash-lite"),
		ChatRateLimitPerMin:    getEnvInt("CHAT_RATE_LIMIT_PER_MIN", 5),
		ChatDailyLimitUser:     getEnvInt("CHAT_DAILY_LIMIT_USER", 30),
		ChatDailyLimitGlobal:   getEnvInt("CHAT_DAILY_LIMIT_GLOBAL", 300),
		Timezone:               tz,
		Location:               loc,
		FrontendURL:            frontendURL,
		AllowedOrigins:         origins,
		AllowCloudflarePages:   allowCFPages,
		BootstrapAdminUser:     getEnv("BOOTSTRAP_ADMIN_USER", ""),
		BootstrapAdminPassword: getEnv("BOOTSTRAP_ADMIN_PASSWORD", ""),
	}, nil
}

func loadEnvFile(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		idx := strings.IndexByte(line, '=')
		if idx <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}
		if key == "" {
			continue
		}
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, val)
		}
	}
}

func getEnv(key, fallback string) string {
	if val, ok := os.LookupEnv(key); ok {
		trimmed := strings.TrimSpace(val)
		if trimmed != "" || val == "" {
			return trimmed
		}
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	raw := getEnv(key, "")
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return n
}

func parseBool(val string) bool {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "1", "true", "yes", "on", "enabled":
		return true
	default:
		return false
	}
}
