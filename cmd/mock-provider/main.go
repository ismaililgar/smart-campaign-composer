// Command mock-provider imitates the service that sends SMS and email. It
// makes its database at the start and serves with the rights of its own role.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/provider"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	listen := func() (net.Listener, error) { return net.Listen("tcp", ":8080") }
	if err := run(ctx, os.Getenv, listen); err != nil {
		log.Fatal(err)
	}
}

// run serves until ctx ends. It opens its listener only after the database is
// prepared.
func run(ctx context.Context, getenv func(string) string, listen func() (net.Listener, error)) error {
	s, err := readSettings(getenv)
	if err != nil {
		return err
	}
	if err := provider.Prepare(ctx, s.owner, s.own); err != nil {
		return err
	}
	pool, err := pgxpool.NewWithConfig(ctx, s.own)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer pool.Close()

	listener, err := listen()
	if err != nil {
		return err
	}
	server := &http.Server{Handler: provider.New(pool, s.options), ReadHeaderTimeout: 5 * time.Second}
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()
	log.Printf("listening on %s", listener.Addr())

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		// A delayed answer may take longer than the stop waits; it is cut off.
		if err := server.Shutdown(shutdownCtx); !errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		return server.Close()
	}
}
