package structs

import "time"

type Config struct {
	Server    *ServerConfig
	Database  *DatabaseConfig
	Cors      *CorsConfig
	Cache     *CacheConfig
	Auth      *AuthConfig
	RateLimit *RateLimitConfig
}

type ServerConfig struct {
	LogLevel string
}

type DatabaseConfig struct {
	Host        string
	Port        int
	User        string
	Password    string
	Name        string
	MaxConns    int
	MinConns    int
	MaxLifetime time.Duration
	MaxIdleTime time.Duration
	ReadTimeout time.Duration
	WriteTimeout time.Duration
}

type CorsConfig struct {
}

type AuthConfig struct {
}

type CacheConfig struct {
}

type RateLimitConfig struct {
}
