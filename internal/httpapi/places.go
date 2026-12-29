package httpapi

// This file holds the places for the work that calls the LLM.

import (
	"context"
	"errors"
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

// take takes a place for a request. It is false if as many pieces of work run as may,
// or if ctx ends while it is not yet known.
func (p *places) take(ctx context.Context) bool {
	for {
		p.mu.Lock()
		full, free, changed := p.running >= p.limit, p.starting+p.running < p.limit, p.changed
		if free {
			p.starting++
		}
		p.mu.Unlock()
		switch {
		case free:
			return true
		case full:
			return false
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return false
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
// nil if there is nothing to run. It is false, without calling start, if no place
// is free. The place is given back when the job ends, or here if there is none,
// also when start panics.
func (c *Campaigns) inPlace(ctx context.Context, start func() *job) bool {
	if !c.places.take(ctx) {
		return false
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
	return true
}
