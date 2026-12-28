package db_test

// Nothing of a channel that waits is taken.

import (
	"testing"
	"time"
)

// Row 5b: the other channel goes on.
func TestNothingOfAWaitingChannelIsTaken(t *testing.T) {
	t.Parallel()
	f, q := queued(t, 1)
	block(t, q, "sms", time.Hour)
	if got := take(t, q, "sms", 10); len(got) != 0 {
		t.Errorf("took %d SMS while their channel waits", len(got))
	}
	if got := queryInt(t, f.pool, "SELECT count(*) FROM attempts"); got != 0 {
		t.Errorf("%d attempts recorded during the wait", got)
	}
	if got := take(t, q, "email", 10); len(got) != 1 {
		t.Errorf("took %d emails, want 1", len(got))
	}
}
