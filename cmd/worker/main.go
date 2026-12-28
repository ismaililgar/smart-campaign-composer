// Command worker sends the messages of the approved campaigns to the provider.
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Getenv); err != nil {
		log.Fatal(err)
	}
}

// run sends until ctx ends. Stub: it does nothing yet.
func run(ctx context.Context, getenv func(string) string) error { return nil }
