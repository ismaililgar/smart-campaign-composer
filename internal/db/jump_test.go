package db_test

// Every wait is measured by the steady clock: a jump of the clock of the
// database leaves it as long as it was.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/content"
	"campaign-composer/internal/db"
	"campaign-composer/internal/segment"
)

var jumps = []string{"2 minutes", "1 hour", "-1 hour"}

// jumping is a queue whose clock can be jumped, with a keeper on it, as the
// workers have.
func jumping(t *testing.T) (f fixture, q *db.Queue, clock *pgxpool.Pool, jump func(string)) {
	t.Helper()
	f, _ = queued(t, 1)
	movable(t, f.pool)
	clock = workerPool(t, f.pool, func(c *pgxpool.Config) {
		c.ConnConfig.RuntimeParams["search_path"] = "moved, pg_catalog, public"
	})
	keep(t, clock)
	beating(t, clock, 4*time.Second)
	return f, db.NewQueue(clock), clock, func(by string) { jumpBy(t, f.pool, by) }
}

func jumpBy(t *testing.T, owner *pgxpool.Pool, by string) {
	t.Helper()
	exec(t, owner, "UPDATE moved.ahead SET by = interval '"+by+"'")
	time.Sleep(700 * time.Millisecond)
}

func eachJump(t *testing.T, test func(t *testing.T, by string)) {
	t.Helper()
	for _, by := range jumps {
		t.Run(by, func(t *testing.T) {
			t.Parallel()
			test(t, by)
		})
	}
}

// eventually says whether condition holds within the time.
func eventually(within time.Duration, condition func() bool) bool {
	for end := time.Now().Add(within); ; time.Sleep(100 * time.Millisecond) {
		if condition() {
			return true
		}
		if time.Now().After(end) {
			return false
		}
	}
}

// Row 9. The stored end is moved closer instead of waiting it out.
func TestALeaseLastsThroughAJumpOfTheDatabaseClock(t *testing.T) {
	t.Parallel()
	eachJump(t, func(t *testing.T, by string) {
		f, q, clock, jump := jumping(t)
		m := takeOne(t, q)
		jump(by)
		other := db.NewQueue(clock)
		if got := take(t, other, "sms", 1); len(got) != 0 {
			t.Fatal("a second worker takes the message during its lease")
		}
		if d, err := q.Check(context.Background(), m); err != nil || d.Verdict != db.MaySend {
			t.Errorf("check of the holder: %q, %v; want may_send", d.Verdict, err)
		}
		exec(t, f.pool, "UPDATE messages SET next_at = next_at - interval '58 seconds' WHERE channel = 'sms'")
		if got := take(t, other, "sms", 1); len(got) != 0 {
			t.Fatal("taken about 2 s before the lease ends")
		}
		time.Sleep(2500 * time.Millisecond)
		if got := take(t, other, "sms", 1); len(got) != 1 {
			t.Error("not taken after the lease ended")
		}
	})
}

func TestTheWaitOfAMessageLastsThroughAJump(t *testing.T) {
	t.Parallel()
	eachJump(t, func(t *testing.T, by string) {
		f, q, _, jump := jumping(t)
		if !finish(t, q, takeOne(t, q), db.Result{Outcome: "unavailable", Wait: 4 * time.Minute}) {
			t.Fatal("the result was not written")
		}
		jump(by)
		if got := take(t, q, "sms", 1); len(got) != 0 {
			t.Fatal("taken during its wait")
		}
		exec(t, f.pool, "UPDATE messages SET next_at = next_at - interval '3 minutes 58 seconds' WHERE channel = 'sms'")
		if got := take(t, q, "sms", 1); len(got) != 0 {
			t.Fatal("taken about 2 s before the wait ends")
		}
		time.Sleep(2500 * time.Millisecond)
		if got := take(t, q, "sms", 1); len(got) != 1 {
			t.Error("not taken after its wait")
		}
	})
}

