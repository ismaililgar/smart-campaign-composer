package db_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/content"
	"campaign-composer/internal/db"
	"campaign-composer/internal/segment"
)

var (
	bothChannels = content.Channels{SMS: true, Email: true}
	oldTexts     = content.Texts{SMS: " eski SMS ", Subject: "eski konu", Body: "Merhaba {{first_name}},\neski"}
	newTexts     = content.Texts{SMS: "yeni SMS", Subject: "yeni konu", Body: "yeni metin"}
)

func readCampaign(t *testing.T, store *db.Store, id int64) db.Campaign {
	t.Helper()
	c, err := store.Campaign(context.Background(), id)
	if err != nil {
		t.Fatalf("read campaign %d: %v", id, err)
	}
	return c
}

// readyCampaign is a campaign with brief whose segment is rule.
func readyCampaign(t *testing.T, store *db.Store, brief string, rule segment.Rule) db.Campaign {
	t.Helper()
	c := create(t, store, brief)
	err := store.FinishAttempt(context.Background(), c.ID, c.Attempt, db.Outcome{State: db.Ready, Rule: rule})
	if err != nil {
		t.Fatalf("finish the segment: %v", err)
	}
	return readCampaign(t, store, c.ID)
}

// claim starts a production of the content.
func claim(t *testing.T, store *db.Store, id int64) db.Campaign {
	t.Helper()
	c, err := store.ClaimContent(context.Background(), id, readCampaign(t, store, id).Version)
	if err != nil {
		t.Fatalf("claim the content of %d: %v", id, err)
	}
	return c
}

// produce gives the campaign these texts, through a production.
func produce(t *testing.T, store *db.Store, id int64, texts content.Texts, problem string) db.Campaign {
	t.Helper()
	c := claim(t, store, id)
	if err := store.FinishContent(context.Background(), id, c.ContentAttempt, texts, problem); err != nil {
		t.Fatalf("finish the content of %d: %v", id, err)
	}
	return readCampaign(t, store, id)
}

// approveByHand marks a campaign as approved, without an approval.
func approveByHand(t *testing.T, pool *pgxpool.Pool, id int64) {
	t.Helper()
	tag, err := pool.Exec(context.Background(), "UPDATE campaigns SET approved_at = now() WHERE id = $1", id)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("mark as approved: %v", err)
	}
}

// stored is the row of a campaign with all its columns.
func stored(t *testing.T, pool *pgxpool.Pool, id int64) (row string) {
	t.Helper()
	err := pool.QueryRow(context.Background(), "SELECT to_jsonb(c)::text FROM campaigns c WHERE id = $1", id).Scan(&row)
	if err != nil {
		t.Fatalf("read the row of %d: %v", id, err)
	}
	return row
}

// wantContent fails unless the campaign stands like this.
func wantContent(t *testing.T, what string, c db.Campaign, state db.ContentState, texts content.Texts, problem string) {
	t.Helper()
	if c.Content != state || c.Texts != texts || c.ContentProblem != problem {
		t.Errorf("%s: %s %+v %q, want %s %+v %q", what, c.Content, c.Texts, c.ContentProblem, state, texts, problem)
	}
}

