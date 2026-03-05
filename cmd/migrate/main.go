package main

import (
	"context"
	"log"
	"os"

	"testovoe/internal/config"
	"testovoe/internal/db"
)

func main() {
	configPath := os.Getenv("CONFIG_PATH")
	if configPath == "" {
		configPath = "config/config.yaml"
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	mysqlDB, err := db.NewMySQL(context.Background(), cfg.MySQL)
	if err != nil {
		log.Fatalf("connect mysql: %v", err)
	}
	defer mysqlDB.Close()

	if err := db.RunMigrations(context.Background(), mysqlDB, "migrations"); err != nil {
		log.Fatalf("run migrations: %v", err)
	}
	log.Println("migrations applied")
}