func TestTheWaitOfAChannelLastsThroughAJump(t *testing.T) {
	t.Parallel()
	eachJump(t, func(t *testing.T, by string) {
		f, q, _, jump := jumping(t)
		block(t, q, "sms", time.Hour)
		jump(by)
		if got := take(t, q, "sms", 1); len(got) != 0 {
			t.Error("a message of a channel that waits is taken")
		}
		if given(t, q, "sms") {
			t.Error("a slot of a channel that waits")
		}
		exec(t, f.pool, `UPDATE send_slots SET blocked_at = blocked_at - interval '59 minutes 58 seconds',
			blocked_until = blocked_until - interval '59 minutes 58 seconds' WHERE channel = 'sms'`)
		if given(t, q, "sms") {
			t.Error("a slot about 2 s before the wait ends")
		}
		time.Sleep(2500 * time.Millisecond)
		if !eventually(2*time.Second, func() bool { return given(t, q, "sms") }) {
			t.Error("no slot after the wait")
		}
	})
}

// The hour and the 70 minutes: what is left of them is as without the jump, 1 s
// at most more.
func TestTheHourAndThe70MinutesLastThroughAJump(t *testing.T) {
	t.Parallel()
	eachJump(t, func(t *testing.T, by string) {
		_, q, _, jump := jumping(t)
		ctx := context.Background()
		finish(t, q, takeOne(t, q), db.Result{Outcome: "unavailable", SentAgo: time.Second})
		m := takeOne(t, q)
		before, err := q.Check(ctx, m)
		if err != nil || before.Verdict != db.MaySend {
			t.Fatalf("before: %q, %v", before.Verdict, err)
		}
		jump(by)
		after, err := q.Check(ctx, m)
		if err != nil || after.Verdict != db.MaySend {
			t.Fatalf("after the jump: %q, %v; want may_send", after.Verdict, err)
		}
		for name, v := range map[string][2]time.Duration{
			"of the hour":   {before.SendLeft, after.SendLeft},
			"of the 70 min": {before.AskLeft, after.AskLeft},
		} {
			if passed := v[0] - v[1]; passed < 0 || passed > 2500*time.Millisecond {
				t.Errorf("%s %s was left and then %s", name, v[0], v[1])
			}
		}
	})
}

func TestAHeldPlaceIsNotLostByAJump(t *testing.T) {
	t.Parallel()
	eachJump(t, func(t *testing.T, by string) {
		f, q, _, jump := jumping(t)
		if s := slot(t, q, "sms"); !s.Given {
			t.Fatal("no slot")
		}
		lost := func() int {
			t.Helper()
			l, err := q.Lost(context.Background(), "sms")
			if err != nil {
				t.Fatal(err)
			}
			return len(l)
		}
		jump(by)
		if lost() != 0 {
			t.Fatal("the place is lost while its request may still wait")
		}
		exec(t, f.pool, "UPDATE send_places SET held_until = held_until - interval '9 seconds' WHERE held_until > '-infinity'")
		if lost() != 0 {
			t.Error("lost about 2 s before its time")
		}
		if !eventually(3500*time.Millisecond, func() bool { return lost() == 1 }) {
			t.Error("not lost after its time")
		}
	})
}

func TestALatePlaceStaysLateThroughAJump(t *testing.T) {
	t.Parallel()
	eachJump(t, func(t *testing.T, by string) {
		f, q, clock, jump := jumping(t)
		var held []db.Slot
		for range 200 {
			s := slot(t, q, "sms")
			if s.Given {
				held = append(held, s)
			}
			if len(held) == 10 {
				break
			}
			time.Sleep(s.Wait)
		}
		for _, s := range held {
			if err := q.Late(context.Background(), "sms", s); err != nil {
				t.Fatal(err)
			}
		}
		jump(by)
		// The late places show in the spacing of the slots: 1025 ms over 85 less
		// the late ones. The least of a few tries, as a slow call only adds.
		spacing := func() time.Duration {
			t.Helper()
			least := time.Hour
			for range 8 {
				var from time.Time
				err := clock.QueryRow(context.Background(), `UPDATE send_slots
					SET next_at = clock_timestamp() + interval '24 milliseconds'
					WHERE channel = 'sms' RETURNING next_at`).Scan(&from)
				if err != nil {
					t.Fatal(err)
				}
				s := slot(t, q, "sms")
				free(t, q, "sms", s)
				if s.Given {
					least = min(least, nextAt(t, f.pool, "sms").Sub(from))
				}
			}
			return least
		}
		if got := spacing(); got < 13600*time.Microsecond || got > 13800*time.Microsecond {
			t.Fatalf("slots %s apart, want 13.667 ms with 10 places late", got)
		}
		exec(t, f.pool, "UPDATE send_places SET late_until = late_until - interval '56 seconds' WHERE late_until > '-infinity'")
		if got := spacing(); got < 13600*time.Microsecond {
			t.Errorf("slots %s apart about 4 s before the places stop being late", got)
		}
		time.Sleep(4500 * time.Millisecond)
		if got := spacing(); got > 12150*time.Microsecond {
			t.Errorf("slots %s apart after the 60 s, want 12.059 ms", got)
		}
	})
}

