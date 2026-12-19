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
	Address  string
}

type DatabaseConfig struct {
	Host           string
	Port           int
	User           string
	Password       string
	Name           string
	MaxConns       int
	MinConns       int
	MaxLifetime    time.Duration
	MaxIdleTime    time.Duration
	ConnectTimeout time.Duration
}

type CorsConfig struct {
	AllowedOrigins []string
}

type AuthConfig struct {
}

type CacheConfig struct {
}

type RateLimitConfig struct {
	RequestsPerMinute int
	Burst             int
	MaxClients        int
	ClientIdleTimeout time.Duration
}
