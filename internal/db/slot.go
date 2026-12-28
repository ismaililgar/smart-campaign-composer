package db

// Stub: the slots of the channels are not written yet.

import (
	"context"
	"time"
)

// Slot is the time a worker was given, or not, to send one message of a channel.
type Slot struct {
	Given bool
	Wait  time.Duration
	Read  time.Time // just before the clock of the database was read
}

func (q *Queue) Slot(context.Context, string) (Slot, error) { return Slot{}, nil }
