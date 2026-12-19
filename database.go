package main

import (
	"context"
	"embed"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/Freshify-HHS-ICT/backend/structs"
	"github.com/MonkyMars/gecho"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed sql/products.sql
var schemaFS embed.FS

func connectDatabase(ctx context.Context, logger *gecho.Logger, cfg *structs.DatabaseConfig) (*pgxpool.Pool, error) {
	if cfg.Host == "" || cfg.User == "" || cfg.Name == "" {
		return nil, fmt.Errorf("database host, user, and name must be set")
	}
	if cfg.Port < 1 || cfg.Port > 65535 {
		return nil, fmt.Errorf("database port must be between 1 and 65535")
	}
	if cfg.MaxConns < 1 || cfg.MinConns < 0 || cfg.MinConns > cfg.MaxConns {
		return nil, fmt.Errorf("database pool requires max connections >= 1 and min connections between 0 and max")
	}
	if cfg.ConnectTimeout <= 0 || cfg.MaxLifetime < 0 || cfg.MaxIdleTime < 0 {
		return nil, fmt.Errorf("database timeouts and connection lifetimes are invalid")
	}
	dsn := (&url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(cfg.User, cfg.Password),
		Host:   net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)),
		Path:   "/" + cfg.Name,
	}).String()
	poolConfig, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("connect to database: %w", err)
	}
	poolConfig.MaxConns = int32(cfg.MaxConns)
	poolConfig.MinConns = int32(cfg.MinConns)
	poolConfig.MaxConnLifetime = cfg.MaxLifetime
	poolConfig.MaxConnIdleTime = cfg.MaxIdleTime
	poolConfig.ConnConfig.ConnectTimeout = cfg.ConnectTimeout

	db, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("connect to database: %w", err)
	}
	if err := db.Ping(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	schema, err := schemaFS.ReadFile("sql/products.sql")
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("read database schema: %w", err)
	}
	for _, statement := range strings.Split(string(schema), ";") {
		if strings.TrimSpace(statement) == "" {
			continue
		}
		if _, err := db.Exec(ctx, statement); err != nil {
			db.Close()
			return nil, fmt.Errorf("apply database schema: %w", err)
		}
	}
	logger.Info("Connected to PostgreSQL", gecho.Field("host", cfg.Host), gecho.Field("database", cfg.Name))
	return db, nil
}
