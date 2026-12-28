package sending_test

// The network stands still while messages are sent: the limit holds. None of
// these runs beside other tests: a loaded machine delays requests into a bunch.

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/sending"
)

var bothChannels = []string{"sms", "email"}

// posts is when the messages of each channel arrived at the provider.
func posts(d *door) map[string][]time.Time {
	at := map[string][]time.Time{}
	for _, a := range d.arrivals() {
		if a.method == "POST" {
			at[a.Channel] = append(at[a.Channel], a.at)
		}
	}
	return at
}

func postCount(d *door) int { at := posts(d); return len(at["sms"]) + len(at["email"]) }

// settled: nothing waits to be taken and every attempt has its outcome. A
// message without an answer waits for its lease, which these tests do not.
func (w world) settled() bool {
	w.t.Helper()
	return w.text("SELECT count(*) FROM messages WHERE state = 'queued'") == "0" &&
		w.text("SELECT count(*) FROM attempts WHERE outcome IS NULL") == "0"
}

// limitHeld checks what arrived and what the provider made of it.
func limitHeld(t *testing.T, d *door, records *pgxpool.Pool, stored int) {
	t.Helper()
	at := posts(d)
	for _, channel := range bothChannels {
		n := most(at[channel])
		t.Logf("%s: most %d in a second", channel, n)
		if n > 100 {
			t.Errorf("%s: %d messages arrived in one second", channel, n)
		}
	}
	var judged, refused, all, keys int
	err := records.QueryRow(context.Background(), `SELECT max(n), (SELECT count(*) FROM requests WHERE NOT passed),
		(SELECT count(*) FROM messages), (SELECT count(DISTINCT key) FROM messages)
		FROM (SELECT count(*) OVER (PARTITION BY channel ORDER BY at
			RANGE BETWEEN CURRENT ROW AND interval '1 second' FOLLOWING) AS n FROM requests) AS w`).
		Scan(&judged, &refused, &all, &keys)
	if err != nil || judged > 100 || refused != 0 {
		t.Errorf("the provider judged %d in a second and refused %d (%v)", judged, refused, err)
	}
	if all != stored || keys != stored {
		t.Errorf("the provider stored %d messages with %d keys, want %d, each once", all, keys, stored)
	}
}

// grows waits until n more messages have arrived.
func grows(t *testing.T, r running, d *door, n int) {
	t.Helper()
	want := postCount(d) + n
	r.until(fmt.Sprintf("%d arrivals", want), func() bool { return postCount(d) >= want })
}

// Row 40: stalls shorter than a request waits, in the middle of sending.
func TestNeverMoreThan100ASecondWhenTheNetworkStandsStill(t *testing.T) {
	const each = 250
	ms := time.Millisecond
	for _, c := range []struct {
		senders int
		stalls  []time.Duration
	}{
		{1, []time.Duration{100 * ms, 300 * ms, 1000 * ms}},
		{2, []time.Duration{1000 * ms, 1000 * ms}},
		{4, []time.Duration{2000 * ms}},
	} {
		t.Run(fmt.Sprintf("%d senders, %v", c.senders, c.stalls), func(t *testing.T) {
			w := newWorld(t, each)
			w.campaign(1, each, bothChannels...)
			h, records := mock(t, nil)
			d := open(t, h)
			network := between(t, d.url)
			var senders []running
			for range c.senders {
				senders = append(senders, start(t, w.workerPool(8), network.url, sending.Options{}))
			}
			t.Cleanup(network.open) // before the senders are stopped
			for _, stall := range c.stalls {
				grows(t, senders[0], d, 100)
				before := network.left("POST /messages")
				network.stall()
				arrived := postCount(d)
				time.Sleep(stall)
				// The stall caught requests, and there is more to send.
				held := network.left("POST /messages") - before
				queued := w.text("SELECT count(*) FROM messages WHERE state = 'queued'")
				if held < 5 || queued == "0" {
					t.Errorf("a stall of %s after %d arrivals held %d requests, %s queued: it proves nothing",
						stall, arrived, held, queued)
				}
				network.open()
			}
			senders[0].until("all sent or answered", w.settled)
			for _, r := range senders {
				r.stop()
			}
			limitHeld(t, d, records, 2*each)
			if n := postCount(d); n != 2*each || w.states() != fmt.Sprintf("sent %d", 2*each) {
				t.Errorf("%d requests, %s; want %d, all sent", n, w.states(), 2*each)
			}
		})
	}
}

