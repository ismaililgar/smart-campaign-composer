package sending_test

// Many messages and many senders.

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"campaign-composer/internal/sending"
)

// Row 20: three campaigns with people in common, four senders.
func TestEveryPersonGetsTheirOwnMessagesOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t, 60)
	for _, first := range []int{1, 16, 31} {
		w.campaign(first, first+29, "sms", "email")
	}
	h, records := mock(t, nil)
	d := open(t, h)
	var senders []running
	for range 4 {
		senders = append(senders, w.send(d.url))
	}
	senders[0].until("180 sent", func() bool { return w.states() == "sent 180" })
	for _, r := range senders {
		r.stop()
	}

	want := w.text(`SELECT string_agg(concat_ws('|', c.send_key || ':' || m.person_id || ':' || m.channel, m.channel,
		CASE m.channel WHEN 'sms' THEN p.phone ELSE p.email END, m.subject, m.body), E'\n'
		ORDER BY c.send_key || ':' || m.person_id || ':' || m.channel COLLATE "C")
		FROM messages m JOIN campaigns c ON c.id = m.campaign_id JOIN people p ON p.id = m.person_id`)
	var got string
	err := records.QueryRow(context.Background(), `SELECT string_agg(concat_ws('|', key, channel, address, subject, body),
		E'\n' ORDER BY key COLLATE "C") FROM messages`).Scan(&got)
	if err != nil || got != want {
		t.Errorf("the provider stored (%v)\n%s\nwant\n%s", err, got, want)
	}
	if n := d.count(); n != 180 {
		t.Errorf("%d requests for 180 messages", n)
	}
}

// most is the most of the sorted times that fall in one second, its ends included.
func most(times []time.Time) (n int) {
	slices.SortFunc(times, time.Time.Compare)
	from := 0
	for to := range times {
		for times[to].Sub(times[from]) > time.Second {
			from++
		}
		n = max(n, to-from+1)
	}
	return n
}

// Row 21. Not in parallel: a loaded machine delays requests into a bunch.
func TestNeverMoreThan100ASecondOnAChannel(t *testing.T) {
	const each = 300 // about 3 s of a channel
	fastest := 0.0
	for _, c := range []struct {
		name    string
		senders int
		changed bool // senders are added and stopped on the way
	}{{"1 sender", 1, false}, {"2 senders", 2, false}, {"4 senders", 4, false}, {"added and stopped", 1, true}} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t, each)
			w.campaign(1, each, "sms", "email")
			h, records := mock(t, nil)
			d := open(t, h)
			var senders []running
			add := func(n int) {
				for range n {
					senders = append(senders, start(t, w.workerPool(8), d.url, sending.Options{}))
				}
			}
			add(c.senders)
			if c.changed {
				time.Sleep(600 * time.Millisecond)
				add(3)
				time.Sleep(600 * time.Millisecond)
				senders[0].cancel()
				senders[1].cancel()
				time.Sleep(600 * time.Millisecond)
				add(2)
			}
			last := senders[len(senders)-1]
			last.until("all sent", func() bool { return w.states() == fmt.Sprintf("sent %d", 2*each) })
			for _, r := range senders {
				r.stop()
			}

			times := map[string][]time.Time{}
			for _, a := range d.arrivals() {
				times[a.Channel] = append(times[a.Channel], a.at)
			}
			for _, channel := range []string{"sms", "email"} {
				at := times[channel]
				if len(at) != each {
					t.Fatalf("%s: %d requests for %d messages", channel, len(at), each)
				}
				n := most(at)
				speed := float64(len(at)-1) / at[len(at)-1].Sub(at[0]).Seconds()
				fastest = max(fastest, speed)
				t.Logf("%s: most %d in a second, %.0f a second", channel, n, speed)
				if n > 100 {
					t.Errorf("%s: %d requests arrived in one second", channel, n)
				}
			}
			var judged, refused int
			err := records.QueryRow(context.Background(), `SELECT max(n), (SELECT count(*) FROM requests WHERE NOT passed)
				FROM (SELECT count(*) OVER (PARTITION BY channel ORDER BY at
					RANGE BETWEEN CURRENT ROW AND interval '1 second' FOLLOWING) AS n FROM requests) AS w`).Scan(&judged, &refused)
			if err != nil || judged > 100 || refused != 0 {
				t.Errorf("the provider judged %d in a second and refused %d (%v)", judged, refused, err)
			}
		})
	}
	if fastest < 80 {
		t.Errorf("at most %.0f a second in every run, want at least 80", fastest)
	}
}

