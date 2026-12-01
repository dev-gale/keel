package main

import (
	"flag"
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"

	"keel/server/internal/platform/database"
)

func main() {
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "Usage: set MIGRATION_DATABASE_DSN to a PostgreSQL URL naming the new database; run migrate with no arguments.")
	}
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}

	dsn := strings.TrimSpace(os.Getenv("MIGRATION_DATABASE_DSN"))
	u, err := url.Parse(dsn)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || strings.TrimPrefix(u.Path, "/") == "" {
		log.Fatal("MIGRATION_DATABASE_DSN must be a PostgreSQL URL with an explicit database name")
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || query.Has("dbname") || query.Has("database") || query.Has("service") {
		log.Fatal("MIGRATION_DATABASE_DSN must specify the database in the URL path only")
	}
	if err := database.Migrate(dsn); err != nil {
		// Driver errors can include the connection URL (and password).
		log.Fatal("database migration failed; check connectivity, role permissions, and migration state")
	}
	log.Print("database migrations are up to date")
}
