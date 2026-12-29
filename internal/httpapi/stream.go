package httpapi

// This file keeps the texts that are being written, in memory only, and sends
// them to the browser. Nothing here reads or writes the database, or starts a
// production.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"campaign-composer/internal/content"
)

// streamWriteLimit ends a reader that no longer takes what is written to it.
const streamWriteLimit = 5 * time.Second

// lastWriteLimit is that once the process stops, well below the time it has for
// all open responses.
const lastWriteLimit = time.Second

// liveTexts is the texts of the productions that run.
type liveTexts struct {
	mu      sync.Mutex // guards writing and the fields of every entry
	writing map[int64]*writingTexts

	ctx context.Context // ends when the streams have to end
	end context.CancelFunc
}

// writingTexts is the texts of one production.
type writingTexts struct {
	texts   content.Texts
	done    bool
	changed chan struct{} // closed and replaced at every change
}

func newLiveTexts() liveTexts {
	ctx, end := context.WithCancel(context.Background())
	return liveTexts{writing: map[int64]*writingTexts{}, ctx: ctx, end: end}
}

// begin registers a production of campaign. show takes its texts so far and
// done ends it. Neither waits for a reader.
func (l *liveTexts) begin(campaign int64) (show func(content.Texts), done func()) {
	w := &writingTexts{changed: make(chan struct{})}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.writing[campaign] = w
	change := func(apply func()) {
		l.mu.Lock()
		defer l.mu.Unlock()
		apply()
		close(w.changed)
		w.changed = make(chan struct{})
	}
	show = func(t content.Texts) { change(func() { w.texts = t }) }
	done = func() {
		change(func() {
			w.done = true
			// A newer production of the campaign keeps its entry.
			if l.writing[campaign] == w {
				delete(l.writing, campaign)
			}
		})
	}
	return show, done
}

func (l *liveTexts) of(campaign int64) *writingTexts {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.writing[campaign]
}

// now is the state of w, and the channel that is closed when it changes.
func (l *liveTexts) now(w *writingTexts) (t content.Texts, done bool, changed <-chan struct{}) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return w.texts, w.done, w.changed
}

// EndStreams ends the open streams, and those opened later at once. The process
// calls it when it stops.
func (c *Campaigns) EndStreams() { c.live.end() }

// events makes w a stream of events. send writes one and says whether the reader
// took it; done ends the stream.
func (l *liveTexts) events(w http.ResponseWriter) (send func(event string, data any) bool, done func()) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	response := http.NewResponseController(w)
	// Where no deadline can be set, the write is tried without one.
	limit := func(d time.Duration) { _ = response.SetWriteDeadline(time.Now().Add(d)) }
	// Also for a write that waits already.
	stop := context.AfterFunc(l.ctx, func() { limit(lastWriteLimit) })
	send = func(event string, data any) bool {
		limit(streamWriteLimit)
		// Looked at after the limit is set, so that the shorter one always stays.
		if l.ctx.Err() != nil {
			limit(lastWriteLimit)
		}
		encoded, err := json.Marshal(data)
		if err != nil {
			return false
		}
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, encoded); err != nil {
			return false
		}
		return response.Flush() == nil
	}
	return send, func() { stop() }
}

// textsEvent is all texts so far, so that a reader may miss events.
type textsEvent struct {
	SMS     string `json:"sms"`
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

// stream sends the texts of a campaign to the browser while they are written.
func (c *Campaigns) stream(w http.ResponseWriter, r *http.Request) {
	n, ok := id(w, r)
	if !ok {
		return
	}
	send, done := c.live.events(w)
	defer done()
	production := c.live.of(n)
	for production != nil && c.live.ctx.Err() == nil {
		texts, done, changed := c.live.now(production)
		if !send("text", textsEvent(texts)) {
			return
		}
		if done {
			break
		}
		select {
		case <-changed:
		case <-c.live.ctx.Done():
		case <-r.Context().Done():
			return
		}
	}
	send("end", struct{}{})
}