// Rows 41 and 48: the network stands still for longer than a request waits and
// than a place is held. The requests given up are still in the network, and
// arrive later: in the middle of sending, or as a second stall ends.
func TestNeverMoreThan100ASecondWhenRequestsGivenUpArriveLate(t *testing.T) {
	const each = 300
	const timeout = 1500 * time.Millisecond
	for name, secondStall := range map[string]bool{"in the middle of sending": false, "as a second stall ends": true} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, each)
			w.campaign(1, each, bothChannels...)
			h, records := mock(t, nil)
			d := open(t, h)
			network := between(t, d.url)
			var senders []running
			for range 2 {
				senders = append(senders, start(t, w.workerPool(8), network.url, sending.Options{Timeout: timeout}))
			}
			t.Cleanup(network.open)
			grows(t, senders[0], d, 100)

			before := map[string]int{}
			for _, channel := range bothChannels {
				before[channel] = network.messagesLeft(channel)
			}
			network.keep()
			network.stall()
			// unanswered: at most the 10 places of a channel, however long it is.
			unanswered := func(when string) {
				t.Helper()
				for _, channel := range bothChannels {
					if n := network.messagesLeft(channel) - before[channel]; n < 1 || n > 10 {
						t.Fatalf("%s: %d %s messages left without an answer of the provider, want 1 to 10", when, n, channel)
					}
				}
			}
			time.Sleep(timeout + 800*time.Millisecond)
			unanswered("after the wait for an answer")
			// As if the places had been held for 11 s.
			w.exec(`UPDATE send_places SET held_until = clock_timestamp() - interval '1 second'
				WHERE held_until > '-infinity'`)
			time.Sleep(1500 * time.Millisecond)
			unanswered("after the places are lost")
			if network.left("GET /readyz") == 0 {
				t.Error("nobody asked whether the provider answers again")
			}
			given := map[string]int{}
			for _, channel := range bothChannels {
				if given[channel] = network.abandoned(channel); given[channel] == 0 {
					t.Fatalf("no %s request was given up: it proves nothing", channel)
				}
			}

			network.open()
			grows(t, senders[0], d, 200) // sending goes on, long before the leases of 60 s end
			if secondStall {
				network.stall()
				time.Sleep(time.Second)
			}
			arrived := posts(d)
			network.deliver()
			network.open()
			senders[0].until("the given up and all others", func() bool {
				return w.settled() && delivered(network) && messagesArrived(d) == 2*each
			})
			time.Sleep(300 * time.Millisecond) // for the last passed on to arrive
			for _, r := range senders {
				r.stop()
			}
			for _, channel := range bothChannels {
				if more := each - len(arrived[channel]); more < given[channel]+50 {
					t.Errorf("%s: only %d messages were left when the %d given up arrived", channel, more, given[channel])
				}
			}
			limitHeld(t, d, records, 2*each)
			w.moreOnlyAfterNoAnswer(d)
		})
	}
}

