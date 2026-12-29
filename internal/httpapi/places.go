package httpapi

// This file holds the places for the work that calls the LLM.

import (
	"context"
	"errors"
	"log"
	"net/http"
	"sync"

	"campaign-composer/internal/db"
)

// maxWork is how many pieces of work that call the LLM run at once: each costs
// money. The first text of a segment is part of the segment's piece.
const maxWork = 5 // unless LLM.AtOnce says otherwise

// What the screen says at each door when no place is free for more work.
const (
	busy        = "Şu anda çok sayıda kampanya hazırlanıyor. "
	busyBrief   = busy + "Brief'iniz kaydedilmedi ama burada duruyor; biraz sonra yeniden gönderin."
	busyAnswers = busy + "Cevaplarınız kaydedilmedi ama burada duruyor; biraz sonra yeniden gönderin."
	busyRetry   = busy + "Bu kampanya için yeni bir deneme başlamadı; biraz sonra yeniden deneyin."
	busyContent = busy + "Yeni metin üretilmedi, kampanya olduğu gibi duruyor; biraz sonra yeniden deneyin."

	unavailable = "Şu anda geçici bir sorun var; biraz sonra yeniden deneyin."
)

// errFull: the request would start work and no place is free.
var errFull = errors.New("no place for more work")

// places counts who holds one. A request whose work is still being stored may
// turn out to start none, a repetition for one: others wait for it rather than
// be refused.
type places struct {
	limit    int
	mu       sync.Mutex
	starting int           // requests that are storing their work
	running  int           // pieces of work
	changed  chan struct{} // closed and replaced when a count changes
}

func newPlaces(limit int) *places {
	if limit == 0 {
		limit = maxWork
	}
	return &places{limit: limit, changed: make(chan struct{})}
}

// take takes a place for a request. It is errFull if as many pieces of work run as
// may, and the error of ctx if it ends while that is not yet known.
func (p *places) take(ctx context.Context) error {
	for {
		p.mu.Lock()
		full, free, changed := p.running >= p.limit, p.starting+p.running < p.limit, p.changed
		if free {
			p.starting++
		}
		p.mu.Unlock()
		switch {
		case free:
			return nil
		case full:
			return errFull
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (p *places) count(starting, running int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.starting += starting
	p.running += running
	close(p.changed)
	p.changed = make(chan struct{})
}

// job is a piece of work that calls the LLM.
type job struct {
	run func()
	cut func() // instead of run if the process is stopping
}

// preparation is the work on the attempt of campaign.
func (c *Campaigns) preparation(campaign db.Campaign) *job {
	return &job{run: func() { c.attempt(campaign) }, cut: func() { c.end(campaign) }}
}

// inPlace takes a place and calls start, which stores the work and returns it, or
// nil if there is nothing to run. Without a place it gives the error of take and
// does not call start. The place is given back when the job ends, or here if
// there is none, also when start panics.
func (c *Campaigns) inPlace(ctx context.Context, start func() *job) error {
	if err := c.places.take(ctx); err != nil {
		return err
	}
	var j *job
	defer func() {
		if j == nil {
			c.places.count(-1, 0)
			return
		}
		c.places.count(-1, 1)
		free := func() { c.places.count(0, -1) }
		c.background(func() { defer free(); j.run() }, func() { defer free(); j.cut() })
	}()
	j = start()
	return nil
}

// unplaced is what a request ends with that got no place, for the reason noPlace.
// check reads what became of it, errFull if it would start work; it is called only
// if the places are full. If that or the reason is a failure, the answer is written
// here and ok is false: a failure is not "many campaigns".
func unplaced(w http.ResponseWriter, noPlace error, check func() error) (err error, ok bool) {
	if err = noPlace; errors.Is(err, errFull) {
		if err = check(); isAnswer(err) {
			return err, true
		}
	}
	log.Print(err)
	writeError(w, http.StatusServiceUnavailable, unavailable)
	return err, false
}

// isAnswer reports whether err says something about the request, rather than that
// it could not be handled.
func isAnswer(err error) bool {
	for reason := range refusals {
		if errors.Is(err, reason) {
			return true
		}
	}
	for _, reason := range []error{errFull, db.ErrNoCampaign, db.ErrNotRetryable, db.ErrKeyReused,
		db.ErrBadAnswers, db.ErrNoQuestion, db.ErrOtherAnswers} {
		if errors.Is(err, reason) {
			return true
		}
	}
	return err == nil
}
