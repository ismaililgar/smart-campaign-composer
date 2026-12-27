package db_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/content"
	"campaign-composer/internal/db"
	"campaign-composer/internal/segment"
)

type messageKey struct {
	person  int
	channel string
}

type message struct{ address, subject, body, state string }

// messagesOf reads the messages of a campaign and fails on two for one person
// on one channel.
func messagesOf(t *testing.T, pool *pgxpool.Pool, id int64) map[messageKey]message {
	t.Helper()
	all := map[messageKey]message{}
	var k messageKey
	var m message
	forEachRow(t, pool, fmt.Sprintf(`SELECT person_id::int, channel, address, subject, body, state
		FROM messages WHERE campaign_id = %d`, id),
		[]any{&k.person, &k.channel, &m.address, &m.subject, &m.body, &m.state},
		func() {
			if _, twice := all[k]; twice {
				t.Errorf("two messages for %+v", k)
			}
			all[k] = m
		})
	return all
}

// owed is the message of each person of ids for each channel they permit and on
// has, worked out from the table of the people.
func owed(t *testing.T, pool *pgxpool.Pool, ids []int, on content.Channels, texts content.Texts) map[messageKey]message {
	t.Helper()
	all := map[messageKey]message{}
	var id int
	var p namedPerson
	var phone, email string
	var sms, mail bool
	forEachRow(t, pool, `SELECT id::int, first_name, last_name, city, phone, email, sms_permission, email_permission
		FROM people`, []any{&id, &p.first, &p.last, &p.city, &phone, &email, &sms, &mail},
		func() {
			if !slices.Contains(ids, id) {
				return
			}
			if on.SMS && sms {
				all[messageKey{id, "sms"}] = message{phone, "", filled(texts.SMS, p), "queued"}
			}
			if on.Email && mail {
				all[messageKey{id, "email"}] = message{email, filled(texts.Subject, p), filled(texts.Body, p), "queued"}
			}
		})
	return all
}

func count(messages map[messageKey]message, channel string) (n int) {
	for k := range messages {
		if k.channel == channel {
			n++
		}
	}
	return n
}

// seen is the approval of what the preview shows now.
func seen(t *testing.T, store *db.Store, id int64) db.Approval {
	t.Helper()
	p := preview(t, store, id, now)
	a := db.Approval{Version: readCampaign(t, store, id).Version, List: p.List}
	for _, r := range p.Repeats {
		a.Repeats = append(a.Repeats, r.ID)
	}
	return a
}

func approve(t *testing.T, store *db.Store, id int64, a db.Approval) db.Receipt {
	t.Helper()
	r, err := store.Approve(context.Background(), id, a, now)
	if err != nil {
		t.Fatalf("approve %d: %v", id, err)
	}
	return r
}

// notApproved fails unless the approval is refused with want and nothing is
// written.
func notApproved(t *testing.T, f fixture, what string, id int64, a db.Approval, at time.Time, want error) {
	t.Helper()
	before := stored(t, f.pool, id)
	r, err := f.store.Approve(context.Background(), id, a, at)
	if !errors.Is(err, want) || r != (db.Receipt{}) {
		t.Errorf("%s: %+v, %v; want %v", what, r, err, want)
	}
	if n := len(messagesOf(t, f.pool, id)); n != 0 {
		t.Errorf("%s: %d messages", what, n)
	}
	if stored(t, f.pool, id) != before {
		t.Errorf("%s: the campaign changed", what)
	}
}

var personalTexts = content.Texts{
	SMS:     "Merhaba {{first_name}} {{last_name}}, {{city}} {{first_name}}",
	Subject: "{{first_name}} için",
	Body:    "Sayın {{first_name}} {{last_name}},\n{{city}} mağazamız açık.",
}

var fourPermissions = []namedPerson{
	{first: "Ayşe", last: "Yılmaz", city: "İzmir"},
	{first: "Çağrı", last: "O'Neil", city: "Van", noEmail: true},
	{first: "İpek", last: "Er", city: "İstanbul", noSMS: true},
	{first: "Ali", last: "Kaya", city: "Muş", noSMS: true, noEmail: true},
}

