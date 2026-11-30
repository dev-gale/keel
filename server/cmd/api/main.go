package main

import (
	"context"
	"flag"
	"log"

	"keel/server/internal/app"
)

func main() {
	configPath := flag.String("config", "../configs/server.local.yaml", "path to server configuration")
	flag.Parse()
	if err := app.Run(context.Background(), *configPath); err != nil {
		log.Fatal(err)
	}
}