// behind sets the steady clock that far behind the clock of the database (ahead
// if negative), with no keeper: it moves on by a second at most.
func behind(t *testing.T, pool *pgxpool.Pool, by string) {
	t.Helper()
	exec(t, pool, "UPDATE steady_clock SET at = clock_timestamp() - interval '"+by+"', seen_at = clock_timestamp()")
}

// Which clock each time is written by: a wait by the steady one, here an hour
// behind; a time that is shown, and the spacing of the slots, by the database.
func TestEveryTimeIsWrittenByItsClock(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f, q := queued(t, 1)
	store := f.store
	behind(t, f.pool, "1 hour")
	near := func(what, clock, column, from string, offset int) {
		t.Helper()
		var off float64
		err := f.pool.QueryRow(ctx, "SELECT extract(epoch FROM "+column+" - "+clock+")::float8 FROM "+from).Scan(&off)
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if off < float64(offset)-5 || off > float64(offset)+1 {
			t.Errorf("%s: %s is %.1f s from %s, want %d", what, column, off, clock, offset)
		}
	}
	steady := func(what, column, from string, offset int) {
		t.Helper()
		near(what, "steady_now()", column, from, offset)
	}
	shown := func(what, column, from string) {
		t.Helper()
		near(what, "clock_timestamp()", column, from, 0)
	}

	m := takeOne(t, q)
	steady("lease", "next_at", "messages WHERE channel = 'sms'", 60)
	steady("lease", "leased_at", "attempts", 0)
	finish(t, q, m, db.Result{Outcome: "unavailable", SentAgo: 2 * time.Second, Wait: 4 * time.Minute})
	steady("wait of a message", "next_at", "messages WHERE channel = 'sms'", 240)
	steady("request", "sent_at", "attempts", -2)
	shown("end of an attempt", "ended_at", "attempts")

	s := slot(t, q, "sms")
	steady("hold", "held_until", "send_places WHERE held_until > '-infinity'", 11)
	shown("spacing of the slots", "next_at", "send_slots WHERE channel = 'sms'")
	if err := q.Late(ctx, "sms", s); err != nil {
		t.Fatal(err)
	}
	steady("late place", "late_until", "send_places WHERE late_until > '-infinity'", 60)
	block(t, q, "email", 30*time.Second)
	steady("wait of a channel", "blocked_at", "send_slots WHERE channel = 'email'", 0)
	steady("wait of a channel", "blocked_until", "send_slots WHERE channel = 'email'", 30)

	latest := "campaigns ORDER BY id DESC LIMIT 1"
	c := create(t, store, "new")
	steady("a new campaign", "attempt_ends_at", latest, 70)
	if err := store.FinishAttempt(ctx, c.ID, 1, db.Outcome{State: db.Failed}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ClaimAttempt(ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	steady("another attempt", "attempt_ends_at", latest, 70)
	ask(t, store, c.ID, 2, twoQuestions)
	answer(t, store, c.ID, 1, twoAnswers)
	steady("answers", "attempt_ends_at", latest, 70)
	ready := readyCampaign(t, store, "ready", segment.Everyone())
	claim(t, store, ready.ID)
	steady("content", "content_ends_at", latest, 70)
}

// Row 12: a stop makes a waiting message due by the steady clock.
func TestAStopMakesAWaitingMessageDueByTheSteadyClock(t *testing.T) {
	t.Parallel()
	for name, by := range map[string]string{"10 min behind": "10 minutes", "10 min ahead": "-10 minutes"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, q := queued(t, 1)
			behind(t, f.pool, by)
			finish(t, q, takeOne(t, q), db.Result{Outcome: "unavailable", Wait: 4 * time.Minute})
			campaign := queryInt(t, f.pool, "SELECT campaign_id FROM messages LIMIT 1")
			if _, err := f.store.Stop(context.Background(), int64(campaign)); err != nil {
				t.Fatal(err)
			}
			due := queryInt(t, f.pool, `SELECT count(*) FROM messages WHERE state = 'sending'
				AND next_at <= steady_now() AND next_at > steady_now() - interval '5 seconds'`)
			if due != 1 {
				t.Error("the waiting message is not due now by the steady clock")
			}
			if got := take(t, q, "sms", 1); len(got) != 1 {
				t.Error("the waiting message is not taken at once")
			}
		})
	}
}