// Row 38.
func TestOnlyPermittedAndChosenChannelsGetAMessage(t *testing.T) {
	f := newFixture(t)
	f.named(t, fourPermissions...)
	for i, on := range []content.Channels{bothChannels, {SMS: true}, {Email: true}} {
		id := readyCampaign(t, f.store, fmt.Sprintf("brief %d", i), segment.Everyone()).ID
		setChannels(t, f.store, id, on)
		texts := content.Texts{}
		if on.SMS {
			texts.SMS = personalTexts.SMS
		}
		if on.Email {
			texts.Subject, texts.Body = personalTexts.Subject, personalTexts.Body
		}
		produce(t, f.store, id, texts, "")
		r := approve(t, f.store, id, seen(t, f.store, id))
		want := owed(t, f.pool, []int{1, 2, 3, 4}, on, texts)
		if got := messagesOf(t, f.pool, id); !maps.Equal(got, want) {
			t.Errorf("%+v: messages %v, want %v", on, got, want)
		}
		if r.SMS != count(want, "sms") || r.Email != count(want, "email") || r.ApprovedAt.IsZero() {
			t.Errorf("%+v: receipt %+v", on, r)
		}
		c := readCampaign(t, f.store, id)
		if c.Receipt == nil || c.Receipt.SMS != r.SMS || c.Receipt.Email != r.Email || !c.Receipt.ApprovedAt.Equal(r.ApprovedAt) {
			t.Errorf("%+v: the campaign holds %+v, want %+v", on, c.Receipt, r)
		}
	}
}

// approvable is a campaign for İzmir with three people and one outside, ready
// to be approved.
func approvable(t *testing.T, brief string) (fixture, int64) {
	t.Helper()
	f := newFixture(t, customer{}, customer{noSMS: true}, customer{noEmail: true}, customer{city: "Van"})
	return f, izmirCampaign(t, f, brief)
}

func izmirCampaign(t *testing.T, f fixture, brief string) int64 {
	t.Helper()
	rule := allOf(t, cond(segment.City, segment.In, segment.Cities{"İzmir"}))
	id := readyCampaign(t, f.store, brief, rule).ID
	produce(t, f.store, id, personalTexts, "")
	return id
}

func sameReceipt(a, b db.Receipt) bool {
	return a.SMS == b.SMS && a.Email == b.Email && a.ApprovedAt.Equal(b.ApprovedAt)
}

// Row 39.
func TestTheSameApprovalAgainGivesTheFirstReceipt(t *testing.T) {
	ctx := context.Background()
	f, id := approvable(t, "a brief")
	a := seen(t, f.store, id)
	first := approve(t, f.store, id, a)
	want := owed(t, f.pool, []int{1, 2, 3}, bothChannels, personalTexts)

	again := func(what string) {
		t.Helper()
		r, err := f.store.Approve(ctx, id, a, now.Add(48*time.Hour))
		if err != nil || !sameReceipt(r, first) {
			t.Errorf("%s: %+v, %v; want %+v", what, r, err, first)
		}
		if got := messagesOf(t, f.pool, id); !maps.Equal(got, want) {
			t.Errorf("%s: messages %v, want %v", what, got, want)
		}
	}
	again("as after a lost answer")
	exec(t, f.pool, "UPDATE people SET sms_permission = true, email_permission = true")
	other := izmirCampaign(t, f, "a brief")
	approve(t, f.store, other, seen(t, f.store, other))
	again("after people and campaigns have changed")

	b := a
	b.Version++
	if _, err := f.store.Approve(ctx, id, b, now); !errors.Is(err, db.ErrApproved) {
		t.Errorf("another version: %v, want ErrApproved", err)
	}
}

