package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"time"

	"yourspotify-extended/internal/config"
	"yourspotify-extended/internal/db"
	"yourspotify-extended/internal/mongoimport"
)

// importMongo copies the your_spotify MongoDB into PostgreSQL (read-only on
// Mongo, safe to run again: existing users and plays are kept).
func importMongo(ctx context.Context, cfg *config.Config, log *slog.Logger, args []string) error {
	fs := flag.NewFlagSet("import-mongo", flag.ContinueOnError)
	mongoURI := fs.String("mongo", cfg.MongoURI, "MongoDB URI incl. database, e.g. mongodb://host:27017/your_spotify (default MONGO_URI)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *mongoURI == "" {
		return errors.New("MONGO_URI or --mongo is required")
	}
	if cfg.DatabaseURL == "" {
		return errors.New("DATABASE_URL is missing")
	}
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}
	start := time.Now()
	res, err := mongoimport.Run(ctx, *mongoURI, pool, log)
	if err != nil {
		return err
	}
	log.Info("import finished", "duration", time.Since(start).Round(time.Second),
		"artists", res.Artists, "albums", res.Albums, "tracks", res.Tracks,
		"users_new", res.UsersNew, "users_kept", res.UsersKept,
		"plays_read", res.PlaysRead, "plays_new", res.PlaysNew, "import_states", res.ImportStates)
	return nil
}
