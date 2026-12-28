// Package sending takes the queued messages and gives them to the provider.
//
// For each message, in the loop of its channel: a free place among the requests,
// a slot, the wait for it, the check of lease and permission, the request, the
// result. No transaction is open while the provider answers.
//
// A slot holds one of the places all workers share. It is given back with the
// answer. The place of a request without one is freed beside the loops, once the
// provider answers again.
package sending

import (
	"context"
	"log"
	"math/rand/v2"
	"net/http"
	"slices"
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

	lostLook   = 500 * time.Millisecond  // until the next look for lost places
	probeLimit = 2 * time.Second         // of the question whether the provider answers
	settle     = 1100 * time.Millisecond // after its answer: what was on the way has arrived
	fewCut     = 4                       // connections of a channel cut between two looks; 1% of the requests is 1 or 2

	firstWait   = 2 * time.Second   // after the first send that failed for the moment
	longestBase = 200 * time.Second // of the growing wait, before the random part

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
	queue    *db.Queue
	url      string // of the messages
	readyURL string
	client   *http.Client
	cut      cutPlaces
}

// cutPlaces are the places of requests whose connection ended without an answer.
// They are freed like lost ones, but need not be lost first. They count as late
// only if the provider was away meanwhile or more than fewCut are cut at once: one
// that is ready and drops some would slow its channel down for good.
type cutPlaces struct {
	mu   sync.Mutex
	held []cutPlace
}

type cutPlace struct {
	channel string
	slot    db.Slot
	away    bool // a question to the provider failed since
}

func (c *cutPlaces) add(channel string, slot db.Slot) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.held = append(c.held, cutPlace{channel: channel, slot: slot})
}

// all returns what was added so far.
func (c *cutPlaces) all() []cutPlace {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.held)
}

// providerAway marks all that were added so far.
func (c *cutPlaces) providerAway() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.held {
		c.held[i].away = true
	}
}

// drop forgets the first n.
func (c *cutPlaces) drop(n int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.held = slices.Delete(c.held, 0, n)
}

// New returns a Sender of the messages of q to the provider at providerURL.
func New(q *db.Queue, providerURL string, o Options) *Sender {
	if o.Timeout == 0 {
		o.Timeout = db.RequestTime
	}
	base := strings.TrimRight(providerURL, "/")
	return &Sender{queue: q, url: base + "/messages", readyURL: base + "/readyz", client: newClient(o.Timeout)}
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
	var work sync.WaitGroup
	for _, channel := range channels {
		work.Go(func() { s.runChannel(ctx, ends, channel) })
	}
	work.Go(func() { s.freeLost(ctx) })
	work.Wait()
}

var channels = []string{"sms", "email"}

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
		if slot.Blocked {
			// Back unsent: a lease that ran out without a result would look as if
			// the message may have arrived.
			s.finish(ends.finish, m, db.Result{Outcome: "not_sent", Reason: "the channel waits"}, time.Time{}, until)
			break
		}
		if !ok {
			continue
		}
		call, cancel := dbCall(ends.begin)
		decision, err := s.queue.Check(call, m)
		cancel()
		verdict := decision.Verdict
		checked := time.Now()
		if err != nil {
			log.Print(err)
			s.giveBack(ends.finish, m.Channel, slot)
			time.Sleep(pause)
			continue
		}
		if verdict != db.MaySend {
			s.giveBack(ends.finish, m.Channel, slot)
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
				result, left := s.post(m)
				switch left {
				case over:
					s.giveBack(ends.finish, m.Channel, slot)
				case cut:
					s.cut.add(m.Channel, slot)
				case timedOut: // held until it is lost
				}
				defer free()
				switch {
				case result.Outcome == "rate_limited":
					// The channel waits, the message does not. The wait is written
					// first: until then the message stays held, and nobody takes it
					// while the channel does not wait yet.
					wait := result.Wait
					result.Wait = 0
					if !s.persist(ends.finish, until, func(call context.Context) error {
						return s.queue.Block(call, m.Channel, wait)
					}) {
						return
					}
				default:
					result = afterSend(result, decision, time.Since(checked))
				}
				s.finish(ends.finish, m, result, sentAt, until)
			})
			if !<-onTime {
				s.giveBack(ends.finish, m.Channel, slot)
				continue // a new slot and a new check, unless stopped for too long
			}
			return
		case db.NotPermitted:
			s.finish(ends.finish, m, db.Result{State: "skipped", Outcome: "no_permission", Reason: "no permission"},
				time.Time{}, until)
		case db.Unsure:
			s.finish(ends.finish, m, db.Result{State: "uncertain", Outcome: "no_permission",
				Reason: "no permission; an earlier attempt may have arrived"}, time.Time{}, until)
		case db.Close:
			s.finish(ends.finish, m, decision.Final, time.Time{}, until)
		case db.LeaseOver: // no longer ours: nothing to write
		}
		break
	}
	free()
}