// Row 39.
func TestTheSameApprovalManyTimesAtOnceQueuesOneSet(t *testing.T) {
	ctx := context.Background()
	f, id := approvable(t, "a brief")
	a := seen(t, f.store, id)
	wide := wideStore(t, f.pool)
	receipts := make(chan db.Receipt, 20)
	all := atOnce(t, f.pool, id, 20, func() error {
		r, err := wide.Approve(ctx, id, a, now)
		receipts <- r
		return err
	})
	if n := succeeded(t, all); n != 20 {
		t.Fatalf("%d of 20 approvals succeeded", n)
	}
	first := <-receipts
	for range 19 {
		if r := <-receipts; !sameReceipt(r, first) {
			t.Errorf("receipts %+v and %+v", first, r)
		}
	}
	want := owed(t, f.pool, []int{1, 2, 3}, bothChannels, personalTexts)
	if got := messagesOf(t, f.pool, id); !maps.Equal(got, want) || first.SMS != 2 || first.Email != 2 {
		t.Errorf("receipt %+v, messages %v, want %v", first, got, want)
	}
}

// Row 41.
func TestAnApprovalOfAnOldVersionIsRefused(t *testing.T) {
	f, id := approvable(t, "a brief")
	old := seen(t, f.store, id)
	produce(t, f.store, id, personalTexts, "")
	notApproved(t, f, "after new content", id, old, now, db.ErrOldVersion)

	old = seen(t, f.store, id)
	produce(t, f.store, id, content.Texts{}, "bir sorun")
	notApproved(t, f, "after a failed production", id, old, now, db.ErrOldVersion)

	// Another tab turns a channel off, or off and on again.
	old = seen(t, f.store, id)
	setChannels(t, f.store, id, content.Channels{SMS: true})
	notApproved(t, f, "after a channel change", id, old, now, db.ErrOldVersion)
	setChannels(t, f.store, id, bothChannels)
	notApproved(t, f, "after a change and back", id, old, now, db.ErrOldVersion)

	a := seen(t, f.store, id)
	a.Version++
	notApproved(t, f, "a version to come", id, a, now, db.ErrOldVersion)
}

// Row 42.
func TestWhatIsNotFinishedCannotBeApproved(t *testing.T) {
	f, id := approvable(t, "a brief")
	list := preview(t, f.store, id, now).List
	current := func(id int64) db.Approval {
		return db.Approval{Version: readCampaign(t, f.store, id).Version, List: list}
	}

	claim(t, f.store, id)
	notApproved(t, f, "while the content runs, with an earlier text", id, current(id), now, db.ErrContentRunning)

	for name, setUp := range map[string]func(int64){
		"never produced":     func(int64) {},
		"failed":             func(id int64) { produce(t, f.store, id, content.Texts{}, "bir sorun") },
		"no SMS":             func(id int64) { produce(t, f.store, id, content.Texts{Subject: "a", Body: "b"}, "") },
		"no subject or body": func(id int64) { produce(t, f.store, id, content.Texts{SMS: "a"}, "") },
	} {
		id := readyCampaign(t, f.store, "no text: "+name, allOf(t, cond(segment.City, segment.In, segment.Cities{"İzmir"}))).ID
		setUp(id)
		notApproved(t, f, name, id, current(id), now, db.ErrNoText)
	}

	for _, state := range []db.State{db.Preparing, db.Question, db.Unsupported, db.NotRecognized, db.Failed} {
		c := create(t, f.store, "no segment")
		if state != db.Preparing {
			err := f.store.FinishAttempt(context.Background(), c.ID, c.Attempt, db.Outcome{State: state})
			if err != nil {
				t.Fatal(err)
			}
		}
		notApproved(t, f, string(state), c.ID, db.Approval{Version: 1, List: list}, now, db.ErrNotReady)
	}
	if _, err := f.store.Approve(context.Background(), 999_999, current(id), now); !errors.Is(err, db.ErrNoCampaign) {
		t.Errorf("no campaign: %v", err)
	}
}

