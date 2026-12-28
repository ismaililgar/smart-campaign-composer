// Command worker sends the messages of approved campaigns to the provider, with
// the rights of its own role. Several may run at once.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
	"campaign-composer/internal/sending"
)

func main() {
	// Every signal is taken until the process ends, so a second one does not
	// kill what is being finished.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Getenv); err != nil {
		log.Fatal(err)
	}
}

// run sends until ctx ends and what it holds is finished. It reads its settings
// with getenv. It does not wait for the database or the provider to be there:
// the sender asks again until they are.
func run(ctx context.Context, getenv func(string) string) error {
	s, err := readSettings(getenv)
	if err != nil {
		return err
	}
	pool, err := pgxpool.NewWithConfig(ctx, s.database) // connects when first used
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	// The pool is left to the end of the process: closing it waits for
	// connections to a database that has gone silent, and a stop has to end.

	log.Print("sending")
	sending.New(db.NewQueue(pool), s.providerURL, sending.Options{}).Run(ctx)
	log.Print("stopped")
	return nil
}
