package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/puneet/cli-auth/internal/auth"
	"github.com/puneet/cli-auth/internal/cli"
	"github.com/puneet/cli-auth/internal/config"
	"github.com/puneet/cli-auth/internal/db"
)

func main() {
	cfg := config.Load()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	database, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to connect to database: %v\n", err)
		os.Exit(1)
	}
	defer database.Close()

	authService := auth.NewService(database, cfg)
	app := cli.NewApp(authService)
	app.Run(ctx)
}
