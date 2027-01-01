package main

import (
	"context"
	"embed"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/PaulChristophel/agartha/server/config"
	"github.com/PaulChristophel/agartha/server/credentials"
	"github.com/PaulChristophel/agartha/server/db"
	"github.com/PaulChristophel/agartha/server/routes"
	"github.com/akamensky/argparse"
)

//go:embed web/dist/*
var dist embed.FS

//go:embed CHANGELOG.md
var changes []byte

//	@title			Agartha API
//	@version		1.0
//	@description	This is the Agartha API Backend

//	@contact.name	API Support
//	@contact.url	https://github.com/PaulChristophel/agartha/issues
//	@contact.email	kind.frog8344@fastmail.com

//	@license.name	AGPL 3.0
//	@license.url	https://www.gnu.org/licenses/agpl-3.0.html#license-text

// @securityDefinitions.apikey	Bearer
// @in							header
// @name						Authorization
// @description				Type "Bearer" followed by a space and JWT token.
func main() {
	// Create new parser object
	parser := argparse.NewParser("agartha", "A web frontend for Salt and API for the Salt database.")

	// Define commands
	migrateCmd := parser.NewCommand("migrate", "Run migrations.")
	serveCmd := parser.NewCommand("serve", "Creates a listener service that runs the server.")
	reencryptCmd := parser.NewCommand("reencrypt", "Encrypts the stored credentials and second factors that need credentials.old_key with credentials.key, and reports those that can't be decrypted.")
	versionCmd := parser.NewCommand("version", "Returns the version of the server.")

	// Parse input
	err := parser.Parse(os.Args)
	if err != nil || len(os.Args) <= 1 {
		// In case of error or no arguments, print usage
		fmt.Print(parser.Usage(err))
		return
	}

	// Initialize config
	err = config.InitConfig()
	if err != nil {
		fmt.Print(err)
		return
	}

	// Handle commands
	switch {
	case migrateCmd.Happened():
		if err := config.AgarthaConfig.ValidateDatabase(); err != nil {
			log.Fatalf("Invalid configuration: %v", err)
		}
		if err := db.ConnectToDatabase(config.AgarthaConfig.DB); err != nil {
			log.Fatalf("Database connection failed: %v", err)
		}
		if err := db.RunMigrations(config.AgarthaConfig.DB); err != nil {
			log.Fatalf("Migration failed: %v", err)
		}
		log.Println("Migration completed successfully.")
	case serveCmd.Happened():
		if err := config.AgarthaConfig.ValidateForServe(); err != nil {
			log.Fatalf("Invalid configuration: %v", err)
		}
		if err := db.ConnectToDatabase(config.AgarthaConfig.DB); err != nil {
			log.Fatalf("Database connection failed: %v", err)
		}
		err = routes.Router(dist, changes, *config.AgarthaConfig)
		if err != nil {
			log.Fatalf("Server failed: %v", err)
		}
	case reencryptCmd.Happened():
		if err := config.AgarthaConfig.ValidateForReencrypt(); err != nil {
			log.Fatalf("Invalid configuration: %v", err)
		}
		if err := db.ConnectToDatabase(config.AgarthaConfig.DB); err != nil {
			log.Fatalf("Database connection failed: %v", err)
		}
		if err := reencrypt(config.AgarthaConfig.Credentials); err != nil {
			log.Fatal(err)
		}
	case versionCmd.Happened():
		routes.PrintVersion()
	default:
		log.Printf("Unknown command\n")
		log.Println(parser.Usage(nil))
		os.Exit(1)
	}
}

// reencrypt fails if it didn't get through, or if some secrets can't be decrypted.
func reencrypt(options config.CredentialOptions) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	box := credentials.NewBox(options.KeyBytes(), options.DeliveryKeyBytes())
	box.AcceptOld(options.OldKeyBytes())
	report, err := box.Reencrypt(ctx, db.DB)
	if err != nil {
		return fmt.Errorf("stopped after encrypting %d secrets again; run it again to go on: %w", report.Changed, err)
	}
	log.Println(report)
	if count := len(report.Unreadable); count > 0 {
		return fmt.Errorf("%d secrets can't be decrypted; keep all keys, and set credentials.old_key to the one that they were encrypted with", count)
	}
	return nil
}
