// Package chaos runs the whole system as real processes under random errors, a
// killed worker, withdrawn permissions, a stop and jumps of the clock of the
// database, and then holds the records of the provider against the database.
package chaos

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"strconv"
	"testing"
	"time"
)

// fixedSeed is the one of `make test`.
const fixedSeed = 1

// The briefs, and who the marketer means by each, asked from the data itself.
// $1 is the first instant of the period.
var campaigns = [2]struct {
	example, days int
	audience      string
}{
	{0, 30, `SELECT id FROM people p WHERE city = 'İstanbul'
		AND EXISTS (SELECT FROM cart_additions c WHERE c.person_id = p.id AND c.added_at >= $1 AND c.added_at <= now())
		AND NOT EXISTS (SELECT FROM orders o WHERE o.person_id = p.id AND o.ordered_at >= $1 AND o.ordered_at <= now())`},
	{1, 90, `SELECT person_id FROM orders WHERE ordered_at >= $1 AND ordered_at <= now()
		GROUP BY person_id HAVING count(*) >= 3`},
}

// TestLoginChaos sets the passwords of the roles, those of cmd/api and
// cmd/worker. CHAOS_SEED runs one seed, CHAOS_SEEDS that many new ones.
func TestLoginChaos(t *testing.T) {
	seeds := []uint64{fixedSeed}
	if v := os.Getenv("CHAOS_SEED"); v != "" {
		seed, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			t.Fatalf("CHAOS_SEED: %v", err)
		}
		seeds = []uint64{seed}
	} else if v := os.Getenv("CHAOS_SEEDS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			t.Fatalf("CHAOS_SEEDS must be a number above 0, not %q", v)
		}
		seeds = nil
		first := uint64(time.Now().Unix()%1_000_000) * 100
		for i := range n {
			seeds = append(seeds, first+uint64(i))
		}
	}
	binaries := build(t)
	for _, seed := range seeds {
		t.Run(fmt.Sprintf("seed=%d", seed), func(t *testing.T) {
			defer func() {
				if t.Failed() {
					t.Logf("SEED %d FAILED. Run it again with: make test-chaos SEED=%d", seed, seed)
				}
			}()
			run(t, binaries, seed)
		})
	}
}

// run is one round. What happens when is drawn from the seed and measured in
// requests seen, not in time. The provider's own draws and the order of the
// processes are not the seed's.
func run(t *testing.T, binaries string, seed uint64) {
	r := rand.New(rand.NewPCG(seed, 12))
	s := start(t, binaries, r)

	var ids [2]int64
	for i, c := range campaigns {
		ids[i] = s.approve(c.example)
		s.audienceIsWhatWasApproved(ids[i], c.days, c.audience)
	}
	s.load(ids)
	a, b := s.total(ids[0]), s.total(ids[1])
	t.Logf("messages: %d and %d", a, b)

	for i := range s.workers {
		s.workers[i] = s.worker(i)
	}
	part := func(of int, from, to float64) int { return int(float64(of) * (from + (to-from)*r.Float64())) }
	// The two jumps of the clock have a source of their own: how much is drawn
	// from r before them depends on timing.
	drawn := rand.New(rand.NewPCG(seed, 15))
	jumps := []time.Duration{2 * time.Minute, time.Hour, -time.Hour}
	first, second := jumps[drawn.IntN(len(jumps))], jumps[drawn.IntN(len(jumps))]

	// A worker dies holding a message; which one and whether the provider has
	// the message already is drawn.
	victim := r.IntN(len(s.workers))
	s.proxy.until(part(a, .05, .15), "the moment of the kill", s)
	killed := s.proxy.arm(trap{kind: kill, worker: victim, campaign: -1, count: 1, forward: r.IntN(2) == 0})
	s.wait("a request of the worker to be killed", func() bool { return killed.full() })
	// What it held: open attempts from before now, which no living worker keeps
	// open for longer than a request and its result take.
	s.workers[victim].kill()
	now := s.databaseTime()
	if err := s.pool.QueryRow(context.Background(), "SELECT clock_timestamp()").Scan(&s.killed); err != nil {
		t.Fatal(err)
	}
	s.proxy.mu.Lock()
	s.killedAt, s.died = now, time.Now()
	s.proxy.mu.Unlock()
	close(killed.release)
	restart := s.proxy.seen() + 40 + r.IntN(60)
	s.jump(first) // while the dead worker's messages are still leased to it

	s.proxy.until(part(a, .18, .24), "the first withdrawal", s)
	s.withdraw(5+r.IntN(5), nil)
	s.proxy.until(restart, "the restart", s)
	s.workers[victim] = s.worker(victim)
	s.proxy.until(part(a, .3, .4), "the second withdrawal", s)
	s.withdraw(5+r.IntN(5), nil)

	// The stop, with requests of its campaign on their way: some are answered
	// with a 503 after it, some are cut and reach the provider later.
	s.proxy.until(part(a, .45, .6), "the stop", s)
	failing := s.proxy.arm(trap{kind: fail503, campaign: 0, count: 3})
	late := s.proxy.arm(trap{kind: lateCut, campaign: 0, count: 3})
	s.wait("the requests on their way at the stop", func() bool { return failing.full() && late.full() })
	s.stop(ids[0])
	close(failing.release)

	// The same in the other campaign, with a withdrawal instead of a stop, and
	// a 400.
	s.proxy.until(s.proxy.seen()+part(b, .15, .3), "the second campaign", s)
	bad := s.proxy.arm(trap{kind: fail400, campaign: 1, count: 2})
	failing = s.proxy.arm(trap{kind: fail503, campaign: 1, count: 2})
	late = s.proxy.arm(trap{kind: lateCut, campaign: 1, count: 2})
	gone := s.proxy.arm(trap{kind: lost, campaign: 1, count: 2})
	s.wait("the requests on their way at a withdrawal", func() bool {
		return bad.full() && failing.full() && late.full() && gone.full()
	})
	s.jump(second) // while requests are cut and in the network
	close(bad.release)
	s.withdraw(0, append(failing.people(s), late.people(s)...))
	close(failing.release)
	s.withdraw(5+r.IntN(5), nil)

	s.wait("every message to be final and no request left in the network", func() bool {
		return s.number(`SELECT count(*) FROM messages WHERE state IN ('queued', 'sending')`) == 0 && s.proxy.inside() == 0
	})
	s.done()
	for _, p := range s.processes {
		if p.hasEnded() && !p.killed {
			t.Errorf("a process ended by itself: %s", p.tail())
		}
	}
	s.check(ids)
}
