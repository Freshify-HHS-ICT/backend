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
			},
			Database:  getDatabaseConfig(),
			Cors:      &structs.CorsConfig{},
			Cache:     &structs.CacheConfig{},
			RateLimit: &structs.RateLimitConfig{},
			Auth:      &structs.AuthConfig{},
		}
	})

	return configInstance
}

func getDatabaseConfig() *structs.DatabaseConfig {
	return &structs.DatabaseConfig{
		Host:         getEnvAsString("DB_HOST", "localhost"),
		Port:         getEnvAsInt("DB_PORT", 5432),
		User:         getEnvAsString("DB_USER", "postgres"),
		Password:     getEnvAsString("DB_PASSWORD", "postgres"),
		Name:         getEnvAsString("DB_NAME", "mamabloemetjes"),
		MaxConns:     getEnvAsInt("DB_MAX_CONNS", 10),
		MinConns:     getEnvAsInt("DB_MIN_CONNS", 2),
		MaxLifetime:  getEnvAsTimeDuration("DB_MAX_LIFETIME", time.Hour),
		MaxIdleTime:  getEnvAsTimeDuration("DB_MAX_IDLE_TIME", 30*time.Minute),
		ReadTimeout:  getEnvAsTimeDuration("DB_READ_TIMEOUT", 5*time.Second),
		WriteTimeout: getEnvAsTimeDuration("DB_WRITE_TIMEOUT", 5*time.Second),
	}
}
