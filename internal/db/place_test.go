package db_test

// The places of a channel: at most 10 requests of all workers wait at once. A
// place without an answer is freed only by who has heard the provider again.

import (
	"context"
	"maps"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
	"campaign-composer/internal/db/dbtest"
)

const places = 10

// collect takes slots of channel until it has limit of them or was given none for
// 300 ms. A slow machine needs longer than that for all of them.
func collect(t *testing.T, q *db.Queue, channel string, limit int) (got []db.Slot) {
	t.Helper()
	for deadline := time.Now().Add(300 * time.Millisecond); len(got) < limit && time.Now().Before(deadline); {
		s := slot(t, q, channel)
		if s.Given {
			got = append(got, s)
			deadline = time.Now().Add(300 * time.Millisecond)
		}
		time.Sleep(min(max(s.Wait, time.Millisecond), 20*time.Millisecond))
	}
	return got
}

// still is a queue whose clock stands at a time the test sets.
type still struct {
	t    *testing.T
	pool *pgxpool.Pool
	q    *db.Queue
	at   time.Time
}

func stillClock(t *testing.T) *still {
	t.Helper()
	f := newFixture(t)
	return &still{t, f.pool, clockedQueue(t, f.pool, "at"), time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)}
}

func (c *still) move(d time.Duration) {
	c.t.Helper()
	c.at = c.at.Add(d)
	if _, err := c.pool.Exec(context.Background(), "UPDATE moved.clock SET at = $1", c.at); err != nil {
		c.t.Fatal(err)
	}
}

// ask asks for a slot of SMS while its time is free: only a place can be missing.
func (c *still) ask() db.Slot {
	c.t.Helper()
	setNextAt(c.t, c.pool, "sms", c.at)
	return slot(c.t, c.q, "sms")
}

// hold takes all places and checks that there is no further one.
func (c *still) hold() (held []db.Slot) {
	c.t.Helper()
	for range places {
		s := c.ask()
		if !s.Given {
			c.t.Fatalf("only %d places of %d: %+v", len(held), places, s)
		}
		held = append(held, s)
	}
	if s := c.ask(); s.Given {
		c.t.Fatalf("a slot for request %d while %d wait: %+v", places+1, places, s)
	}
	return held
}

func (c *still) lost(want int) []db.Slot {
	c.t.Helper()
	got, err := c.q.Lost(context.Background(), "sms")
	if err != nil {
		c.t.Fatalf("lost: %v", err)
	}
	if len(got) != want {
		c.t.Fatalf("%d places are lost, want %d", len(got), want)
	}
	return got
}

func (c *still) late(held []db.Slot) {
	c.t.Helper()
	for _, s := range held {
		if err := c.q.Late(context.Background(), "sms", s); err != nil {
			c.t.Fatalf("late: %v", err)
		}
	}
}

func holders(slots []db.Slot) map[[2]int64]bool {
	set := map[[2]int64]bool{}
	for _, s := range slots {
		set[[2]int64{int64(s.Place), s.Token}] = true
	}
	return set
}

// Row 42: 20 callers at once.
func TestAtMostTenRequestsOfAChannelHaveAPlace(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	q := db.NewQueue(workerPool(t, f.pool, nil))

	var wg sync.WaitGroup
	var mu sync.Mutex
	var held []db.Slot
	begin := make(chan struct{})
	for range 20 {
		wg.Go(func() {
			<-begin
			for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); {
				s, err := q.Slot(context.Background(), "sms", 0)
				if err != nil {
					t.Errorf("slot: %v", err)
					return
				}
				if s.Given {
					mu.Lock()
					held = append(held, s)
					mu.Unlock()
					return
				}
				time.Sleep(min(max(s.Wait, time.Millisecond), 20*time.Millisecond))
			}
		})
	}
	close(begin)
	wg.Wait()

	if len(held) != places {
		t.Fatalf("%d of 20 callers were given a slot, want %d", len(held), places)
	}
	numbers := map[int]bool{}
	for _, s := range held {
		numbers[s.Place] = true
	}
	if len(numbers) != places {
		t.Errorf("%d places for %d holders", len(numbers), places)
	}
	time.Sleep(50 * time.Millisecond) // the time of the next slot is free
	before := nextAt(t, f.pool, "sms")
	for range 3 {
		if s := slot(t, q, "sms"); s.Given {
			t.Errorf("an 11th slot: %+v", s)
		}
	}
	if after := nextAt(t, f.pool, "sms"); !after.Equal(before) {
		t.Errorf("without a place the time moved on by %s", after.Sub(before))
	}
	if n := len(collect(t, q, "email", places+1)); n != places {
		t.Errorf("%d email slots beside 10 SMS places held, want %d", n, places)
	}
	if err := q.Free(context.Background(), "sms", held[0]); err != nil {
		t.Fatalf("free: %v", err)
	}
	if n := len(collect(t, q, "sms", 2)); n != 1 {
		t.Errorf("%d slots after one place was given back, want 1", n)
	}
}

