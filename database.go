package main

import (
	"fmt"
	"sync"

	"github.com/Freshify-HHS-ICT/backend/structs"
	"github.com/MonkyMars/gecho"
	"github.com/mamabloemetjes/mdatabase"
)

var once sync.Once
var db *mdatabase.DB

func GetDB() *mdatabase.DB {
	return db
}

func Init(logger *gecho.Logger, cfg *structs.Config) {
	once.Do(func() {
		dbConn, err := mdatabase.Connect(logger, mdatabase.Config{
			Host:         cfg.Database.Host,
			Port:         cfg.Database.Port,
			User:         cfg.Database.User,
			Password:     cfg.Database.Password,
			Name:         cfg.Database.Name,
			MaxConns:     cfg.Database.MaxConns,
			MinConns:     cfg.Database.MinConns,
			MaxLifetime:  cfg.Database.MaxLifetime,
			MaxIdleTime:  cfg.Database.MaxIdleTime,
			ReadTimeout:  cfg.Database.ReadTimeout,
			WriteTimeout: cfg.Database.WriteTimeout,
		})

		if err != nil {
			fmt.Errorf("failed to connect to database: %w", err)
		}

		db = dbConn
	})
}