// Row 21.
func TestContentIsClaimedOnlyWithAReadySegmentThatIsNotBusyOrApproved(t *testing.T) {
	ctx := context.Background()
	pool, store := campaigns(t)

	// Every state of the segment but ready.
	for _, c := range []struct {
		state       db.State
		interrupted bool
	}{
		{db.Preparing, false}, {db.Preparing, true}, {db.Question, false}, {db.Unsupported, false},
		{db.NotRecognized, false}, {db.Failed, false},
	} {
		campaign := create(t, store, "a brief")
		switch {
		case c.interrupted:
			if err := store.EndAttempt(ctx, campaign.ID, campaign.Attempt); err != nil {
				t.Fatal(err)
			}
		case c.state != db.Preparing:
			if err := store.FinishAttempt(ctx, campaign.ID, campaign.Attempt, db.Outcome{State: c.state}); err != nil {
				t.Fatal(err)
			}
		}
		before := stored(t, pool, campaign.ID)
		if _, err := store.ClaimContent(ctx, campaign.ID, 1); !errors.Is(err, db.ErrNotReady) {
			t.Errorf("%s, interrupted %v: %v, want ErrNotReady", c.state, c.interrupted, err)
		}
		if stored(t, pool, campaign.ID) != before {
			t.Errorf("%s: the row changed", c.state)
		}
	}

	if _, err := store.ClaimContent(ctx, 999_999, 1); !errors.Is(err, db.ErrNoCampaign) {
		t.Errorf("no campaign: %v", err)
	}

	id := readyCampaign(t, store, "a brief", segment.Everyone()).ID
	first := readCampaign(t, store, id)
	if first.Version != 1 || first.ContentAttempt != 0 || first.Channels != bothChannels || first.Receipt != nil {
		t.Errorf("a new campaign: version %d, attempt %d, channels %+v, receipt %v; want 1, 0, both, none",
			first.Version, first.ContentAttempt, first.Channels, first.Receipt)
	}
	wantContent(t, "new", first, db.ContentNone, content.Texts{}, "")

	got, err := store.ClaimContent(ctx, id, 1)
	if err != nil || got.ID != id || got.Version != 2 || got.ContentAttempt != 1 || got.Content != db.ContentRunning {
		t.Fatalf("claim: %+v, %v; want version 2, attempt 1, running", got, err)
	}
	// The production ends in the database 70 s from now.
	var left float64
	err = pool.QueryRow(ctx,
		"SELECT extract(epoch FROM content_ends_at - now())::float8 FROM campaigns WHERE id = $1", id).Scan(&left)
	if err != nil || left <= 60 || left > 70 {
		t.Errorf("the production has %v s in the database, %v; want about 70", left, err)
	}
	wantContent(t, "claimed", readCampaign(t, store, id), db.ContentRunning, content.Texts{}, "")
	if _, err := store.ClaimContent(ctx, id, 2); !errors.Is(err, db.ErrContentRunning) {
		t.Errorf("while running: %v, want ErrContentRunning", err)
	}

	// Ready, failed and interrupted content may all be produced again.
	if err := store.FinishContent(ctx, id, 1, oldTexts, ""); err != nil {
		t.Fatal(err)
	}
	produce(t, store, id, content.Texts{}, "bir sorun")
	c := claim(t, store, id)
	if err := store.EndContent(ctx, id, c.ContentAttempt); err != nil {
		t.Fatal(err)
	}
	claim(t, store, id)

	approved := readyCampaign(t, store, "another brief", segment.Everyone())
	approved = produce(t, store, approved.ID, oldTexts, "")
	approveByHand(t, pool, approved.ID)
	before := stored(t, pool, approved.ID)
	if _, err := store.ClaimContent(ctx, approved.ID, approved.Version); !errors.Is(err, db.ErrApproved) {
		t.Errorf("approved: %v, want ErrApproved", err)
	}
	if stored(t, pool, approved.ID) != before {
		t.Error("the approved row changed")
	}
}