// afterSend is what the answer to a send makes of the message, by what the
// check before it found, that long ago.
func afterSend(r db.Result, d db.Decision, since time.Duration) db.Result {
	switch {
	case r.Outcome == "refused" && d.MayHaveArrived:
		// An earlier request may have arrived, so this refusal is not the end.
		r.State, r.Wait = "", db.AskAfter
	case r.State == "":
		// Never past the hour: then it is due, to be closed.
		r.Wait = max(min(growingWait(d.Tries), d.SendLeft-since), 0)
	}
	return r
}

// growingWait is the wait after a send that failed for the moment, when tries
// earlier ones did too: 2 s, doubled each time up to 200 s, and up to half of it
// more at random, so that what failed together does not come back together.
func growingWait(tries int) time.Duration {
	wait := firstWait
	for range tries {
		if wait >= longestBase {
			break
		}
		wait *= 2
	}
	wait = min(wait, longestBase)
	return min(wait+rand.N(wait/2), db.MaxWait)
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
	case slot.Blocked: // nothing to wait for: what is held goes back at once
	case !slot.Given:
		time.Sleep(max(slot.Wait, minWait))
	default:
		// Counted from here, after the database read its clock: never early.
		time.Sleep(slot.Wait)
	}
	return slot, err == nil && slot.Given
}

// giveBack frees the place of slot: its request is answered, or none was made.
// If the database fails, the place is lost later and freed as such.
func (s *Sender) giveBack(end context.Context, channel string, slot db.Slot) {
	call, cancel := dbCall(end)
	defer cancel()
	if err := s.queue.Free(call, channel, slot); err != nil {
		log.Print(err)
	}
}

// freeLost frees, until ctx ends, the places whose request got no answer in time,
// of this worker or another, and those of this worker whose connection was cut. It does so only once the provider has answered a
// question asked after they were lost, and settle has passed since: what waited
// in the network with those requests has arrived by then.
func (s *Sender) freeLost(ctx context.Context) {
	probe := newProbe()
	for sleep(ctx, lostLook) {
		lost := map[string][]db.Slot{}
		for _, channel := range channels {
			call, cancel := dbCall(ctx)
			places, err := s.queue.Lost(call, channel)
			cancel()
			if err != nil {
				log.Print(err)
			}
			if len(places) > 0 {
				lost[channel] = places
			}
		}
		ended := s.cut.all()
		if len(lost)+len(ended) == 0 {
			continue
		}
		if !s.providerAnswers(ctx, probe) {
			s.cut.providerAway()
			continue
		}
		if !sleep(ctx, settle) {
			continue
		}
		cuts := map[string]int{}
		for _, c := range ended {
			cuts[c.channel]++
		}
		for _, c := range ended {
			if c.away || cuts[c.channel] > fewCut {
				lost[c.channel] = append(lost[c.channel], c.slot)
			} else {
				s.giveBack(ctx, c.channel, c.slot)
			}
		}
		s.cut.drop(len(ended))
		for channel, places := range lost {
			for _, place := range places {
				call, cancel := dbCall(ctx)
				if err := s.queue.Late(call, channel, place); err != nil {
					log.Print(err)
				}
				cancel()
			}
		}
	}
}

// sleep waits for d and says whether ctx has not ended.
func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
	return ctx.Err() == nil
}

// finish writes the result of the attempt. A write that did arrive is not
// written twice: the queue refuses the second.
func (s *Sender) finish(ctx context.Context, m db.Leased, r db.Result, sentAt, until time.Time) {
	s.persist(ctx, until, func(call context.Context) error {
		if !sentAt.IsZero() {
			r.SentAgo = time.Since(sentAt)
		}
		_, err := s.queue.Finish(call, m, r)
		return err
	})
}

// persist calls write, again and again while the database fails, the lease lasts
// and ctx has not ended, and says whether it was written.
func (s *Sender) persist(ctx context.Context, until time.Time, write func(context.Context) error) bool {
	for {
		call, cancel := dbCall(ctx)
		err := write(call)
		cancel()
		if err == nil {
			return true
		}
		log.Print(err)
		if !time.Now().Before(until) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(pause):
		}
	}
}

// dbCall is the context of one call of the database, which ends with end too.
func dbCall(end context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(end, dbLimit)
}
