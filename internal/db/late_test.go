package db_test

// A place knows its message: a late one of an open message keeps the slots
// further apart, and the provider can say that a request of it has arrived.

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
)

// sendingTwo is two messages on their way, and the queue of a worker.
func sendingTwo(t *testing.T) (fixture, *db.Queue, db.Leased, db.Leased) {
	t.Helper()
	f, _ := queued(t, 2)
	q := db.NewQueue(workerPool(t, f.pool, nil))
	got := take(t, q, "sms", 2)
	if len(got) != 2 {
		t.Fatalf("took %d messages, want 2", len(got))
	}
	return f, q, got[0], got[1]
}

// grab takes a slot of channel for message, without waiting for the spacing.
func grab(t *testing.T, pool *pgxpool.Pool, q *db.Queue, channel string, message int64) db.Slot {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		setNextAt(t, pool, channel, databaseNow(t, pool))
		s, err := q.Slot(context.Background(), channel, message)
		if err != nil {
			t.Fatalf("slot: %v", err)
		}
		if s.Given {
			return s
		}
	}
	t.Fatalf("no slot of %s", channel)
	return db.Slot{}
}

// lateOnes makes n places of SMS late, held for message before.
func lateOnes(t *testing.T, pool *pgxpool.Pool, q *db.Queue, message int64, n int) (places []int) {
	t.Helper()
	var held []db.Slot
	for range n {
		held = append(held, grab(t, pool, q, "sms", message))
	}
	for _, s := range held {
		if err := q.Late(context.Background(), "sms", s); err != nil {
			t.Fatalf("late: %v", err)
		}
		places = append(places, s.Place)
	}
	return places
}

// older moves the end of every late place that much closer.
func older(t *testing.T, pool *pgxpool.Pool, by string) {
	t.Helper()
	exec(t, pool, "UPDATE send_places SET late_until = late_until - interval '"+by+"' WHERE late_until > '-infinity'")
}

// spaced checks how far apart the slots of SMS are with that many late places:
// 1025 ms over 89 less those. The least of a few tries, as a slow call only adds.
func spaced(t *testing.T, pool *pgxpool.Pool, q *db.Queue, when string, late int) {
	t.Helper()
	least := time.Hour
	for range 8 {
		from := databaseNow(t, pool).Add(20 * time.Millisecond).Truncate(time.Microsecond)
		setNextAt(t, pool, "sms", from)
		s := slot(t, q, "sms")
		free(t, q, "sms", s)
		if s.Given {
			least = min(least, nextAt(t, pool, "sms").Sub(from))
		}
	}
	want := 1025 * time.Millisecond / time.Duration(89-late)
	if d := least - want; d < -2*time.Microsecond || d > 2*time.Microsecond {
		t.Errorf("%s: slots %s apart, want %s as with %d late places", when, least, want, late)
	}
}

func TestALatePlaceOfAnOpenMessageCountsBeyondTheMinute(t *testing.T) {
	t.Parallel()
	f, q, open, decided := sendingTwo(t)
	lateOnes(t, f.pool, q, open.ID, 5)
	lateOnes(t, f.pool, q, decided.ID, 5)
	if !finish(t, q, decided, db.Result{State: "sent", Outcome: "accepted"}) {
		t.Fatal("the result was not written")
	}
	older(t, f.pool, "58 seconds")
	spaced(t, f.pool, q, "before the 60 s", 10)
	older(t, f.pool, "3 seconds")
	spaced(t, f.pool, q, "after the 60 s", 5)
}

// none checks that no place of channel is given, though its time has come.
func none(t *testing.T, pool *pgxpool.Pool, q *db.Queue, channel, when string) {
	t.Helper()
	setNextAt(t, pool, channel, databaseNow(t, pool))
	if s := slot(t, q, channel); s.Given {
		t.Errorf("%s: place %d was given, want none", when, s.Place)
		free(t, q, channel, s)
	}
}

func late(t *testing.T, q *db.Queue, channel string, s db.Slot) {
	t.Helper()
	if err := q.Late(context.Background(), channel, s); err != nil {
		t.Fatalf("late: %v", err)
	}
}

