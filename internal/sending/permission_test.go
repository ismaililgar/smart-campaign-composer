package sending_test

// Nothing leaves without permission, a lease and a slot that is still good.

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"campaign-composer/internal/db"
)

// Row 16: the other channel of the person is sent.
func TestWithoutPermissionOfTheChannelTheProviderIsNotAsked(t *testing.T) {
	t.Parallel()
	for channel, other := range map[string]string{"sms": "email", "email": "sms"} {
		t.Run(channel, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, "sms", "email")
			w.exec("UPDATE people SET " + channel + "_permission = false")
			d := open(t, accepted)
			r := w.send(d.url)
			r.until("both final", func() bool { return w.states() == "sent 1, skipped 1" })
			got := d.arrivals()
			if len(got) != 1 || got[0].Channel != other {
				t.Errorf("requests: %+v", got)
			}
			if got := w.text(`SELECT m.state || ' ' || a.outcome || ' ' || (a.sent_at IS NULL)
				FROM messages m JOIN attempts a ON a.message_id = m.id WHERE m.channel = $1`, channel); got != "skipped no_permission true" {
				t.Errorf("the message: %s", got)
			}
		})
	}
}

// holdSlots locks the slot rows, so that the sender waits with what it took.
func (w world) holdSlots() pgx.Tx {
	w.t.Helper()
	tx, err := w.owner.Begin(context.Background())
	if err != nil {
		w.t.Fatal(err)
	}
	w.t.Cleanup(func() { tx.Rollback(context.Background()) })
	if _, err := tx.Exec(context.Background(), "SELECT FROM send_slots FOR UPDATE"); err != nil {
		w.t.Fatal(err)
	}
	return tx
}

// Rows 13 and 16: what happens while a message waits for its slot.
func TestWhatChangesWhileAMessageWaitsForItsSlotCounts(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		change           []string
		states, outcomes string
		requests         int
	}{
		"permission withdrawn": {[]string{"UPDATE people SET sms_permission = false"}, "skipped 1", "no_permission", 0},
		"withdrawn and given back": {[]string{"UPDATE people SET sms_permission = false",
			"UPDATE people SET sms_permission = true"}, "sent 1", "accepted", 1},
		"lease almost over": {[]string{"UPDATE messages SET next_at = now() + interval '10 seconds'"}, "sending 1", "-", 0},
		"taken by another": {[]string{"UPDATE messages SET attempt = 2, next_at = now() + interval '60 seconds'"},
			"sending 1", "-", 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			held := w.holdSlots()
			d := open(t, accepted)
			r := w.send(d.url)
			r.until("taken", func() bool { return w.states() == "sending 1" })
			for _, change := range c.change {
				w.exec(change)
			}
			held.Rollback(context.Background())
			r.until("the slot used", func() bool {
				return w.text("SELECT next_at > created FROM send_slots, (SELECT min(created_at) AS created FROM messages) m WHERE channel = 'sms'") == "true"
			})
			time.Sleep(500 * time.Millisecond)
			r.stop()
			if states, outcomes := w.states(), w.outcomes(); states != c.states || outcomes != c.outcomes || d.count() != c.requests {
				t.Errorf("%s, outcomes %q, %d requests; want %s, %q, %d",
					states, outcomes, d.count(), c.states, c.outcomes, c.requests)
			}
		})
	}
}

// Row 17: withdrawn between two attempts. If the first may have arrived the
// provider is asked, and its record says what became of the message.
func TestWithdrawnAfterAnAttemptThatMayHaveArrivedIsUncertain(t *testing.T) {
	t.Parallel()
	answers := map[string]struct {
		record http.HandlerFunc
		state  string
	}{
		"accepted":  {reply(200, `{"state":"accepted","id":1}`), "sent"},
		"no record": {saysCancelled, "skipped"},
		"no answer": {reply(503, `{}`), "uncertain"},
	}
	for name, status := range map[string]int{ // of the first answer; 0: dropped; -1: the worker crashed
		"a lost answer": 0, "503": 503, "a crash": -1,
	} {
		for answered, c := range answers {
			t.Run(name+", "+answered, func(t *testing.T) {
				t.Parallel()
				w := newWorld(t, 1)
				w.campaign(1, 1, one)
				answer := reply(status, `{}`)
				if status == 0 {
					answer = func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }
				}
				d := open(t, asked(c.record, first(answer, accepted)))
				requests := 1
				if status == -1 {
					requests = 0
					if got, err := db.NewQueue(w.workerPool(2)).Take(context.Background(), one, 10); len(got) != 1 {
						t.Fatalf("take: %v", err)
					}
				}
				r := w.send(d.url)
				if requests == 1 {
					r.until("a first outcome", w.answered)
				}
				w.exec("UPDATE people SET sms_permission = false")
				w.age(2 * time.Minute)
				if answered == "no answer" {
					r.until("a question and its end", func() bool { return questions(d) > 0 && w.ended(1) > 0 })
					if got := w.states(); got != "sending 1" {
						t.Fatalf("%s after a question without an answer", got)
					}
					w.age(70 * time.Minute)
				}
				r.until("a final state", func() bool { return w.states() == c.state+" 1" })
				if n := postCount(d); n != requests {
					t.Errorf("%d messages, want %d", n, requests)
				}
				if questions(d) == 0 {
					t.Error("the provider was not asked")
				}
			})
		}
	}
	t.Run("429", func(t *testing.T) {
		t.Parallel()
		w := newWorld(t, 1)
		w.campaign(1, 1, one)
		d := open(t, asked(saysCancelled, first(tooMany("1"), accepted)))
		r := w.send(d.url)
		r.until("a first outcome", w.answered)
		w.exec("UPDATE people SET sms_permission = false")
		w.age(0)
		r.until("a final state", func() bool { return w.states() == "skipped 1" })
		if n, q := postCount(d), questions(d); n != 1 || q != 0 {
			t.Errorf("%d messages and %d questions, want 1 and 0", n, q)
		}
		if got := w.text("SELECT outcome FROM attempts WHERE number = 2"); got != "no_permission" {
			t.Errorf("outcome of the second attempt: %q", got)
		}
	})
}

