package httpapi_test

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/httpapi"
)

// newWideSite is newSite with a connection for each of many requests.
func newWideSite(t *testing.T, model httpapi.LLM) site {
	t.Helper()
	ctx := context.Background()
	owner := dbtest.New(t)
	if err := db.Migrate(ctx, owner); err != nil {
		t.Fatal(err)
	}
	config := owner.Config()
	config.ConnConfig.RuntimeParams["role"] = "campaign_app"
	config.MaxConns = 25
	app, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	store := db.NewStore(app)
	jobs := httpapi.NewCampaigns(store, model)
	t.Cleanup(jobs.Stop)
	return site{owner, httpapi.New(store, static, jobs.Routes), jobs}
}

// Row 29: twenty requests are all waiting in the database at once.
func TestTwentyRequestsToProduceAgainOverlapAndMakeOneCall(t *testing.T) {
	h, model := holding(1)
	model.AtOnce = 20
	s := newWideSite(t, model)
	id := s.post(t, simpleBrief)
	version := s.content(t, id, "ready").Version

	ctx := context.Background()
	lock, err := s.owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback(ctx)
	if _, err := lock.Exec(ctx, "SELECT 1 FROM campaigns FOR UPDATE"); err != nil {
		t.Fatal(err)
	}
	const n = 20
	var statuses [n]int
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { statuses[i] = s.again(id, version).Code })
	}
	for deadline := time.Now().Add(4 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		var waiting int
		err := s.owner.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting)
		if err != nil {
			t.Fatal(err)
		}
		if waiting >= n {
			break
		}
		if time.Now().After(deadline) {
			t.Errorf("%d requests are waiting, want %d", waiting, n)
			break
		}
	}
	if err := lock.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	want := slices.Repeat([]int{409}, n)
	want[0] = 202
	slices.Sort(statuses[:])
	slices.Sort(want)
	if !slices.Equal(statuses[:], want) {
		t.Fatalf("statuses %v, want one 202 and the rest 409", statuses)
	}
	h.wait(t)
	h.release <- struct{}{}
	s.content(t, id, "ready")
	s.jobs.Stop()
	if calls := h.asked.Load(); calls != 2 {
		t.Errorf("%d content calls, want 2", calls)
	}
}
