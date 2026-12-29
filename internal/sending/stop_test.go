package sending_test

// A stopped campaign, with real senders: nothing more is sent, and every
// message ends with what really became of it.

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
	"campaign-composer/internal/provider"
	"campaign-composer/internal/sending"
)

// stop stops a campaign as the api does, with its rights.
func (w world) stop(campaign int64) db.Progress {
	w.t.Helper()
	config := w.owner.Config()
	config.ConnConfig.RuntimeParams["role"] = "campaign_app"
	app, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		w.t.Fatal(err)
	}
	defer app.Close()
	p, err := db.NewStore(app).Stop(context.Background(), campaign)
	if err != nil {
		w.t.Errorf("stop: %v", err)
	}
	return p
}

// statesOf is states for one campaign.
func (w world) statesOf(campaign int) string {
	w.t.Helper()
	return w.text(`SELECT string_agg(state || ' ' || n, ', ' ORDER BY state)
		FROM (SELECT state, count(*) AS n FROM messages WHERE campaign_id = $1 GROUP BY state) AS s`, campaign)
}

func (w world) allFinal() bool {
	w.t.Helper()
	return w.text("SELECT count(*) FROM messages WHERE state IN ('queued', 'sending')") == "0"
}

// ofFirst says whether a text is one of campaign 1.
func ofFirst(body string) bool { return strings.HasPrefix(body, "Metin 1 ") }

// Row 19 and paths 7 and 8: the stop while 10 messages are held or on their
// way and 20 are queued. Another campaign is sent in full.
func TestAStopWhileMessagesAreOnTheirWay(t *testing.T) {
	t.Parallel()
	cut := func(arrives bool) func(http.Handler) http.Handler {
		return func(h http.Handler) http.Handler {
			if arrives {
				return lost(h)
			}
			return http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) })
		}
	}
	for name, c := range map[string]struct {
		outcome   provider.Outcome                // of campaign 1
		cut       func(http.Handler) http.Handler // of its first three people
		held      bool                            // for their slot, not yet sent
		states    string
		posts     int
		questions int
	}{
		"held for their slot": {held: true, states: "cancelled 30"},
		"200":                 {states: "cancelled 20, sent 10", posts: 10},
		"503":                 {outcome: provider.Temporary, states: "cancelled 30", posts: 10, questions: 10},
		"429":                 {outcome: provider.RateLimited, states: "cancelled 30", posts: 10},
		"cut after arrival":   {cut: cut(true), states: "cancelled 20, sent 10", posts: 10, questions: 3},
		"cut before arrival":  {cut: cut(false), states: "cancelled 23, sent 7", posts: 10, questions: 3},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 50)
			w.campaign(1, 30, one)
			w.campaign(31, 50, bothChannels...)
			h, records := mock(t, func(m provider.Message) provider.Outcome {
				if ofFirst(m.Body) {
					return c.outcome
				}
				return provider.Normal
			})
			release := make(chan struct{})
			d := open(t, http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				body := string(peek(r))
				if r.Method != "POST" || !strings.Contains(body, `Metin 1 `) {
					h.ServeHTTP(rw, r)
					return
				}
				<-release
				for _, person := range []string{"1", "2", "3"} {
					if c.cut != nil && strings.Contains(body, `"Metin 1 `+person+` `) {
						c.cut(h).ServeHTTP(rw, r)
						return
					}
				}
				h.ServeHTTP(rw, r)
			}))
			ofCampaign := func() (posts, asked int) {
				for _, a := range d.arrivals() {
					switch {
					case a.method == "POST" && ofFirst(a.Body):
						posts++
					case a.method == "GET" && strings.HasPrefix(a.path, "/messages/"):
						asked++
					}
				}
				return posts, asked
			}
			var slots interface{ Rollback(context.Context) error }
			if c.held {
				slots = w.holdSlots()
			}
			r := w.send(d.url)
			const held = `SELECT count(*) FROM attempts a JOIN messages m ON m.id = a.message_id
				WHERE m.campaign_id = 1`
			r.until("10 on their way", func() bool {
				posts, _ := ofCampaign()
				return c.held && w.text(held) == "10" || posts == 10
			})
			// A second batch of 10 may be held by now, waiting for a place.
			if p := w.stop(1); p.Cancelled+p.Sending != 30 || p.Cancelled < 10 || p.Sending < 10 || !p.Stopped {
				t.Errorf("stop says %+v, want the queued cancelled, the held sending, stopped", p)
			}
			if c.held {
				slots.Rollback(context.Background())
			}
			close(release)
			if c.questions > 0 {
				r.until("the answers", func() bool {
					return w.text("SELECT ("+held+" AND a.ended_at IS NOT NULL AND a.sent_at IS NOT NULL) >= 10") == "true"
				})
				// As if two minutes had passed, for campaign 1 only.
				w.exec(`UPDATE attempts a SET leased_at = leased_at - interval '2 minutes',
					sent_at = sent_at - interval '2 minutes', ended_at = ended_at - interval '2 minutes'
					FROM messages m WHERE m.id = a.message_id AND m.campaign_id = 1 AND a.ended_at IS NOT NULL`)
				w.exec("UPDATE messages SET next_at = now() WHERE campaign_id = 1 AND state = 'sending' AND waiting")
			}
			r.until("all final", w.allFinal)
			if got := w.statesOf(1); got != c.states {
				t.Errorf("stopped campaign: %s, want %s", got, c.states)
			}
			if posts, asked := ofCampaign(); posts != c.posts || asked != c.questions {
				t.Errorf("%d messages and %d questions, want %d and %d", posts, asked, c.posts, c.questions)
			}
			if got := w.statesOf(2); got != "sent 40" {
				t.Errorf("the other campaign: %s, want sent 40", got)
			}
			w.agrees(records)
		})
	}
}

