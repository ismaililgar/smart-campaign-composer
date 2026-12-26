// Command api migrates and seeds the database, then serves the HTTP API and the
// web app.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
	"campaign-composer/internal/httpapi"
	"campaign-composer/internal/seed"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL is not set")
	}
	staticDir := os.Getenv("STATIC_DIR")
	if staticDir == "" {
		return errors.New("STATIC_DIR is not set")
	}

	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer pool.Close()
	if err := db.Setup(ctx, pool, seed.Today(time.Now())); err != nil {
		return fmt.Errorf("database setup: %w", err)
	}

	server := &http.Server{
		Addr:              ":8080",
		Handler:           httpapi.New(db.NewStore(pool), os.DirFS(staticDir)),
		ReadHeaderTimeout: 5 * time.Second,
	}
	failed := make(chan error, 1)
	go func() { failed <- server.ListenAndServe() }()
	log.Printf("listening on %s", server.Addr)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdownCtx)
	}
}
