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
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/claude"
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
// listener only after the database is prepared and the steady clock moves.
func run(ctx context.Context, getenv func(string) string, listen func() (net.Listener, error)) error {
	s, err := readSettings(getenv)
	if err != nil {
		return err
	}
	return serve(ctx, s, chooseModel(s), listen)
}

// chooseModel is Claude if there is a key, else the mock. The choice holds for
// the life of the process: after an error of Claude the mock never answers in
// its place.
func chooseModel(s settings) httpapi.LLM {
	if s.llmKey != "" {
		client := claude.New(claude.Config{Key: s.llmKey, Model: s.llmModel, BaseURL: s.llmBaseURL})
		log.Printf("the model %s answers", client.Model())
		return httpapi.LLM{Client: client, Name: client.Model()}
	}
	log.Print("the mock LLM answers")
	// With this pause the mock takes 1 to 2 seconds for a text, so that the
	// marketer sees it being written, as with a real model.
	return httpapi.LLM{Client: mockllm.Paced(25 * time.Millisecond), Name: "mock", Mock: true, Examples: mockllm.Examples}
}

// serve is run with the settings read and the model chosen.
func serve(ctx context.Context, s settings, model httpapi.LLM, listen func() (net.Listener, error)) error {
	pool, err := openDatabase(ctx, s)
	if err != nil {
		return err
	}
	defer pool.Close()
	// The clock of the waits is kept until the server has ended, and ends while
	// the pool is still open.
	keeping, stopKeeping := context.WithCancel(context.WithoutCancel(ctx))
	var clock sync.WaitGroup
	clock.Go(func() { db.KeepTime(keeping, pool) })
	defer func() {
		stopKeeping()
		clock.Wait()
	}()
	// An attempt of the LLM must not begin before the clock has started.
	db.TimeMoves(ctx, pool)
	if ctx.Err() != nil {
		return nil
	}
	store := db.NewStore(pool)
	store.Model = model.Name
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
