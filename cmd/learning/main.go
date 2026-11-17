package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"odyss/internal/auth"
	"odyss/internal/domain"
	"odyss/internal/learning"
	"odyss/internal/neural"
	"odyss/internal/platform"
	"odyss/migrations"
	"os"
	"time"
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
	cfg := domain.DefaultConfig()
	cfg.RecommendationMode = platform.Env("RECOMMENDER_MODE", "rules")
	if value := os.Getenv("ALGORITHM_CONFIG"); value != "" {
		if err := json.Unmarshal([]byte(value), &cfg); err != nil {
			return err
		}
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	ctx := context.Background()
	db, err := platform.OpenDB(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	if err = migrations.Apply(ctx, db, "learning"); err != nil {
		return err
	}
	store := learning.Store{DB: db}
	if err = store.Seed(ctx); err != nil {
		return err
	}
	app := learning.App{Store: store, Config: cfg, Content: learning.ContentClient{BaseURL: platform.Env("CONTENT_URL", "http://localhost:8081"), Token: platform.Env("SERVICE_TOKEN", "local-service-token"), HTTP: &http.Client{Timeout: 8 * time.Second}}}
	client := &neural.Client{BaseURL: platform.Env("LSTM_URL", "http://localhost:8083"), Token: platform.Env("LSTM_SERVICE_TOKEN", "local-lstm-token"), HTTP: &http.Client{Timeout: 1500 * time.Millisecond}}
	app.NeuralClient = client
	app.Recommender = neural.HybridRecommender{Predictor: client}
	identity, err := auth.New(db, platform.Env("WEB_ORIGIN", "http://localhost:5173"))
	if err != nil {
		return err
	}
	mailCtx, stopMailer := context.WithCancel(ctx)
	defer stopMailer()
	if !identity.RecoveryDisabled {
		go identity.RunMailer(mailCtx)
	}
	return platform.Listen(platform.Env("ADDR", ":8082"), learning.API{App: app, Auth: identity}.Handler())
}
