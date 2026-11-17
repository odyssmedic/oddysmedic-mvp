package main

import (
	"context"
	"log/slog"
	"odyss/internal/content"
	"odyss/internal/platform"
	"odyss/migrations"
	"os"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("startup", "error", err)
		os.Exit(1)
	}
}
func run() error {
	if err := platform.CheckEnvironment(); err != nil {
		return err
	}
	ctx := context.Background()
	db, err := platform.OpenDB(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	if err = migrations.Apply(ctx, db, "content"); err != nil {
		return err
	}
	store := content.Store{DB: db}
	if err = store.Seed(ctx); err != nil {
		return err
	}
	return platform.Listen(platform.Env("ADDR", ":8081"), content.API{Store: store}.Handler())
}
