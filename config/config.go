package config

import (
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	AppName             string
	AppPort             string
	AppEnv              string
	DatabaseURL         string
	DBMaxConns          int32
	DBMinConns          int32
	JWTSecret           string
	JWTAccessExpMinutes int
}

func LoadConfig() *Config {
	_ = godotenv.Load()

	maxConns := int32(getEnvInt("DB_MAX_CONNS", 15))
	minConns := int32(getEnvInt("DB_MIN_CONNS", 2))
	if minConns > maxConns {
		minConns = maxConns
	}

	return &Config{
		AppName:             getEnv("APP_NAME", "WarungKu"),
		AppPort:             getEnv("APP_PORT", "3000"),
		AppEnv:              getEnv("APP_ENV", "development"),
		DatabaseURL:         getEnv("DATABASE_URL", "postgres://ASUS@localhost:5432/warungku_db?sslmode=disable"),
		DBMaxConns:          maxConns,
		DBMinConns:          minConns,
		JWTSecret:           getEnv("JWT_SECRET", "supersecret_warungku_jwt_key_2026_dev"),
		JWTAccessExpMinutes: getEnvInt("JWT_ACCESS_EXP_MINUTES", 60),
	}
}

func getEnv(key, defaultVal string) string {
	val := strings.TrimSpace(os.Getenv(key))
	if val == "" {
		return defaultVal
	}
	return val
}

func getEnvInt(key string, defaultVal int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return defaultVal
	}
	parsed, err := strconv.Atoi(raw)
	if err != nil || parsed <= 0 {
		return defaultVal
	}
	return parsed
}