// Sending never stops for longer than 60 s for want of places, and goes on with
// one request at a time: a place of an open message past its minute is taken
// only while no place is held or late for less than 60 s. The held and the late
// place of email do not count for SMS.
func TestAfterTheMinutePlacesOfOpenMessagesAreTakenAgain(t *testing.T) {
	t.Parallel()
	f, q, open, _ := sendingTwo(t)
	for range 6 {
		lateOnes(t, f.pool, q, open.ID, places)
	}
	none(t, f.pool, q, "sms", "with all 60 places late")
	older(t, f.pool, "61 seconds")
	grab(t, f.pool, q, "email", open.ID)
	late(t, q, "email", grab(t, f.pool, q, "email", open.ID))
	first := grab(t, f.pool, q, "sms", open.ID)
	none(t, f.pool, q, "sms", "while one is held")
	late(t, q, "sms", first)
	none(t, f.pool, q, "sms", "after it is late again")
	older(t, f.pool, "61 seconds")
	second := grab(t, f.pool, q, "sms", open.ID)
	none(t, f.pool, q, "sms", "while the next one is held")
	free(t, q, "sms", second)
	grab(t, f.pool, q, "sms", open.ID)
}

// 59 places of an open message are past their minute, and one more is late for
// less, or held, for a message that is decided.
func TestNoPlaceOfAnOpenMessageIsTakenBesideAFreshOne(t *testing.T) {
	t.Parallel()
	for name, held := range map[string]bool{"late for less than 60 s": false, "held": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, q, open, decided := sendingTwo(t)
			for range 5 {
				lateOnes(t, f.pool, q, open.ID, places)
			}
			lateOnes(t, f.pool, q, open.ID, places-1)
			older(t, f.pool, "61 seconds")
			one := grab(t, f.pool, q, "sms", decided.ID) // the free one comes first
			if !held {
				late(t, q, "sms", one)
			}
			if !finish(t, q, decided, db.Result{State: "sent", Outcome: "accepted"}) {
				t.Fatal("the result was not written")
			}
			none(t, f.pool, q, "sms", "beside the fresh place")
			if got := collect(t, q, "email", places); len(got) != places {
				t.Errorf("%d places of email, want %d", len(got), places)
			}
		})
	}
}

// The places of decided messages are free after their minute, all of them.
func TestAfterTheMinutePlacesOfDecidedMessagesAreAllTaken(t *testing.T) {
	t.Parallel()
	f, q, _, decided := sendingTwo(t)
	for range 6 {
		lateOnes(t, f.pool, q, decided.ID, places)
	}
	finish(t, q, decided, db.Result{State: "sent", Outcome: "accepted"})
	older(t, f.pool, "61 seconds")
	if got := collect(t, q, "sms", places+1); len(got) != places {
		t.Errorf("%d places, want %d", len(got), places)
	}
}

func TestPlacesOfDecidedMessagesAreTakenFirst(t *testing.T) {
	t.Parallel()
	f, q, open, decided := sendingTwo(t)
	for range 5 {
		lateOnes(t, f.pool, q, open.ID, places)
	}
	want := map[int]bool{}
	for _, p := range lateOnes(t, f.pool, q, decided.ID, places) {
		want[p] = true
	}
	finish(t, q, decided, db.Result{State: "sent", Outcome: "accepted"})
	older(t, f.pool, "61 seconds")
	var others []int
	for range places {
		if s := grab(t, f.pool, q, "sms", open.ID); !want[s.Place] {
			others = append(others, s.Place)
		}
	}
	if len(others) > 0 {
		t.Errorf("places %v of an open message were taken while those of a decided one were there", others)
	}
}

