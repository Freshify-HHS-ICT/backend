package config

import (
	"sync"
	"time"

	"github.com/Freshify-HHS-ICT/backend/structs"
	"github.com/go-playground/validator/v10"
)

var (
	configInstance *structs.Config
	configOnce     sync.Once
	Validator      = validator.New()
)

func GetConfig() *structs.Config {
	configOnce.Do(func() {
		configInstance = &structs.Config{
			Server: &structs.ServerConfig{
				LogLevel: getEnvAsString("LOG_LEVEL", "INFO"),
				Address:  getEnvAsString("SERVER_ADDR", ":8079"),
			},
			Database: getDatabaseConfig(),
			Cors: &structs.CorsConfig{
				AllowedOrigins: getEnvAsSlice("CORS_ALLOWED_ORIGINS", []string{
					"https://freshify-hhs-ict.github.io",
				}),
			},
			Cache: &structs.CacheConfig{},
			RateLimit: &structs.RateLimitConfig{
				RequestsPerMinute: getEnvAsInt("RATE_LIMIT_RPM", 120),
				Burst:             getEnvAsInt("RATE_LIMIT_BURST", 20),
				MaxClients:        getEnvAsInt("RATE_LIMIT_MAX_CLIENTS", 10000),
				ClientIdleTimeout: getEnvAsTimeDuration("RATE_LIMIT_CLIENT_IDLE_TIMEOUT", 10*time.Minute),
			},
			Auth: &structs.AuthConfig{},
		}
	})

	return configInstance
}

func getDatabaseConfig() *structs.DatabaseConfig {
	return &structs.DatabaseConfig{
		Host:           getEnvAsString("DB_HOST", "localhost"),
		Port:           getEnvAsInt("DB_PORT", 5432),
		User:           getEnvAsString("DB_USER", "freshify"),
		Password:       getEnvAsString("DB_PASSWORD", "freshify_dev_password"),
		Name:           getEnvAsString("DB_NAME", "freshify"),
		MaxConns:       getEnvAsInt("DB_MAX_CONNS", 10),
		MinConns:       getEnvAsInt("DB_MIN_CONNS", 2),
		MaxLifetime:    getEnvAsTimeDuration("DB_MAX_LIFETIME", time.Hour),
		MaxIdleTime:    getEnvAsTimeDuration("DB_MAX_IDLE_TIME", 30*time.Minute),
		ConnectTimeout: getEnvAsTimeDuration("DB_CONNECT_TIMEOUT", 5*time.Second),
	}
}
