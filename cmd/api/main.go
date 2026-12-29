// Command api brings the database up to date as its owner, then serves the HTTP
// API and the web app with the rights of the app only.
package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
	"campaign-composer/internal/httpapi"
	"campaign-composer/internal/mockllm"
	"campaign-composer/internal/seed"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	listen := func() (net.Listener, error) { return net.Listen("tcp", ":8080") }
	if err := run(ctx, os.Getenv, listen); err != nil {
		log.Fatal(err)
	}
}

// run serves until ctx ends. It reads its settings with getenv and opens its
// listener only after the database is prepared.
func run(ctx context.Context, getenv func(string) string, listen func() (net.Listener, error)) error {
	s, err := readSettings(getenv)
	if err != nil {
		return err
	}
	// The mock is the only model there is so far.
	// With this pause the mock takes 1 to 2 seconds for a text, so that the
	// marketer sees it being written, as with a real model.
	model := mockllm.Paced(25 * time.Millisecond)
	return serve(ctx, s, httpapi.LLM{Client: model, Mock: true, Examples: mockllm.Examples}, listen)
}

// serve is run with the settings read and the model chosen.
func serve(ctx context.Context, s settings, model httpapi.LLM, listen func() (net.Listener, error)) error {
	pool, err := openDatabase(ctx, s)
	if err != nil {
		return err
	}
	defer pool.Close()
	store := db.NewStore(pool)
	campaigns := httpapi.NewCampaigns(store, model)
	// Deferred after the pool: the attempts end while it is still open.
	defer campaigns.Stop()

	listener, err := listen()
	if err != nil {
		return err
	}
	server := &http.Server{
		Handler:           httpapi.New(store, os.DirFS(s.staticDir), campaigns.Routes, httpapi.Metrics(store)),
		ReadHeaderTimeout: 5 * time.Second,
	}
	// Shutdown waits for open responses, and a stream stays open while its
	// text is written.
	server.RegisterOnShutdown(campaigns.EndStreams)
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()
	log.Printf("listening on %s", listener.Addr())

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
// and, if asked to, the workers log in. The connections of the owner are closed when it returns.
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
	if err := db.SetAppPassword(ctx, owner, s.app.ConnConfig.Password); err != nil {
		return err
	}
	if s.worker == nil {
		return nil
	}
	return db.SetWorkerPassword(ctx, owner, s.worker.ConnConfig.Password)
}
