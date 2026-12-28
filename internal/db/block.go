package db

import (
	"context"
	"time"
)

// Block makes channel wait: no slot of it is given for that long.
func (q *Queue) Block(ctx context.Context, channel string, wait time.Duration) error {
	return nil
}