// Something on the way ends the connections while the network stands still, but
// passes on what it took, as a second stall ends.
func TestNeverMoreThan100ASecondWhenCutRequestsArriveLate(t *testing.T) {
	const each = 300
	w := newWorld(t, each)
	w.campaign(1, each, bothChannels...)
	h, records := mock(t, nil)
	d := open(t, h)
	network := between(t, d.url)
	var senders []running
	for range 2 {
		senders = append(senders, start(t, w.workerPool(8), network.url, sending.Options{}))
	}
	t.Cleanup(network.open)
	grows(t, senders[0], d, 100)

	before := map[string]int{}
	for _, channel := range bothChannels {
		before[channel] = network.messagesLeft(channel)
	}
	network.keep()
	network.stall()
	for range 15 { // 3 s: at least one question is not answered in its 2 s
		time.Sleep(200 * time.Millisecond)
		network.cut()
	}
	for _, channel := range bothChannels {
		left, held := network.messagesLeft(channel)-before[channel], network.abandoned(channel)
		if left > 10 || held < 5 {
			t.Fatalf("%s: %d messages left without an answer, %d of them held; want at most 10, and 5 to prove something",
				channel, left, held)
		}
	}
	network.open()
	grows(t, senders[0], d, 200)
	network.stall()
	time.Sleep(time.Second)
	network.deliver()
	network.open()
	senders[0].until("the cut and all others", func() bool {
		return w.settled() && delivered(network) && messagesArrived(d) == 2*each
	})
	time.Sleep(300 * time.Millisecond) // for the last passed on to arrive
	for _, r := range senders {
		r.stop()
	}
	limitHeld(t, d, records, 2*each)
	w.moreOnlyAfterNoAnswer(d)
}

// delivered says whether nothing given up is held in the network any more.
func delivered(network *relay) bool {
	return network.abandoned("sms")+network.abandoned("email") == 0
}

// messagesArrived is how many different messages have arrived.
func messagesArrived(d *door) int {
	keys := map[string]bool{}
	for _, a := range d.arrivals() {
		if a.method == "POST" {
			keys[a.Key] = true
		}
	}
	return len(keys)
}

// moreOnlyAfterNoAnswer checks that every request of a message beyond its first
// follows an attempt of it that got no answer: the n-th request follows n-1 of
// them.
func (w world) moreOnlyAfterNoAnswer(d *door) {
	w.t.Helper()
	arrived := map[string]int{}
	for _, a := range d.arrivals() {
		if a.method != "POST" {
			continue
		}
		arrived[a.Key]++
		if arrived[a.Key] == 1 {
			continue
		}
		unanswered := w.text(`SELECT count(*) FROM attempts t JOIN messages m ON m.id = t.message_id
			JOIN campaigns c ON c.id = m.campaign_id
			WHERE c.send_key || ':' || m.person_id || ':' || m.channel = $1
				AND (t.outcome IS NULL OR t.outcome = 'unknown') AND coalesce(t.ended_at, t.leased_at) < $2`, a.Key, a.at)
		if n, err := strconv.Atoi(unanswered); err != nil || n < arrived[a.Key]-1 {
			w.t.Errorf("request %d of %s arrived after %s attempts without an answer", arrived[a.Key], a.Key, unanswered)
		}
	}
}

// Row 41: what a connection has not sent when it is given up is dropped, so the
// client resets it instead of closing it.
func TestAConnectionThatIsGivenUpIsReset(t *testing.T) {
	t.Parallel()
	w := newWorld(t, 1)
	w.campaign(1, 1, one)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	ended := make(chan error, 1)
	go func() {
		c, err := listener.Accept()
		if err != nil {
			ended <- err
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(10 * time.Second))
		buffer := make([]byte, 4<<10)
		for {
			if _, err := c.Read(buffer); err != nil {
				ended <- err
				return
			}
		}
	}()
	r := start(t, w.workerPool(8), "http://"+listener.Addr().String(), sending.Options{Timeout: 300 * time.Millisecond})
	select {
	case err := <-ended:
		if !errors.Is(err, syscall.ECONNRESET) {
			t.Errorf("the connection given up ended with %v, want a reset", err)
		}
	case <-time.After(15 * time.Second):
		t.Error("the connection was not given up")
	}
	r.stop()
}
