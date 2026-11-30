package main

import (
	"flag"
	"log"

	"keel/server/internal/config"
	"keel/server/internal/platform/database"
)

func main() {
	configPath := flag.String("config", "../configs/server.local.yaml", "path to server configuration")
	flag.Parse()
	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatal(err)
	}
	if err := database.Migrate(cfg.Database.DSN); err != nil {
		log.Fatal(err)
	}
	log.Print("database migrations are up to date")
}