// Row 43.
func TestOneRecipientOverALimitStopsTheApproval(t *testing.T) {
	long := namedPerson{first: "Şehrazatgülçiçeğiİ", last: "Er", city: "Van"}
	short := namedPerson{first: "Ali", last: "Er", city: "Van"}
	f := newFixture(t)
	f.named(t, short, long, short)
	id := readyCampaign(t, f.store, "a brief", segment.Everyone()).ID
	const template = "{{first_name}} "
	texts := func(sms, subject, body int) content.Texts {
		return content.Texts{SMS: reaching(template, long, content.MaxSMS+sms),
			Subject: reaching(template, long, content.MaxSubject+subject),
			Body:    reaching(template, long, content.MaxBody+body)}
	}
	for name, over := range map[string]content.Texts{
		"sms": texts(1, 0, 0), "subject": texts(0, 1, 0), "body": texts(0, 0, 1),
	} {
		produce(t, f.store, id, over, "")
		notApproved(t, f, name, id, seen(t, f.store, id), now, db.ErrTooLong)
	}
	produce(t, f.store, id, texts(0, 0, 0), "")
	approve(t, f.store, id, seen(t, f.store, id))
	want := owed(t, f.pool, []int{1, 2, 3}, bothChannels, texts(0, 0, 0))
	if got := messagesOf(t, f.pool, id); !maps.Equal(got, want) {
		t.Errorf("at the limits: %v, want %v", got, want)
	}
}

// Row 44.
func TestAnEmptyRecipientListCannotBeApproved(t *testing.T) {
	f := newFixture(t, customer{noSMS: true}, customer{noSMS: true, noEmail: true})
	nobody := readyCampaign(t, f.store, "nobody", allOf(t, cond(segment.City, segment.In, segment.Cities{"Van"}))).ID
	produce(t, f.store, nobody, personalTexts, "")
	notApproved(t, f, "nobody matches", nobody, seen(t, f.store, nobody), now, db.ErrNobody)

	id := readyCampaign(t, f.store, "email only", segment.Everyone()).ID
	produce(t, f.store, id, personalTexts, "")
	setChannels(t, f.store, id, content.Channels{SMS: true})
	notApproved(t, f, "nobody permits the channel that is on", id, seen(t, f.store, id), now, db.ErrNobody)

	setChannels(t, f.store, id, bothChannels)
	if r := approve(t, f.store, id, seen(t, f.store, id)); r.SMS != 0 || r.Email != 1 {
		t.Errorf("receipt %+v, want 0 SMS and 1 email", r)
	}
}

// Row 45.
func TestAChangedListIsNotApproved(t *testing.T) {
	for name, change := range map[string]string{
		"fewer":                        "UPDATE people SET sms_permission = false WHERE id = 1",
		"more":                         "UPDATE people SET city = 'İzmir' WHERE id = 4",
		"the same numbers, others":     "UPDATE people SET city = CASE id WHEN 1 THEN 'Van' ELSE 'İzmir' END WHERE id IN (1, 4)",
		"the same people, other pairs": "UPDATE people SET sms_permission = (id = 2), email_permission = true WHERE id IN (1, 2)",
	} {
		t.Run(name, func(t *testing.T) {
			f, id := approvable(t, "a brief")
			old := seen(t, f.store, id)
			exec(t, f.pool, change)
			notApproved(t, f, name, id, old, now, db.ErrListChanged)
			approve(t, f.store, id, seen(t, f.store, id))
		})
	}

	t.Run("a list that was never shown", func(t *testing.T) {
		f, id := approvable(t, "a brief")
		for _, list := range []string{"", "x", "d41d8cd98f00b204e9800998ecf8427e"} {
			a := seen(t, f.store, id)
			a.List = list
			notApproved(t, f, list, id, a, now, db.ErrListChanged)
		}
	})

	t.Run("after midnight", func(t *testing.T) {
		f := newFixture(t, customer{carts: []time.Time{daysAgo(29, 1, 0, 0)}},
			customer{carts: []time.Time{daysAgo(30, 1, 0, 0)}})
		rule := allOf(t, cond(segment.CartAdded, segment.InLastDays, segment.Number(30)))
		id := readyCampaign(t, f.store, "a brief", rule).ID
		produce(t, f.store, id, personalTexts, "")
		old := seen(t, f.store, id)
		tomorrow := now.Add(24 * time.Hour)
		notApproved(t, f, "the next day", id, old, tomorrow, db.ErrListChanged)
		fresh := old
		fresh.List = preview(t, f.store, id, tomorrow).List
		r, err := f.store.Approve(context.Background(), id, fresh, tomorrow)
		if err != nil || r.SMS != 1 || r.Email != 1 {
			t.Errorf("with the new list: %+v, %v", r, err)
		}
		want := owed(t, f.pool, []int{1}, bothChannels, personalTexts)
		if got := messagesOf(t, f.pool, id); !maps.Equal(got, want) {
			t.Errorf("messages %v, want %v", got, want)
		}
	})
}

