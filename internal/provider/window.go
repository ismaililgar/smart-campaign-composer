package provider

import (
	"context"
	"time"
)

// limit is how many messages a channel passes in a second.
const limit = 100

// window is what this process knows about the messages it passed on one
// channel, by its own monotonic clock. The database judges by the time of its
// clock at the judging; that clock can be set forward, and a message is only
// delivered when its commit ends. So a request passes only if the window has
// room too.
//
// All of it, free and done included, is used in the turn: one judging at a time.
type window struct {
	turn chan struct{}
	// committed is a ring of the times at which the last passed messages were
	// known to be committed; next is the oldest of them.
	committed [limit]time.Time
	next      int
	// unknown counts the judgings that ended with an error: their message may
	// have passed, after all those in committed.
	unknown int
	// The last judging of this process on the channel that succeeded: the id of
	// its record, and a time of the machine after its commit.
	lastID, lastSince int64
}

func newWindow() *window { return &window{turn: make(chan struct{}, 1)} }

// enter waits for the turn, as long as ctx lasts.
func (w *window) enter(ctx context.Context) error {
	select {
	case w.turn <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (w *window) leave() { <-w.turn }

// free says whether the 100th message before the next one was committed more
// than 1 s ago.
func (w *window) free() bool {
	if w.unknown == limit {
		return false
	}
	// A place that was never filled holds the zero time, long ago.
	return time.Since(w.committed[(w.next+w.unknown)%limit]) > time.Second
}

// done takes the result of a judging. One that succeeded had the lock of the
// channel, so every earlier one was decided by then: the messages of unknown
// fate count as committed now.
func (w *window) done(passed bool, err error) {
	if err != nil {
		w.unknown = min(w.unknown+1, limit)
		return
	}
	for ; w.unknown > 0; w.unknown-- {
		w.add()
	}
	if passed {
		w.add()
	}
}

func (w *window) add() {
	w.committed[w.next] = time.Now()
	w.next = (w.next + 1) % limit
}