// Row 19: a message that waits when its campaign is stopped is due at once and
// ends with what became of it.
func TestAStopWhileAMessageWaits(t *testing.T) {
	t.Parallel()
	answer := reply(200, saysAccepted)
	for name, c := range map[string]struct {
		earlier   attempt
		record    http.HandlerFunc
		withdrawn bool
		state     string
		questions int
	}{
		"503, no record":            {answeredAs("unavailable", minutes5), noRecordOfIt, false, "cancelled", 1},
		"503, accepted":             {answeredAs("unavailable", minutes5), answer, false, "sent", 1},
		"503, refused":              {answeredAs("unavailable", minutes5), reply(200, saysRefused), false, "failed", 1},
		"no answer, no record":      {unanswered(minutes5), noRecordOfIt, false, "cancelled", 1},
		"no permission, no record":  {unanswered(minutes5), noRecordOfIt, true, "cancelled", 1},
		"hour over, no record":      {unanswered(minutes61), noRecordOfIt, false, "cancelled", 1},
		"71 min, questions unheard": {unanswered(71 * time.Minute), reply(503, `{}`), false, "uncertain", 1},
		"crash, no record":          {attempt{"", minutes5, 0}, noRecordOfIt, false, "cancelled", 1},
		"never sent":                {attempt{"not_sent", minutes5, 0}, answer, false, "cancelled", 0},
		"429":                       {answeredAs("rate_limited", time.Second), answer, false, "cancelled", 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			w.history("true", c.earlier)
			if c.earlier.outcome == "rate_limited" { // its channel waits, not the message
				w.exec(`UPDATE send_slots SET blocked_at = now(), blocked_until = now() + interval '2 seconds'
					WHERE channel = 'sms'`)
			} else {
				w.exec("UPDATE messages SET waiting = true, next_at = now() + interval '4 minutes'")
			}
			if c.withdrawn {
				w.exec("UPDATE people SET sms_permission = false")
			}
			d := open(t, asked(c.record, accepted))
			r := start(t, w.workerPool(8), d.url, sending.Options{Timeout: 3 * time.Second})
			w.stop(1)
			r.until("a final state", w.allFinal)
			if got := w.states(); got != c.state+" 1" {
				t.Errorf("%s, want %s 1", got, c.state)
			}
			if p, q := postCount(d), questions(d); p != 0 || q != c.questions {
				t.Errorf("%d messages and %d questions, want 0 and %d", p, q, c.questions)
			}
		})
	}
}

// Row 16 and path 1: requests given up are still in the network and arrive 14 s
// after the stop.
func TestRequestsGivenUpThatArriveAfterAStopEndAsSent(t *testing.T) {
	t.Parallel()
	w := newWorld(t, 5)
	w.campaign(1, 5, one)
	h, records := mock(t, nil)
	d := open(t, h)
	network := between(t, d.url)
	network.keep()
	network.stall()
	r := start(t, w.workerPool(8), network.url, sending.Options{Timeout: 1500 * time.Millisecond})
	t.Cleanup(network.open)
	r.until("5 requests", func() bool { return network.messagesLeft(one) == 5 })
	time.Sleep(2500 * time.Millisecond) // given up
	w.stop(1)
	stopped := time.Now()
	network.open() // new connections pass, what was given up stays
	r.until("5 questions", func() bool { return questions(d) >= 5 })
	time.Sleep(time.Until(stopped.Add(14 * time.Second)))
	if got := w.states(); got != "sending 5" || postCount(d) != 0 {
		t.Fatalf("before they arrive: %s, %d messages arrived; want sending 5, 0", got, postCount(d))
	}
	network.deliver()
	r.until("they arrive", func() bool {
		var n int
		err := records.QueryRow(t.Context(), "SELECT count(*) FROM messages").Scan(&n)
		return err == nil && n == 5
	})
	w.exec("UPDATE messages SET next_at = now() WHERE state = 'sending' AND waiting") // instead of the growing wait
	r.until("a final state", w.allFinal)
	if got := w.states(); got != "sent 5" || postCount(d) != 5 {
		t.Errorf("%s, %d messages arrived; want sent 5, 5", got, postCount(d))
	}
	w.agrees(records)
}