// Row 46.
func TestARepeatNeedsToBeConfirmed(t *testing.T) {
	f, first := approvable(t, "Kış indirimi")
	approve(t, f.store, first, seen(t, f.store, first))

	second := izmirCampaign(t, f, "  KIŞ   İNDİRİMİ ")
	a := seen(t, f.store, second)
	if !slices.Equal(a.Repeats, []int64{first}) {
		t.Fatalf("repeats %v, want %d", a.Repeats, first)
	}
	without := a
	without.Repeats = nil
	notApproved(t, f, "not confirmed", second, without, now, db.ErrRepeat)
	without.Repeats = []int64{first + 1000}
	notApproved(t, f, "another one confirmed", second, without, now, db.ErrRepeat)

	third := izmirCampaign(t, f, "Başka sözler") // the same rule only
	approve(t, f.store, third, seen(t, f.store, third))
	notApproved(t, f, "one approved after the confirmation", second, a, now, db.ErrRepeat)

	a = seen(t, f.store, second)
	if len(a.Repeats) != 2 {
		t.Fatalf("repeats %v, want two", a.Repeats)
	}
	slices.Reverse(a.Repeats) // the order of the names does not matter
	approve(t, f.store, second, a)
	want := owed(t, f.pool, []int{1, 2, 3}, bothChannels, personalTexts)
	if got := messagesOf(t, f.pool, second); !maps.Equal(got, want) {
		t.Errorf("messages %v, want %v", got, want)
	}
}

// Row 46: approvals at the same time see each other.
func TestOfRepeatsApprovedAtTheSameTimeOneIsApproved(t *testing.T) {
	ctx := context.Background()
	for name, brief := range map[string]func(int) string{
		"the same brief": func(int) string { return "a brief" },
		"the same rule":  func(i int) string { return "brief " + strings.Repeat("a", i+1) },
	} {
		for _, n := range []int{2, 8} {
			t.Run(fmt.Sprintf("%s, %d", name, n), func(t *testing.T) {
				f := newFixture(t, customer{})
				var ids []int64
				var approvals []db.Approval
				for i := range n {
					id := readyCampaign(t, f.store, brief(i), segment.Everyone()).ID
					produce(t, f.store, id, personalTexts, "")
					ids = append(ids, id)
					approvals = append(approvals, seen(t, f.store, id))
				}
				wide := wideStore(t, f.pool)
				// No message can be written until every approval is under way.
				tx, err := f.pool.Begin(ctx)
				if err != nil {
					t.Fatal(err)
				}
				defer tx.Rollback(ctx)
				if _, err := tx.Exec(ctx, "LOCK TABLE messages IN SHARE MODE"); err != nil {
					t.Fatal(err)
				}
				ended := make(chan error, n)
				for i := range n {
					go func() {
						_, err := wide.Approve(ctx, ids[i], approvals[i], now)
						ended <- err
					}()
				}
				waitForLocks(t, f.pool, n)
				if err := tx.Commit(ctx); err != nil {
					t.Fatal(err)
				}
				var all []error
				for range n {
					all = append(all, <-ended)
				}
				if got := succeeded(t, all, db.ErrRepeat); got != 1 {
					t.Errorf("%d of %d approved, want 1", got, n)
				}
				if got := queryInt(t, f.pool, "SELECT count(*) FROM messages"); got != 2 {
					t.Errorf("%d messages, want 2: one person, two channels", got)
				}
			})
		}
	}
}