// Row 13. The first check takes 500 ms and reads what was so when it began: the
// permission is withdrawn meanwhile, and only a second check can see it.
func TestASlowCheckMakesTheSlotLateAndIsMadeAgain(t *testing.T) {
	t.Parallel()
	w := newWorld(t, 1)
	w.campaign(1, 1, one)
	w.exec(`CREATE SEQUENCE checks;
		CREATE FUNCTION slow_once() RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY DEFINER AS $$
		BEGIN
			IF nextval('public.checks') = 1 THEN PERFORM pg_sleep(0.5); END IF;
			RETURN true;
		END $$;
		ALTER TABLE people ENABLE ROW LEVEL SECURITY;
		CREATE POLICY slowly ON people TO campaign_worker USING (slow_once())`)
	d := open(t, accepted)
	r := w.send(d.url)
	r.until("the first check", func() bool { return w.text("SELECT is_called FROM checks") == "true" })
	w.exec("UPDATE people SET sms_permission = false")
	r.until("a final state", func() bool { return w.states() == "skipped 1" || w.states() == "sent 1" })
	if d.count() != 0 || w.states() != "skipped 1" {
		t.Errorf("%d requests, %s; nothing may leave on the late slot", d.count(), w.states())
	}
}

// Row 19: without a check nothing leaves, and the sender goes on by itself.
func TestNothingLeavesWhileTheCheckFails(t *testing.T) {
	t.Parallel()
	w := newWorld(t, 1)
	w.campaign(1, 1, one)
	w.exec(`REVOKE SELECT ON people FROM campaign_worker`)
	d := open(t, accepted)
	r := w.send(d.url)
	r.until("taken", func() bool { return w.states() == "sending 1" })
	time.Sleep(500 * time.Millisecond)
	if n := d.count(); n != 0 {
		t.Fatalf("%d requests without a check", n)
	}
	w.exec(`GRANT SELECT ON people TO campaign_worker`)
	w.expire()
	r.until("sent", func() bool { return w.states() == "sent 1" })
	if n := d.count(); n != 1 {
		t.Errorf("%d requests, want 1", n)
	}
}

// Row 19: errors at taking and at the slot do not end the sender.
func TestTheSenderGoesOnWhenTheDatabaseIsBack(t *testing.T) {
	t.Parallel()
	for name, right := range map[string][2]string{
		"no taking": {"REVOKE SELECT ON messages FROM campaign_worker", "GRANT SELECT ON messages TO campaign_worker"},
		"no slot": {"REVOKE UPDATE (next_at) ON send_slots FROM campaign_worker",
			"GRANT UPDATE (next_at) ON send_slots TO campaign_worker"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			w.exec(right[0])
			d := open(t, accepted)
			r := w.send(d.url)
			time.Sleep(500 * time.Millisecond)
			if n := d.count(); n != 0 {
				t.Fatalf("%d requests while the database refuses", n)
			}
			w.exec(right[1])
			w.expire()
			r.until("sent", func() bool { return w.states() == "sent 1" })
		})
	}
}

// Path 2: the answer is there but cannot be written yet. It is written once it
// can be, without a second request.
func TestAResultThatCouldNotBeWrittenIsWrittenAgain(t *testing.T) {
	t.Parallel()
	w := newWorld(t, 1)
	w.campaign(1, 1, one)
	w.exec("REVOKE UPDATE (outcome) ON attempts FROM campaign_worker")
	d := open(t, accepted)
	r := w.send(d.url)
	r.until("the request", func() bool { return d.count() == 1 })
	time.Sleep(500 * time.Millisecond)
	w.exec("GRANT UPDATE (outcome) ON attempts TO campaign_worker")
	r.until("sent", func() bool { return w.states() == "sent 1" })
	if d.count() != 1 || w.outcomes() != "accepted" {
		t.Errorf("%d requests, outcomes %q", d.count(), w.outcomes())
	}
}
