// Command api brings the database up to date as its owner, then serves the HTTP
// API and the web app with the rights of the app only.
package main

import (
	"context"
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
	s, err := readSettings(os.Getenv)
	if err != nil {
		return err
	}
	pool, err := openDatabase(ctx, s)
	if err != nil {
		return err
	}
	defer pool.Close()

	server := &http.Server{
		Addr:              ":8080",
		Handler:           httpapi.New(db.NewStore(pool), os.DirFS(s.staticDir)),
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

// openDatabase prepares the database as its owner and returns the pool of the
// server.
func openDatabase(ctx context.Context, s settings) (*pgxpool.Pool, error) {
	if err := prepare(ctx, s); err != nil {
		return nil, err
	}
	pool, err := pgxpool.NewWithConfig(ctx, s.app)
	if err != nil {
		return nil, fmt.Errorf("database: %w", err)
	}
	return pool, nil
}

// prepare migrates the database, adds the people if asked to, and lets the app
// log in. The connections of the owner are closed when it returns.
func prepare(ctx context.Context, s settings) error {
	owner, err := pgxpool.NewWithConfig(ctx, s.owner)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer owner.Close()
	if s.seed {
		err = db.Setup(ctx, owner, seed.Today(time.Now()))
	} else {
		err = db.Migrate(ctx, owner)
	}
	if err != nil {
		return fmt.Errorf("database setup: %w", err)
	}
	return db.SetAppPassword(ctx, owner, s.app.ConnConfig.Password)
}