// preparation is one of the three things an LLM is asked for.
type preparation struct {
	start  func() (id int64, attempt int)
	again  func(id int64) error // another attempt, while one runs or after it
	finish func(id int64, attempt int) error
	column string
}

// Row 10: the attempt lasts its 70 s through a jump.
func TestAnAttemptOfTheModelLastsThroughAJump(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, what := range []string{"segment", "answers", "content"} {
		for _, by := range []string{"80 seconds", "1 hour", "-1 hour"} {
			t.Run(what+", "+by, func(t *testing.T) {
				t.Parallel()
				owner, _ := campaigns(t)
				movable(t, owner)
				app := as(t, owner, map[string]string{"search_path": "moved, pg_catalog, public", "role": "campaign_app"})
				keep(t, app)
				beating(t, app, 4*time.Second)
				store := db.NewStore(app)
				result := db.Outcome{State: db.Ready, Rule: segment.Everyone()}
				segmentAgain := func(id int64) error { _, err := store.ClaimAttempt(ctx, id); return err }
				segmentFinish := func(id int64, n int) error { return store.FinishAttempt(ctx, id, n, result) }
				p := map[string]preparation{
					"segment": {func() (int64, int) { return create(t, store, "a brief").ID, 1 },
						segmentAgain, segmentFinish, "attempt_ends_at"},
					"answers": {func() (int64, int) {
						id := asking(t, store)
						return id, answer(t, store, id, 1, twoAnswers).Attempt
					}, segmentAgain, segmentFinish, "attempt_ends_at"},
					"content": {func() (int64, int) {
						id := readyCampaign(t, store, "a brief", segment.Everyone()).ID
						return id, claim(t, store, id).ContentAttempt
					}, func(id int64) error {
						_, err := store.ClaimContent(ctx, id, read(t, store, id).Version)
						return err
					}, func(id int64, n int) error {
						return store.FinishContent(ctx, id, n, content.Texts{SMS: "Merhaba"}, "")
					}, "content_ends_at"},
				}[what]
				lives, livesAttempt := p.start()
				ends, endsAttempt := p.start()
				jumpBy(t, owner, by)

				if err := p.again(lives); err == nil {
					t.Fatal("a second attempt starts while the first one runs")
				}
				if err := p.finish(lives, livesAttempt); err != nil {
					t.Errorf("the result of a running attempt is refused: %v", err)
				}
				exec(t, owner, "UPDATE campaigns SET "+p.column+" = "+p.column+" - interval '68 seconds' WHERE "+p.column+" IS NOT NULL")
				time.Sleep(2500 * time.Millisecond)
				if err := p.finish(ends, endsAttempt); !errors.Is(err, db.ErrAttemptOver) {
					t.Errorf("a result after 70 s: %v, want the attempt over", err)
				}
				if err := p.again(ends); err != nil {
					t.Errorf("no new attempt after 70 s: %v", err)
				}
			})
		}
	}
}