// waiting answers each request only once release is called.
func waiting(t *testing.T) (answer http.Handler, release func()) {
	gate := make(chan struct{})
	release = sync.OnceFunc(func() { close(gate) })
	t.Cleanup(release)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-gate:
			accepted(w, r)
		case <-r.Context().Done():
		}
	}), release
}

func channelsAt(d *door) string {
	count := map[string]int{}
	for _, a := range d.arrivals() {
		count[a.Channel]++
	}
	return fmt.Sprintf("%d sms, %d email", count["sms"], count["email"])
}

// Path 13: ten requests of a channel wait at once, and neither a transaction nor
// a connection is held for them.
func TestNothingIsHeldInTheDatabaseWhileTheProviderAnswers(t *testing.T) {
	t.Parallel()
	w := newWorld(t, 30)
	w.campaign(1, 30, "sms", "email")
	answer, release := waiting(t)
	d := open(t, answer)
	pool := w.workerPool(4) // fewer than the 20 requests that wait
	r := start(t, pool, d.url, sending.Options{})
	t.Cleanup(release) // before the sender is stopped
	r.until("20 requests", func() bool { return d.count() >= 20 })
	time.Sleep(500 * time.Millisecond)
	if got := channelsAt(d); got != "10 sms, 10 email" {
		t.Errorf("waiting at once: %s", got)
	}
	open := w.text(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database()
		AND application_name = 'sender' AND state <> 'idle'`)
	if open != "0" || pool.Stat().AcquiredConns() != 0 {
		t.Errorf("%s statements or transactions open, %d connections held", open, pool.Stat().AcquiredConns())
	}
	release()
	r.until("all sent", func() bool { return w.states() == "sent 60" })
}

// Row 22.
func TestAStoppedSenderTakesNothingNewAndFinishesWhatItHolds(t *testing.T) {
	t.Parallel()
	w := newWorld(t, 40)
	w.campaign(1, 40, one)
	answer, release := waiting(t)
	d := open(t, answer)
	r := w.send(d.url)
	t.Cleanup(release)
	r.until("10 requests", func() bool { return d.count() >= 10 })
	time.Sleep(300 * time.Millisecond) // whatever it takes next, it has taken
	r.cancel()
	r.cancel()
	held := w.text("SELECT count(*) FROM attempts")
	select {
	case <-r.done:
		t.Fatal("Run returned while its requests wait")
	case <-time.After(500 * time.Millisecond):
	}
	release()
	r.returns()
	sent := d.count()
	if got, want := w.states(), fmt.Sprintf("queued %d, sent %d", 40-sent, sent); got != want || fmt.Sprint(sent) != held {
		t.Errorf("%s with %d requests, %s held at the stop; want %s", got, sent, held, want)
	}
	if strings.Contains(w.outcomes(), "-") {
		t.Errorf("an attempt without its result: %s", w.outcomes())
	}
}

// Row 22: also with a message that still waits for its slot, and with nothing to
// do.
func TestAStoppedSenderSendsWhatWaitsForItsSlot(t *testing.T) {
	t.Parallel()
	w := newWorld(t, 1)
	w.campaign(1, 1, one)
	held := w.holdSlots()
	d := open(t, accepted)
	r := w.send(d.url)
	r.until("taken", func() bool { return w.states() == "sending 1" })
	r.cancel()
	time.Sleep(200 * time.Millisecond)
	held.Rollback(context.Background())
	r.returns()
	if w.states() != "sent 1" || d.count() != 1 {
		t.Errorf("%s, %d requests", w.states(), d.count())
	}

	idle := w.send(d.url)
	time.Sleep(200 * time.Millisecond)
	began := time.Now()
	idle.stop()
	if waited := time.Since(began); waited > 3*time.Second {
		t.Errorf("an idle sender took %s to stop", waited)
	}
}