// waitForLocks waits until n statements of this database wait for a lock.
func waitForLocks(t *testing.T, pool *pgxpool.Pool, n int) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		var waiting int
		err := pool.QueryRow(context.Background(), `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting)
		if err != nil {
			t.Fatal(err)
		}
		if waiting >= n {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d statements wait for a lock, want %d", waiting, n)
		}
	}
}

// wideStore is a store of the app with a connection for each of many requests.
func wideStore(t *testing.T, pool *pgxpool.Pool) *db.Store {
	t.Helper()
	config := pool.Config()
	config.ConnConfig.RuntimeParams["role"] = "campaign_app"
	config.MaxConns = 25
	app, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	return db.NewStore(app)
}

// atOnce runs do n times while the row of campaign id is locked, so that all of
// them are under way before any can change it.
func atOnce(t *testing.T, pool *pgxpool.Pool, id int64, n int, do func() error) []error {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SELECT 1 FROM campaigns WHERE id = $1 FOR UPDATE", id); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, n)
	for range n {
		go func() { ended <- do() }()
	}
	waitForLocks(t, pool, n)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var all []error
	for range n {
		all = append(all, <-ended)
	}
	return all
}

// succeeded counts the nil errors and fails on an error that is none of want.
func succeeded(t *testing.T, all []error, want ...error) (n int) {
	t.Helper()
	for _, err := range all {
		if err == nil {
			n++
			continue
		}
		known := false
		for _, w := range want {
			known = known || errors.Is(err, w)
		}
		if !known {
			t.Errorf("error %v, want one of %v", err, want)
		}
	}
	return n
}

// Row 22.
func TestOneClaimOfTheSameVersionStartsOneAttempt(t *testing.T) {
	ctx := context.Background()
	pool, store := campaigns(t)

	id := readyCampaign(t, store, "twice", segment.Everyone()).ID
	if _, err := store.ClaimContent(ctx, id, 1); err != nil {
		t.Fatalf("claim: %v", err)
	}
	_, err := store.ClaimContent(ctx, id, 1)
	if !errors.Is(err, db.ErrContentRunning) && !errors.Is(err, db.ErrOldVersion) {
		t.Errorf("twice in a row: %v", err)
	}
	// The same request again when the production is done, as after a lost answer.
	if err := store.FinishContent(ctx, id, 1, oldTexts, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ClaimContent(ctx, id, 1); !errors.Is(err, db.ErrOldVersion) {
		t.Errorf("after the production: %v, want ErrOldVersion", err)
	}
	if c := readCampaign(t, store, id); c.ContentAttempt != 1 || c.Content != db.ContentReady {
		t.Errorf("attempt %d, %s; want one attempt, ready", c.ContentAttempt, c.Content)
	}

	id = readyCampaign(t, store, "at the same time", segment.Everyone()).ID
	wide := wideStore(t, pool)
	all := atOnce(t, pool, id, 20, func() error {
		_, err := wide.ClaimContent(ctx, id, 1)
		return err
	})
	if n := succeeded(t, all, db.ErrContentRunning, db.ErrOldVersion); n != 1 {
		t.Errorf("%d of 20 claims succeeded, want 1", n)
	}
	if c := readCampaign(t, store, id); c.ContentAttempt != 1 || c.Version != 2 {
		t.Errorf("attempt %d, version %d; want 1, 2", c.ContentAttempt, c.Version)
	}
}

// Row 23.
func TestOnlyAResultInTimeOfTheLatestAttemptIsStored(t *testing.T) {
	ctx := context.Background()
	pool, store := campaigns(t)
	ready := func() int64 {
		c := readyCampaign(t, store, "a brief", segment.Everyone())
		return produce(t, store, c.ID, oldTexts, "").ID
	}
	unchanged := func(what string, id int64, attempt int, want ...error) {
		t.Helper()
		before := stored(t, pool, id)
		for _, problem := range []string{"", "bir sorun"} {
			err := store.FinishContent(ctx, id, attempt, newTexts, problem)
			known := false
			for _, w := range want {
				known = known || errors.Is(err, w)
			}
			if !known {
				t.Errorf("%s: %v, want %v", what, err, want)
			}
			if after := stored(t, pool, id); after != before {
				t.Errorf("%s: the row changed to %s", what, after)
			}
		}
	}

	id := ready()
	c := claim(t, store, id)
	if err := store.FinishContent(ctx, id, c.ContentAttempt, newTexts, ""); err != nil {
		t.Fatalf("in time: %v", err)
	}
	got := readCampaign(t, store, id)
	wantContent(t, "in time", got, db.ContentReady, newTexts, "")
	if got.Version != c.Version+1 {
		t.Errorf("version %d after the result, want %d", got.Version, c.Version+1)
	}
	unchanged("the same result again", id, c.ContentAttempt, db.ErrAttemptOver)

	id = ready()
	c = claim(t, store, id)
	exec(t, pool, fmt.Sprintf("UPDATE campaigns SET content_ends_at = now() WHERE id = %d", id))
	unchanged("after the end", id, c.ContentAttempt, db.ErrAttemptOver)

	id = ready()
	c = claim(t, store, id)
	if err := store.EndContent(ctx, id, c.ContentAttempt); err != nil {
		t.Fatal(err)
	}
	claim(t, store, id)
	unchanged("after a newer claim", id, c.ContentAttempt, db.ErrAttemptOver)
	wantContent(t, "the newer attempt", readCampaign(t, store, id), db.ContentRunning, oldTexts, "")

	id = ready()
	c = claim(t, store, id)
	approveByHand(t, pool, id)
	unchanged("after the approval", id, c.ContentAttempt, db.ErrAttemptOver, db.ErrApproved)

	if err := store.FinishContent(ctx, 999_999, 1, newTexts, ""); err == nil {
		t.Error("a result of no campaign was taken")
	}
}

// Row 24.
func TestAFailedProductionKeepsTheEarlierText(t *testing.T) {
	_, store := campaigns(t)
	id := readyCampaign(t, store, "a brief", segment.Everyone()).ID

	c := produce(t, store, id, content.Texts{}, "İlk sorun")
	wantContent(t, "without an earlier text", c, db.ContentFailed, content.Texts{}, "İlk sorun")
	if c.Version != 3 {
		t.Errorf("version %d, want 3", c.Version)
	}
	c = produce(t, store, id, oldTexts, "")
	wantContent(t, "a good production after a failed one", c, db.ContentReady, oldTexts, "")
	c = produce(t, store, id, newTexts, "İkinci sorun")
	wantContent(t, "with an earlier text", c, db.ContentFailed, oldTexts, "İkinci sorun")
	if c.Version != 7 {
		t.Errorf("version %d, want 7", c.Version)
	}
}

// Row 25.
func TestAProductionThatWasCutOffCanBeStartedAgain(t *testing.T) {
	ctx := context.Background()
	pool, store := campaigns(t)
	id := readyCampaign(t, store, "a brief", segment.Everyone()).ID
	produce(t, store, id, oldTexts, "")

	claim(t, store, id)
	exec(t, pool, "UPDATE campaigns SET content_ends_at = now()")
	wantContent(t, "past its end", readCampaign(t, store, id), db.ContentInterrupted, oldTexts, "")
	c := claim(t, store, id)

	// A stop ends the attempt at once.
	if err := store.EndContent(ctx, id, c.ContentAttempt-1); err != nil {
		t.Errorf("end an earlier attempt: %v", err)
	}
	wantContent(t, "another attempt ended", readCampaign(t, store, id), db.ContentRunning, oldTexts, "")
	if err := store.EndContent(ctx, id, c.ContentAttempt); err != nil {
		t.Fatalf("end: %v", err)
	}
	wantContent(t, "stopped", readCampaign(t, store, id), db.ContentInterrupted, oldTexts, "")
	c = claim(t, store, id)

	// An end after the result changes nothing.
	if err := store.FinishContent(ctx, id, c.ContentAttempt, newTexts, ""); err != nil {
		t.Fatal(err)
	}
	if err := store.EndContent(ctx, id, c.ContentAttempt); err != nil {
		t.Errorf("end after the result: %v", err)
	}
	wantContent(t, "ended after the result", readCampaign(t, store, id), db.ContentReady, newTexts, "")
}

// Row 26.
func TestTheChoiceOfChannelsIsStoredWithANewVersion(t *testing.T) {
	ctx := context.Background()
	pool, store := campaigns(t)
	id := readyCampaign(t, store, "a brief", segment.Everyone()).ID
	c := produce(t, store, id, oldTexts, "")

	for _, on := range []content.Channels{{SMS: true}, {Email: true}, bothChannels} {
		got, err := store.SetChannels(ctx, id, c.Version, on)
		if err != nil || got.ID != id || got.Channels != on || got.Version != c.Version+1 {
			t.Fatalf("%+v: %+v, %v; want it with version %d", on, got, err, c.Version+1)
		}
		c = readCampaign(t, store, id)
		if c.Channels != on || c.Version != got.Version {
			t.Errorf("%+v: stored %+v with version %d", on, c.Channels, c.Version)
		}
	}
	// Off and on again without a production: the old text is there.
	wantContent(t, "channels back on", c, db.ContentReady, oldTexts, "")

	refused := func(what string, version int, on content.Channels, want error) {
		t.Helper()
		before := stored(t, pool, id)
		if _, err := store.SetChannels(ctx, id, version, on); !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", what, err, want)
		}
		if stored(t, pool, id) != before {
			t.Errorf("%s: the row changed", what)
		}
	}
	refused("both off", c.Version, content.Channels{}, db.ErrNoChannel)
	refused("an old version", c.Version-1, content.Channels{SMS: true}, db.ErrOldVersion)
	refused("a version to come", c.Version+1, content.Channels{SMS: true}, db.ErrOldVersion)
	if _, err := store.SetChannels(ctx, 999_999, 1, bothChannels); !errors.Is(err, db.ErrNoCampaign) {
		t.Errorf("no campaign: %v", err)
	}

	// Off, a production, on again: no text of that channel.
	c, err := store.SetChannels(ctx, id, c.Version, content.Channels{Email: true})
	if err != nil {
		t.Fatal(err)
	}
	c = claim(t, store, id)
	refused("while the content runs", c.Version, content.Channels{SMS: true}, db.ErrContentRunning)
	email := content.Texts{Subject: newTexts.Subject, Body: newTexts.Body}
	if err := store.FinishContent(ctx, id, c.ContentAttempt, email, ""); err != nil {
		t.Fatal(err)
	}
	c, err = store.SetChannels(ctx, id, readCampaign(t, store, id).Version, bothChannels)
	if err != nil || c.Channels != bothChannels {
		t.Fatalf("on again: %+v, %v", c.Channels, err)
	}
	wantContent(t, "after a production without SMS", readCampaign(t, store, id), db.ContentReady, email, "")

	// Twenty choices with the same version: one is taken.
	wide, version := wideStore(t, pool), readCampaign(t, store, id).Version
	all := atOnce(t, pool, id, 20, func() error {
		_, err := wide.SetChannels(ctx, id, version, content.Channels{SMS: true})
		return err
	})
	if n := succeeded(t, all, db.ErrOldVersion); n != 1 {
		t.Errorf("%d of 20 choices succeeded, want 1", n)
	}
}

// changes is a valid change of each column of campaigns. A new column needs one.
var changes = map[string]string{
	"id": "DEFAULT", "brief": "brief || ' changed'", "state": "'failed', rule = NULL", "rule": `'{"version":1,"everyone":true}'`,
	"message": "'changed'", "attempt": "attempt + 1", "attempt_ends_at": "attempt_ends_at + interval '1 day'",
	"created_at": "created_at + interval '1 day'", "request_key": "gen_random_uuid()", "version": "version + 1",
	"sms_on": "NOT sms_on", "email_on": "NOT email_on", "sms_text": "'changed'", "email_subject": "'changed'",
	"email_body": "'changed'", "content_attempt": "content_attempt + 1", "content_ends_at": "now() + interval '1 day'",
	"content_problem": "'changed'", "approved_at": "NULL",
	"send_key":   "gen_random_uuid()",
	"unanswered": "NOT unanswered", "channels_stated": "NOT channels_stated",
	"turkish_stated": "NOT turkish_stated", "tone": "'neşeli'",
	"texts_typed": "NOT texts_typed",
	"segment_by":  "'another'", "content_by": "'another'",
}

// Row 27: what the app can ask for.
func TestNoChangeOfAnApprovedCampaignIsTaken(t *testing.T) {
	ctx := context.Background()
	pool, store := campaigns(t)
	id := readyCampaign(t, store, "a brief", segment.Everyone()).ID
	c := produce(t, store, id, oldTexts, "")
	approveByHand(t, pool, id)
	before := stored(t, pool, id)

	if _, err := store.ClaimContent(ctx, id, c.Version); !errors.Is(err, db.ErrApproved) {
		t.Errorf("claim: %v, want ErrApproved", err)
	}
	for _, on := range []content.Channels{{SMS: true}, {Email: true}, bothChannels} {
		if _, err := store.SetChannels(ctx, id, c.Version, on); !errors.Is(err, db.ErrApproved) {
			t.Errorf("channels %+v: %v, want ErrApproved", on, err)
		}
	}
	for attempt := range c.ContentAttempt + 2 {
		if err := store.FinishContent(ctx, id, attempt, newTexts, ""); err == nil {
			t.Errorf("a result of attempt %d was taken", attempt)
		}
		store.EndContent(ctx, id, attempt)
	}
	if _, err := store.ClaimAttempt(ctx, id); err == nil {
		t.Error("a new segment was claimed")
	}
	if err := store.FinishAttempt(ctx, id, c.Attempt, db.Outcome{State: db.Failed}); err == nil {
		t.Error("a segment result was taken")
	}
	if after := stored(t, pool, id); after != before {
		t.Errorf("the campaign changed: %s, was %s", after, before)
	}
}

// Row 27: what the owner of the tables can write.
func TestTheDatabaseRefusesAnyChangeOfAnApprovedCampaign(t *testing.T) {
	ctx := context.Background()
	pool, store := campaigns(t)
	id := readyCampaign(t, store, "a brief", segment.Everyone()).ID
	produce(t, store, id, oldTexts, "")
	// The same campaign, not approved: it shows that each change is valid.
	other := readyCampaign(t, store, "another brief", segment.Everyone()).ID
	produce(t, store, other, oldTexts, "")
	approveByHand(t, pool, id)

	rows, err := pool.Query(ctx, `SELECT column_name::text FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = 'campaigns'`)
	if err != nil {
		t.Fatal(err)
	}
	columns, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(columns)
	var named []string
	for name := range changes {
		named = append(named, name)
	}
	sort.Strings(named)
	if !reflect.DeepEqual(columns, named) {
		t.Errorf("columns %v, the test changes %v", columns, named)
	}

	before := stored(t, pool, id)
	for _, column := range columns {
		change, ok := changes[column]
		if !ok {
			continue
		}
		statement := fmt.Sprintf("UPDATE campaigns SET %s = %s WHERE id = $1", column, change)
		if column != "approved_at" {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(ctx, statement, other); err != nil {
				t.Errorf("%s: the change of a campaign that is not approved fails: %v", column, err)
			}
			tx.Rollback(ctx)
		}
		wantRefused(t, pool, column, statement, id)
	}
	wantRefused(t, pool, "delete", "DELETE FROM campaigns WHERE id = $1", id)
	var after string
	if err := pool.QueryRow(ctx, "SELECT coalesce((SELECT to_jsonb(c)::text FROM campaigns c WHERE id = $1), 'gone')",
		id).Scan(&after); err != nil || after != before {
		t.Errorf("the approved campaign changed: %s, was %s, %v", after, before, err)
	}
}

// wantRefused runs a statement that must fail, and takes it back if it did not.
func wantRefused(t *testing.T, pool *pgxpool.Pool, what, statement string, args ...any) {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, statement, args...)
	var refusal *pgconn.PgError
	if !errors.As(err, &refusal) || strings.HasPrefix(refusal.Code, "42") {
		t.Errorf("%s: %v, want the database to refuse it", what, err)
	}
}
