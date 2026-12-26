package db_test

import (
	"context"
	"testing"
)

// Test 27: the first attempt of a new campaign ends as a claimed one does.
func TestTheFirstAttemptEndsAfter70Seconds(t *testing.T) {
	owner, store := campaigns(t)
	id := create(t, store, "a brief").ID
	var seconds float64
	err := owner.QueryRow(context.Background(),
		"SELECT extract(epoch FROM attempt_ends_at - now()) FROM campaigns WHERE id = $1", id).Scan(&seconds)
	if err != nil || seconds <= 60 || seconds > 70 {
		t.Errorf("the attempt ends in %v s, %v; want 70 s", seconds, err)
	}
}
