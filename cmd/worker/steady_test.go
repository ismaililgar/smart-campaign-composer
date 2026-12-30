package main

import (
	"context"
	"syscall"
	"testing"
	"time"
)

// moving wants at to be moved three times within 5 s.
func (d *deployment) moving(when string) {
	d.t.Helper()
	moves, last := -1, ""
	for deadline := time.Now().Add(5 * time.Second); moves < 3; time.Sleep(50 * time.Millisecond) {
		if at := d.steadyAt(); at != "" && at != last {
			moves, last = moves+1, at
		}
		if time.Now().After(deadline) {
			d.t.Fatalf("%s: the steady clock is not moved again and again", when)
		}
	}
}

func (d *deployment) steadyAt() (at string) {
	d.t.Helper()
	err := d.owner.QueryRow(context.Background(), "SELECT coalesce(at::text, '') FROM steady_clock").Scan(&at)
	if err != nil {
		d.t.Fatal(err)
	}
	return at
}

// Also while it finishes what it holds: its waits are measured by this clock.
func TestLoginOfTheWorkerThatMovesTheSteadyClock(t *testing.T) {
	t.Parallel()
	d := deploy(t, 1)
	d.listen("127.0.0.1:0")
	release := d.hold(false)
	p := d.spawn()
	d.until("requests", func() bool { return d.asked() == d.messages })
	d.moving("sending")
	p.gone = true
	p.command.Process.Signal(syscall.SIGTERM)
	time.Sleep(200 * time.Millisecond)
	d.moving("told to stop, with requests open")
	release()
	p.terminate(t, 10*time.Second)
	left := d.steadyAt()
	time.Sleep(time.Second)
	if now := d.steadyAt(); now != left {
		t.Errorf("the steady clock went from %s to %s with no process", left, now)
	}
}