// Row 47.
func TestTheDatabaseRefusesASecondOrATooLongMessage(t *testing.T) {
	f := newFixture(t, customer{}, customer{}, customer{})
	id := readyCampaign(t, f.store, "a brief", segment.Everyone()).ID
	other := readyCampaign(t, f.store, "another brief", segment.Everyone()).ID
	add := func(campaign int64, person int, channel, address, subject, body string) error {
		_, err := f.pool.Exec(context.Background(), `INSERT INTO messages
			(campaign_id, person_id, channel, address, subject, body) VALUES ($1, $2, $3, $4, $5, $6)`,
			campaign, person, channel, address, subject, body)
		return err
	}
	long := func(n int) string { return strings.Repeat("ş", n) }
	for i, c := range []struct {
		campaign               int64
		person                 int
		channel                string
		address, subject, body string
		code                   string // empty: taken
	}{
		{id, 1, "sms", "+9000", "", long(160), ""},
		{id, 1, "email", "a@x.example", long(80), long(2000), ""},
		{id, 2, "sms", "+9000", "", "a", ""},
		{other, 1, "sms", "+9000", "", "a", ""},
		{id, 1, "sms", "+9001", "", "another text", "23505"},
		{id, 1, "email", "b@x.example", "s", "another text", "23505"},
		{id, 3, "sms", "+9000", "", long(161), "23514"},
		{id, 3, "email", "a@x.example", long(81), "a", "23514"},
		{id, 3, "email", "a@x.example", "s", long(2001), "23514"},
		{id, 3, "sms", "+9000", "", "", "23514"},
		{id, 3, "sms", "", "", "a", "23514"},
		{id, 3, "email", "a@x.example", "", "a", "23514"},
		{id, 3, "email", "a@x.example", "s", "", "23514"},
		{id, 3, "push", "a@x.example", "s", "a", "23514"},
	} {
		err := add(c.campaign, c.person, c.channel, c.address, c.subject, c.body)
		var refused *pgconn.PgError
		switch {
		case c.code == "" && err != nil:
			t.Errorf("row %d: %v, want it taken", i, err)
		case c.code != "" && (!errors.As(err, &refused) || refused.Code != c.code):
			t.Errorf("row %d: %v, want the error %s", i, err, c.code)
		}
	}
}

// Row 48.
func TestAMessageKeepsWhatWasApproved(t *testing.T) {
	f, id := approvable(t, "a brief")
	approve(t, f.store, id, seen(t, f.store, id))
	want := owed(t, f.pool, []int{1, 2, 3}, bothChannels, personalTexts)
	exec(t, f.pool, `UPDATE people SET first_name = 'Ece', last_name = 'Kaya', city = 'Van',
		phone = '+1' || id, email = 'new' || id || '@x.example', sms_permission = false, email_permission = false`)
	if got := messagesOf(t, f.pool, id); !maps.Equal(got, want) || len(got) != 4 {
		t.Errorf("messages %v, want %v", got, want)
	}
}

// Row 49.
func TestTheAppAddsAndReadsMessagesAndNothingElse(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, customer{})
	id := readyCampaign(t, f.store, "a brief", segment.Everyone()).ID
	app := asApp(t, f.pool)
	if _, err := app.Exec(ctx, `INSERT INTO messages (campaign_id, person_id, channel, address, subject, body)
		VALUES ($1, 1, 'sms', '+9000', '', 'a')`, id); err != nil {
		t.Errorf("add: %v", err)
	}
	var n int
	if err := app.QueryRow(ctx, "SELECT count(*) FROM messages").Scan(&n); err != nil || n != 1 {
		t.Errorf("read: %d, %v", n, err)
	}
	for _, statement := range []string{
		"UPDATE messages SET body = 'b'", "UPDATE messages SET state = 'sent'", "UPDATE messages SET address = '+1'",
		"DELETE FROM messages", "TRUNCATE messages",
	} {
		_, err := app.Exec(ctx, statement)
		var refused *pgconn.PgError
		if !errors.As(err, &refused) || refused.Code != "42501" {
			t.Errorf("%s: %v, want it refused", statement, err)
		}
	}
}
