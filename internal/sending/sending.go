// Package sending takes the queued messages and gives them to the provider.
//
// For each message, in the loop of its channel: a free place among the requests,
// a slot, the wait for it, the check of lease and permission, the request, the
// result. No transaction is open while the provider answers.
package sending

import (
	"context"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"campaign-composer/internal/db"
)

const (
	atOnce  = 10                     // requests of a channel that wait at the same time, and messages taken at once
	idle    = 500 * time.Millisecond // until the next look when nothing is due
	pause   = 200 * time.Millisecond // after an error of the database
	minWait = 5 * time.Millisecond   // before asking again for a slot that was not given
	dbLimit = 5 * time.Second        // of one call of the database

	// After a stop, what is held has to end before compose kills, 20 s after it.
	// No request begins later than beginGrace, and one waits db.RequestTime at
	// most, so results are written until finishGrace. 7 + 10 + 1 = 18 leaves 2 s
	// for the process to end; a test binary with the race detector needs 1 s.
	beginGrace  = 7 * time.Second  // then no slot, check or request is begun
	finishGrace = 18 * time.Second // then no result is written
)

// Options is how a Sender behaves.
type Options struct {
	Timeout time.Duration // of the wait for an answer; 0: db.RequestTime
}

// Sender sends the messages of a queue.
type Sender struct {
	queue  *db.Queue
	url    string
	client *http.Client
}

// New returns a Sender of the messages of q to the provider at providerURL.
func New(q *db.Queue, providerURL string, o Options) *Sender {
	if o.Timeout == 0 {
		o.Timeout = db.RequestTime
	}
	return &Sender{queue: q, url: strings.TrimRight(providerURL, "/") + "/messages", client: newClient(o.Timeout)}
}

// Run sends until ctx ends. Then it takes nothing new, finishes what it holds
// and returns. What it cannot finish in time it drops: the lease ends, and the
// message goes out with the same key.
func (s *Sender) Run(ctx context.Context) {
	begin, cancelBegin := delayed(ctx, beginGrace)
	defer cancelBegin()
	finish, cancelFinish := delayed(ctx, finishGrace)
	defer cancelFinish()
	ends := ends{begin, finish}
	var channels sync.WaitGroup
	for _, channel := range []string{"sms", "email"} {
		channels.Go(func() { s.runChannel(ctx, ends, channel) })
	}
	channels.Wait()
}

// ends is how long after a stop work goes on. Neither has ended before it.
type ends struct {
	begin  context.Context // new slots, checks and requests
	finish context.Context // writing results
}

// delayed returns a context that ends d after ctx has ended. cancel frees what
// it holds.
func delayed(ctx context.Context, d time.Duration) (late context.Context, cancel func()) {
	late, end := context.WithCancel(context.WithoutCancel(ctx))
	stop := context.AfterFunc(ctx, func() {
		select {
		case <-time.After(d):
			end()
		case <-late.Done():
		}
	})
	return late, func() {
		stop()
		end()
	}
}

// runChannel takes the due messages of a channel and hands them over one by one.
// Only the taking stops with ctx: what was taken goes on until ends.
func (s *Sender) runChannel(ctx context.Context, ends ends, channel string) {
	var requests sync.WaitGroup
	defer requests.Wait()
	places := make(chan struct{}, atOnce)
	for ctx.Err() == nil {
		// Counted from before the take, so no lease of the batch ends earlier.
		// After it a message is dropped, also while the database is away.
		until := time.Now().Add(db.LeaseTime)
		call, cancel := dbCall(ends.begin)
		batch, err := s.queue.Take(call, channel, atOnce)
		cancel()
		if err != nil {
			log.Print(err)
		}
		if len(batch) == 0 {
			select {
			case <-ctx.Done():
			case <-time.After(idle):
			}
		}
		for _, m := range batch {
			select {
			case places <- struct{}{}:
				s.handOver(ends, m, until, &requests, func() { <-places })
			case <-ends.begin.Done(): // dropped
			}
		}
	}
}

// handOver brings m to its request, which runs beside the loop, or to its end
// without one. free gives the place of m back.
func (s *Sender) handOver(ends ends, m db.Leased, until time.Time, requests *sync.WaitGroup, free func()) {
	for time.Now().Before(until) && ends.begin.Err() == nil {
		slot, ok := s.waitForSlot(ends.begin, m.Channel)
		if !ok {
			continue
		}
		call, cancel := dbCall(ends.begin)
		verdict, err := s.queue.Check(call, m)
		cancel()
		if err != nil {
			log.Print(err)
			time.Sleep(pause)
			continue
		}
		switch verdict {
		case db.MaySend:
			onTime := make(chan bool, 1) // buffered: the answer does not hold up the request
			requests.Go(func() {
				// The last comparison, in the goroutine of the request: nothing
				// may come between the two.
				if time.Since(slot.Read) > slot.Wait+db.SlotLate || ends.begin.Err() != nil {
					onTime <- false
					return
				}
				onTime <- true
				sentAt := time.Now()
				s.finish(ends.finish, m, s.post(m), sentAt, until)
				free()
			})
			if !<-onTime {
				continue // a new slot and a new check, unless stopped for too long
			}
			return
		case db.NotPermitted:
			s.finish(ends.finish, m, db.Result{State: "skipped", Outcome: "no_permission", Reason: "no permission"},
				time.Time{}, until)
		case db.Unsure:
			s.finish(ends.finish, m, db.Result{State: "uncertain", Outcome: "no_permission",
				Reason: "no permission; an earlier attempt may have arrived"}, time.Time{}, until)
		case db.LeaseOver: // no longer ours: nothing to write
		}
		break
	}
	free()
}

// waitForSlot asks for a slot of channel and waits: until the slot if one was
// given, else until it is worth asking again.
func (s *Sender) waitForSlot(begin context.Context, channel string) (db.Slot, bool) {
	call, cancel := dbCall(begin)
	slot, err := s.queue.Slot(call, channel)
	cancel()
	switch {
	case err != nil:
		log.Print(err)
		time.Sleep(pause)
	case !slot.Given:
		time.Sleep(max(slot.Wait, minWait))
	default:
		// Counted from here, after the database read its clock: never early.
		time.Sleep(slot.Wait)
	}
	return slot, err == nil && slot.Given
}

// finish writes the result of the attempt, again and again while the database
// fails, the lease lasts and ctx has not ended. A write that did arrive is not written twice: the
// queue refuses the second.
func (s *Sender) finish(ctx context.Context, m db.Leased, r db.Result, sentAt, until time.Time) {
	for {
		if !sentAt.IsZero() {
			r.SentAgo = time.Since(sentAt)
		}
		call, cancel := dbCall(ctx)
		_, err := s.queue.Finish(call, m, r)
		cancel()
		if err == nil {
			return
		}
		log.Print(err)
		if !time.Now().Before(until) {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(pause):
		}
	}
}

// dbCall is the context of one call of the database, which ends with end too.
func dbCall(end context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(end, dbLimit)
}
