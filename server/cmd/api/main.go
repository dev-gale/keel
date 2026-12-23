package main

import (
	"context"
	"flag"
	"log"
	"os"

	"keel/server/internal/app"
)

func main() {
	configPath := flag.String("config", "../configs/server.local.yaml", "path to server configuration")
	plaintext := flag.Bool("plaintext", false, "disable application-layer payload encryption (local/debug only)")
	flag.Parse()
	if *plaintext {
		if err := os.Setenv("PAYLOAD_ENCRYPTION", "disabled"); err != nil {
			log.Fatal(err)
		}
	}
	if err := app.Run(context.Background(), *configPath); err != nil {
		log.Fatal(err)
	}
}
