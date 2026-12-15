// Command app is the YourSpotify-extended server: a Go rewrite of your_spotify
// with a Spotify MCP server.
//
//	app serve          HTTP server, trackers (default)
//	app migrate        run database migrations only
//	app import-mongo   copy data from the your_spotify MongoDB (MONGO_URI)
//	app compare        compare stats with a running your_spotify instance
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"yourspotify-extended/internal/config"
	"yourspotify-extended/internal/db"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(log)

	cmd := "serve"
	args := os.Args[1:]
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		fail(log, "configuration", err)
	}

	switch cmd {
	case "serve":
		err = serve(ctx, cfg, log)
	case "migrate":
		err = migrate(ctx, cfg)
	case "import-mongo":
		err = importMongo(ctx, cfg, log, args)
	case "compare":
		err = compare(ctx, cfg, log, args)
	case "healthcheck":
		err = healthcheck(cfg)
	default:
		err = fmt.Errorf("unknown command %q (serve, migrate, import-mongo, compare, healthcheck)", cmd)
	}
	if err != nil {
		fail(log, cmd, err)
	}
}

func fail(log *slog.Logger, what string, err error) {
	log.Error(what+" failed", "err", err)
	os.Exit(1)
}

func migrate(ctx context.Context, cfg *config.Config) error {
	if cfg.DatabaseURL == "" {
		return fmt.Errorf("DATABASE_URL is missing")
	}
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	return db.Migrate(ctx, pool)
}