// placeState is "held", "late" or "free".
func placeState(t *testing.T, pool *pgxpool.Pool, channel string, place int) (state string) {
	t.Helper()
	err := pool.QueryRow(context.Background(), `SELECT CASE WHEN held_until > '-infinity' THEN 'held'
		WHEN late_until > clock_timestamp() THEN 'late' ELSE 'free' END
		FROM send_places WHERE channel = $1 AND place = $2`, channel, place).Scan(&state)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func arrived(t *testing.T, q *db.Queue, m db.Leased, own db.Slot) {
	t.Helper()
	if err := q.Arrived(context.Background(), "sms", m.ID, m.Attempt, own); err != nil {
		t.Fatalf("arrived: %v", err)
	}
}

// Each earlier place is made before own, the place of the request that was
// answered: "late", "held" or "answered" (given back). "soon" or "first" moves
// its end closer, so that it would stop first.
func TestArrivedFreesOneEarlierPlaceOfTheMessage(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		earlier, want []string
		another       bool // the earlier places are of another message
	}{
		"only its own":                  {nil, nil, false},
		"one late":                      {[]string{"late"}, []string{"free"}, false},
		"one still held":                {[]string{"held"}, []string{"free"}, false},
		"two late":                      {[]string{"late", "late soon"}, []string{"late", "free"}, false},
		"two late, the other way round": {[]string{"late soon", "late"}, []string{"free", "late"}, false},
		"two held":                      {[]string{"held", "held first"}, []string{"held", "free"}, false},
		"late and held":                 {[]string{"held", "late"}, []string{"held", "free"}, false},
		"an answered one and a late":    {[]string{"answered", "late"}, []string{"free", "free"}, false},
		"of another message":            {[]string{"late", "held"}, []string{"late", "held"}, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, q, m, other := sendingTwo(t)
			of := m.ID
			if c.another {
				of = other.ID
			}
			var earlier []db.Slot
			for range c.earlier {
				earlier = append(earlier, grab(t, f.pool, q, "sms", of))
			}
			own := grab(t, f.pool, q, "sms", m.ID)
			for i, what := range c.earlier {
				s := earlier[i]
				one := fmt.Sprintf(" WHERE channel = 'sms' AND place = %d", s.Place)
				switch what {
				case "answered":
					free(t, q, "sms", s)
				case "late", "late soon":
					if err := q.Late(context.Background(), "sms", s); err != nil {
						t.Fatal(err)
					}
					if what == "late soon" {
						exec(t, f.pool, "UPDATE send_places SET late_until = late_until - interval '10 seconds'"+one)
					}
				case "held first":
					exec(t, f.pool, "UPDATE send_places SET held_until = held_until - interval '5 seconds'"+one)
				}
			}
			arrived(t, q, m, own)
			for i, want := range c.want {
				if got := placeState(t, f.pool, "sms", earlier[i].Place); got != want {
					t.Errorf("earlier place %d (%s) is %s, want %s", i+1, c.earlier[i], got, want)
				}
			}
			if got := placeState(t, f.pool, "sms", own.Place); got != "held" {
				t.Errorf("the own place is %s, want held", got)
			}
		})
	}
}

func TestArrivedLeavesTheOtherChannel(t *testing.T) {
	t.Parallel()
	f, q, m, _ := sendingTwo(t)
	email := grab(t, f.pool, q, "email", m.ID)
	if err := q.Late(context.Background(), "email", email); err != nil {
		t.Fatal(err)
	}
	arrived(t, q, m, grab(t, f.pool, q, "sms", m.ID))
	if got := placeState(t, f.pool, "email", email.Place); got != "late" {
		t.Errorf("the email place is %s after an SMS arrived, want late", got)
	}
}

// onlyPlace leaves no other place of SMS to be taken.
func onlyPlace(t *testing.T, pool *pgxpool.Pool, place int) {
	t.Helper()
	exec(t, pool, fmt.Sprintf(`UPDATE send_places SET late_until = clock_timestamp() + interval '30 seconds'
		WHERE channel = 'sms' AND held_until = '-infinity' AND place <> %d`, place))
}

func TestAPlaceFreedByArrivedIsNotTouchedByItsOldHolder(t *testing.T) {
	t.Parallel()
	f, q, m, other := sendingTwo(t)
	old := grab(t, f.pool, q, "sms", m.ID)
	arrived(t, q, m, grab(t, f.pool, q, "sms", m.ID))
	onlyPlace(t, f.pool, old.Place)
	again := grab(t, f.pool, q, "sms", other.ID)
	free(t, q, "sms", old)
	if err := q.Late(context.Background(), "sms", old); err != nil {
		t.Fatal(err)
	}
	if got := placeState(t, f.pool, "sms", again.Place); again.Place != old.Place || got != "held" {
		t.Errorf("place %d of the new holder is %s, want place %d held", again.Place, got, old.Place)
	}
}

func TestAPlaceTakenByAnotherMessageIsNotFreedByArrived(t *testing.T) {
	t.Parallel()
	f, q, m, other := sendingTwo(t)
	p := lateOnes(t, f.pool, q, m.ID, 1)[0]
	older(t, f.pool, "61 seconds")
	exec(t, f.pool, fmt.Sprintf("DELETE FROM send_places WHERE channel = 'sms' AND place <> %d", p))
	s := grab(t, f.pool, q, "sms", other.ID)
	arrived(t, q, m, db.Slot{})
	if got := placeState(t, f.pool, "sms", p); s.Place != p || got != "held" {
		t.Errorf("place %d of the other message is %s, want place %d held", s.Place, got, p)
	}
}