// Row 45: the place is free and taken again before its old holder gives it back.
func TestAnOldHolderDoesNotFreeThePlaceOfAnother(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	q := db.NewQueue(workerPool(t, f.pool, nil))
	ctx := context.Background()
	held := collect(t, q, "sms", places+1)
	if len(held) != places {
		t.Fatalf("%d slots without one given back, want %d", len(held), places)
	}
	old := held[0]
	if err := q.Free(ctx, "sms", old); err != nil {
		t.Fatalf("free: %v", err)
	}
	// No other place can be chosen: the free ones are counted as late.
	exec(t, f.pool, `UPDATE send_places SET late_until = clock_timestamp() + interval '30 seconds'
		WHERE channel = 'sms' AND held_until = '-infinity' AND place <> `+strconv.Itoa(old.Place))
	again := collect(t, q, "sms", 1)
	if len(again) != 1 || again[0].Place != old.Place || again[0].Token == old.Token {
		t.Fatalf("after %+v was given back: %+v; want its place with another token", old, again)
	}

	if err := q.Free(ctx, "sms", old); err != nil {
		t.Errorf("free by the old holder: %v", err)
	}
	if err := q.Late(ctx, "sms", old); err != nil {
		t.Errorf("late by the old holder: %v", err)
	}
	if got := collect(t, q, "sms", 1); len(got) != 0 {
		t.Errorf("the old holder freed the place of another: %+v", got)
	}
	if queryInt(t, f.pool, `SELECT count(*) FROM send_places
		WHERE channel = 'sms' AND late_until = '-infinity' AND place = `+strconv.Itoa(old.Place)) != 1 {
		t.Error("the old holder made the place of another count as late")
	}
}

// Row 44: a place without an answer. Time alone lists it, and never frees it.
func TestAPlaceHeldForMoreThan11SecondsIsLostAndStaysHeld(t *testing.T) {
	t.Parallel()
	c := stillClock(t)
	held := c.hold()
	c.lost(0)
	c.move(10900 * time.Millisecond)
	c.lost(0)
	c.move(200 * time.Millisecond)
	lost := c.lost(places)
	if got, want := holders(lost), holders(held); len(got) != places || !maps.Equal(got, want) {
		t.Errorf("lost %v, held %v", got, want)
	}
	if s := c.ask(); s.Given {
		t.Errorf("time alone freed a place: %+v", s)
	}
	c.late(lost[:1])
	if s := c.ask(); !s.Given {
		t.Errorf("no slot after one lost place was freed: %+v", s)
	}
	if s := c.ask(); s.Given {
		t.Errorf("a second slot after one lost place was freed: %+v", s)
	}
}

// Row 46.
func TestPlacesWhenTheClockOfTheDatabaseJumps(t *testing.T) {
	t.Parallel()
	for name, jump := range map[string]time.Duration{"1 h forward": time.Hour, "1 h back": -time.Hour} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := stillClock(t)
			c.hold()
			c.move(jump)
			if s := c.ask(); s.Given {
				t.Fatalf("an 11th request waits after the jump: %+v", s)
			}
			// The channel does not stop for good.
			c.late(c.lost(places))
			c.hold()
		})
	}
}

// Row 49: what was sent from a late place may still arrive, so for 60 s the
// others go slower. 1.025 s / (85 - late places), never under 12.059 ms.
func TestTheIntervalIsLongerWhilePlacesAreLate(t *testing.T) {
	t.Parallel()
	c := stillClock(t)
	interval := func(late int, least, most time.Duration) {
		t.Helper()
		s := c.ask()
		if !s.Given {
			t.Fatalf("%d late: no slot: %+v", late, s)
		}
		if got := nextAt(t, c.pool, "sms").Sub(c.at); got < least || got > most {
			t.Errorf("%d late places: the interval is %s, want %s to %s", late, got, least, most)
		}
		if err := c.q.Free(context.Background(), "sms", s); err != nil {
			t.Fatalf("free: %v", err)
		}
	}
	// 1.025 s / 85 is 12.059 ms (12058823 ns), in the microseconds of the database.
	none := func() { t.Helper(); interval(0, 12058*time.Microsecond, 12059*time.Microsecond) }
	becomeLate := func() {
		t.Helper()
		c.hold()
		c.move(12 * time.Second)
		c.late(c.lost(places))
	}

	none()
	becomeLate()
	interval(10, 13666*time.Microsecond, 13667*time.Microsecond)
	for range 4 { // 48 s: the first are still late
		becomeLate()
	}
	interval(50, 29285*time.Microsecond, 29286*time.Microsecond)
	c.move(61 * time.Second)
	none()
}

// Row 47: a database of the version before, as in an installation that is there.
func TestAnOlderDatabaseGetsThePlacesAllFree(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	exec(t, pool, "CREATE TABLE schema_migrations (name text PRIMARY KEY)")
	for _, name := range []string{"001_people", "002_name_needs_letter", "003_app_role", "004_campaigns",
		"005_request_key", "006_content_approval", "007_sending"} {
		file := "migrations/" + name + ".sql"
		sql, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		exec(t, pool, string(sql))
		exec(t, pool, "INSERT INTO schema_migrations (name) VALUES ('"+file+"')")
	}
	migrateOnly(t, pool)

	if queryInt(t, pool, "SELECT count(*) FROM pg_class WHERE oid = to_regclass('send_places')") != 1 {
		t.Fatal("no table send_places")
	}
	for _, channel := range []string{"sms", "email"} {
		var all, free int
		err := pool.QueryRow(context.Background(), `SELECT count(*),
			count(*) FILTER (WHERE held_until = '-infinity' AND late_until = '-infinity')
			FROM send_places WHERE channel = $1`, channel).Scan(&all, &free)
		if err != nil || all != 60 || free != 60 {
			t.Errorf("%s: %d places, %d free (%v); want 60 and 60", channel, all, free, err)
		}
	}
}

// Row 45: a place given back in the meantime is not made late: its request was
// answered.
func TestAPlaceGivenBackIsNotMadeLate(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	q := db.NewQueue(workerPool(t, f.pool, nil))
	s := slot(t, q, "sms")
	free(t, q, "sms", s)
	if err := q.Late(context.Background(), "sms", s); err != nil {
		t.Fatal(err)
	}
	var late int
	err := f.pool.QueryRow(context.Background(),
		"SELECT count(*) FROM send_places WHERE late_until > '-infinity'").Scan(&late)
	if err != nil || late != 0 {
		t.Errorf("%d places are late (%v), want 0", late, err)
	}
}