// Every round leaves one late place and takes it back with Arrived, while the
// others take, free and lose theirs.
func TestArrivedBesideSlotFreeAndLate(t *testing.T) {
	t.Parallel()
	f, _ := queued(t, 8)
	q := db.NewQueue(workerPool(t, f.pool, nil))
	ctx := context.Background()
	var wg sync.WaitGroup
	for _, m := range take(t, q, "sms", 8) {
		wg.Go(func() {
			next := func() (db.Slot, bool) {
				for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
					s, err := q.Slot(ctx, "sms", m.ID)
					if err != nil {
						t.Errorf("slot: %v", err)
						break
					}
					if s.Given {
						return s, true
					}
					time.Sleep(max(min(s.Wait, 20*time.Millisecond), time.Millisecond))
				}
				return db.Slot{}, false
			}
			for range 6 {
				first, ok := next()
				if !ok {
					return
				}
				if err := q.Late(ctx, "sms", first); err != nil {
					t.Errorf("late: %v", err)
				}
				own, ok := next()
				if !ok {
					return
				}
				if err := errors.Join(q.Arrived(ctx, "sms", m.ID, m.Attempt, own), q.Free(ctx, "sms", own)); err != nil {
					t.Errorf("arrived and free: %v", err)
				}
			}
		})
	}
	wg.Wait()
	if n := queryInt(t, f.pool, `SELECT count(*) FROM send_places
		WHERE held_until > '-infinity' OR late_until > clock_timestamp()`); n != 0 {
		t.Errorf("%d places are held or late after all arrived, want 0", n)
	}
}

func TestOnlyTheWorkerMaySayThatARequestArrived(t *testing.T) {
	t.Parallel()
	f, q, m, _ := sendingTwo(t)
	arrived(t, q, m, db.Slot{})
	err := db.NewQueue(asApp(t, f.pool)).Arrived(context.Background(), "sms", m.ID, m.Attempt, db.Slot{})
	var refused *pgconn.PgError
	if !errors.As(err, &refused) || refused.Code != "42501" {
		t.Errorf("arrived of the app: %v, want it refused", err)
	}
}

// "Replayed" says that one of the earlier requests arrived, not which. A place
// is freed only if each of those whose fate is not known has one: else the one
// that arrived may have given its place back, and the one of a late place may
// still be on its way.
func TestArrivedFreesNothingWhileAnotherRequestMayBeTheOneThatArrived(t *testing.T) {
	t.Parallel()
	const ago = time.Minute
	for name, c := range map[string]struct {
		earlier    []string // outcomes of the attempts before
		late, left int      // places, before and after
	}{
		"one cut":                              {[]string{"unknown"}, 1, 0},
		"an answer not understood, then a cut": {[]string{"unknown", "unknown"}, 1, 1},
		"503, then a cut":                      {[]string{"unavailable", "unknown"}, 1, 1},
		"a crash, then a cut":                  {[]string{"", "unknown"}, 1, 1},
		"a cut and a cancel without an answer": {[]string{"unknown", "no_answer"}, 1, 1},
		"the same, with both places":           {[]string{"unknown", "no_answer"}, 2, 1},
		"two cut":                              {[]string{"unknown", "unknown"}, 2, 1},
		"429, then a cut":                      {[]string{"rate_limited", "unknown"}, 1, 0},
		"never sent, then a cut":               {[]string{"not_sent", "unknown"}, 1, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var earlier []past
			for _, outcome := range c.earlier {
				earlier = append(earlier, past{outcome, ago})
			}
			f, _, m := tried(t, earlier...)
			q := db.NewQueue(workerPool(t, f.pool, nil))
			lateOnes(t, f.pool, q, m.ID, c.late)
			arrived(t, q, m, grab(t, f.pool, q, "sms", m.ID))
			left := queryInt(t, f.pool, "SELECT count(*) FROM send_places WHERE channel = 'sms' AND late_until > clock_timestamp()")
			if left != c.left {
				t.Errorf("%d late places left of %d, want %d", left, c.late, c.left)
			}
		})
	}
}

// The worker of request 2 stands still until its lease is over, request 3 of
// another worker arrives first, and request 2 is answered "replayed". Request 1,
// which was cut, may still be on its way.
func TestArrivedOfAnAttemptThatIsOverLeavesTheEarlierPlaceLate(t *testing.T) {
	t.Parallel()
	for name, lost := range map[string]bool{"its place still held": false, "its place already late": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, q, second := tried(t, past{"unknown", time.Minute})
			cut := lateOnes(t, f.pool, q, second.ID, 1)[0]
			its := grab(t, f.pool, q, "sms", second.ID)
			if lost {
				late(t, q, "sms", its)
			}
			leaseEnds(t, f.pool, second.ID, "-1 millisecond")
			third := takeOne(t, q)
			grab(t, f.pool, q, "sms", third.ID)
			arrived(t, q, second, its)
			if got := placeState(t, f.pool, "sms", cut); got != "late" {
				t.Errorf("the place of the cut request 1 is %s, want late", got)
			}
		})
	}
}
