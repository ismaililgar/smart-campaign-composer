package db_test

import (
	"context"
	"errors"
	"maps"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"campaign-composer/internal/content"
	"campaign-composer/internal/db"
	"campaign-composer/internal/segment"
)

func preview(t *testing.T, store *db.Store, id int64, at time.Time) db.Preview {
	t.Helper()
	p, err := store.Preview(context.Background(), id, at)
	if err != nil {
		t.Fatalf("preview %d: %v", id, err)
	}
	return p
}

func setChannels(t *testing.T, store *db.Store, id int64, on content.Channels) {
	t.Helper()
	if _, err := store.SetChannels(context.Background(), id, readCampaign(t, store, id).Version, on); err != nil {
		t.Fatalf("channels of %d: %v", id, err)
	}
}

// Row 34.
func TestThePreviewCountsAndNamesTheList(t *testing.T) {
	f := newFixture(t, customer{}, customer{noSMS: true}, customer{noEmail: true},
		customer{noSMS: true, noEmail: true}, customer{city: "Van"})
	rule := allOf(t, cond(segment.City, segment.In, segment.Cities{"İzmir"}))
	id := readyCampaign(t, f.store, "a brief", rule).ID
	produce(t, f.store, id, oldTexts, "")

	lists := map[string]content.Channels{}
	for _, on := range []content.Channels{bothChannels, {SMS: true}, {Email: true}} {
		setChannels(t, f.store, id, on)
		got := preview(t, f.store, id, now)
		if want := f.count(t, rule); got.RecipientCounts != want {
			t.Errorf("%+v: counts %+v, want %+v as in /recipients", on, got.RecipientCounts, want)
		}
		if got.List == "" || preview(t, f.store, id, now).List != got.List {
			t.Errorf("%+v: the list %q is not the same when nothing changed", on, got.List)
		}
		if other, ok := lists[got.List]; ok {
			t.Errorf("%+v and %+v have the same list", on, other)
		}
		lists[got.List] = on
		if len(got.TooLong) != 0 || len(got.Repeats) != 0 {
			t.Errorf("%+v: too long %v, repeats %v; want none", on, got.TooLong, got.Repeats)
		}
	}

	setChannels(t, f.store, id, bothChannels)
	start := preview(t, f.store, id, now)
	change := func(what, sql string, differs bool) {
		t.Helper()
		before := preview(t, f.store, id, now)
		exec(t, f.pool, sql)
		after := preview(t, f.store, id, now)
		if (before.List != after.List) != differs {
			t.Errorf("%s: the list differs %v, want %v", what, before.List != after.List, differs)
		}
	}
	change("a name", "UPDATE people SET first_name = 'Ece' WHERE id = 1", false)
	change("a person outside", "UPDATE people SET sms_permission = false WHERE id = 5", false)
	change("a permission withdrawn", "UPDATE people SET sms_permission = false WHERE id = 1", true)
	change("back", "UPDATE people SET sms_permission = true WHERE id = 1", true)
	if preview(t, f.store, id, now).List != start.List {
		t.Error("the same people and channels have another list")
	}
	change("one less and another more", `UPDATE people SET sms_permission = (id = 2) WHERE id IN (1, 2)`, true)
	if got := preview(t, f.store, id, now).Selected; got != start.Selected {
		t.Errorf("numbers %+v, want %+v as before", got, start.Selected)
	}

	// A channel that is off is not part of the list.
	setChannels(t, f.store, id, content.Channels{Email: true})
	change("the permission of a channel that is off", "UPDATE people SET sms_permission = NOT sms_permission", false)
}

// Row 34: the day after midnight.
func TestThePreviewFollowsTheDay(t *testing.T) {
	var people []customer
	for days := 20; days <= 40; days++ {
		people = append(people, customer{carts: []time.Time{daysAgo(days, 12, 0, 0)}})
	}
	f := newFixture(t, people...)
	rule := allOf(t, cond(segment.CartAdded, segment.InLastDays, segment.Number(30)))
	id := readyCampaign(t, f.store, "a brief", rule).ID
	lateEvening := time.Date(2026, time.March, 15, 23, 59, 59, 0, turkey)
	before, after := preview(t, f.store, id, lateEvening), preview(t, f.store, id, lateEvening.Add(2*time.Second))
	if before.Selected.Total != after.Selected.Total+1 || before.List == after.List {
		t.Errorf("before midnight %d, after %d; lists equal %v", before.Selected.Total, after.Selected.Total,
			before.List == after.List)
	}
	if preview(t, f.store, id, now).List != before.List {
		t.Error("the list differs within one day")
	}
}

// person is a row of people with its own name and city.
type namedPerson struct {
	first, last, city string
	noSMS, noEmail    bool
}

func (f fixture) named(t *testing.T, people ...namedPerson) {
	t.Helper()
	f.only(t, make([]customer, len(people))...)
	for i, p := range people {
		_, err := f.pool.Exec(context.Background(), `UPDATE people SET first_name = $2, last_name = $3, city = $4,
			sms_permission = $5, email_permission = $6 WHERE id = $1`, i+1, p.first, p.last, p.city, !p.noSMS, !p.noEmail)
		if err != nil {
			t.Fatal(err)
		}
	}
}

// filled is the template as the person gets it.
func filled(template string, p namedPerson) string {
	return strings.NewReplacer("{{first_name}}", p.first, "{{last_name}}", p.last, "{{city}}", p.city).Replace(template)
}

// reaching pads template so that p gets it with exactly n characters.
func reaching(template string, p namedPerson, n int) string {
	return template + strings.Repeat("ş", n-utf8.RuneCountInString(filled(template, p)))
}

// Row 35.
func TestThePreviewCountsWhoGetsATooLongText(t *testing.T) {
	long := namedPerson{first: "Şehrazatgülçiçeğiİ", last: "Çağlayanoğullarındanöz", city: "Afyonkarahisar"}
	mid := namedPerson{first: "Ayşegül", last: "Yılmaz", city: "İstanbul"}
	short := namedPerson{first: "Ali", last: "Er", city: "Van"}
	huge := strings.Repeat("ğ", 50)
	outside := namedPerson{first: huge, last: huge, city: "Muş"}
	noChannel := namedPerson{first: huge, last: huge, city: "Van", noSMS: true, noEmail: true}
	f := newFixture(t)
	f.named(t, long, mid, short, outside, noChannel)
	rule := allOf(t, cond(segment.City, segment.In, segment.Cities{"Afyonkarahisar", "İstanbul", "Van"}))
	id := readyCampaign(t, f.store, "a brief", rule).ID
	const template = "{{first_name}} {{last_name}} {{city}} {{first_name}}\n"
	listed := []namedPerson{long, mid, short}
	if content.MaxSMS != 160 || content.MaxSubject != 80 || content.MaxBody != 2000 {
		t.Fatal("limits")
	}

	check := func(what string, texts content.Texts, on content.Channels, want map[string]int) {
		t.Helper()
		setChannels(t, f.store, id, on)
		produce(t, f.store, id, texts, "")
		if got := preview(t, f.store, id, now).TooLong; !maps.Equal(got, want) {
			t.Errorf("%s: too long %v, want %v", what, got, want)
		}
	}
	line := strings.ReplaceAll(template, "\n", " ")
	texts := func(to namedPerson, extra int) content.Texts {
		return content.Texts{SMS: reaching(line, to, content.MaxSMS+extra),
			Subject: reaching("{{first_name}} {{city}} ", to, content.MaxSubject+extra),
			Body:    reaching(template, to, content.MaxBody+extra)}
	}
	check("the longest at the limit", texts(long, 0), bothChannels, map[string]int{})
	check("the longest over it by one", texts(long, 1), bothChannels, map[string]int{"sms": 1, "subject": 1, "body": 1})
	check("everyone over it", texts(short, 1), bothChannels, map[string]int{"sms": 3, "subject": 3, "body": 3})
	// The numbers, worked out here.
	for _, to := range listed {
		tx := texts(to, 0)
		want := map[string]int{}
		for _, p := range listed {
			for field, v := range map[string]struct {
				template string
				limit    int
			}{"sms": {tx.SMS, 160}, "subject": {tx.Subject, 80}, "body": {tx.Body, 2000}} {
				if utf8.RuneCountInString(filled(v.template, p)) > v.limit {
					want[field]++
				}
			}
		}
		check("at the limit of "+to.first, tx, bothChannels, want)
	}

	// Without a channel nothing is said about its fields.
	setChannels(t, f.store, id, bothChannels)
	produce(t, f.store, id, texts(short, 1), "")
	setChannels(t, f.store, id, content.Channels{SMS: true})
	if got := preview(t, f.store, id, now).TooLong; !maps.Equal(got, map[string]int{"sms": 3}) {
		t.Errorf("sms only: %v", got)
	}
	setChannels(t, f.store, id, content.Channels{Email: true})
	if got := preview(t, f.store, id, now).TooLong; !maps.Equal(got, map[string]int{"subject": 3, "body": 3}) {
		t.Errorf("email only: %v", got)
	}

	// A person is counted only for the channels they permit.
	setChannels(t, f.store, id, bothChannels)
	exec(t, f.pool, "UPDATE people SET sms_permission = false WHERE id = 1")
	if got := preview(t, f.store, id, now).TooLong; !maps.Equal(got, map[string]int{"sms": 2, "subject": 3, "body": 3}) {
		t.Errorf("one without SMS: %v", got)
	}
}

// Row 36.
func TestThePreviewNamesTheApprovedRepeats(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, customer{}, customer{city: "Van"})
	izmir := allOf(t, cond(segment.City, segment.In, segment.Cities{"İzmir"}))
	van := allOf(t, cond(segment.City, segment.In, segment.Cities{"Van"}))
	ankara := allOf(t, cond(segment.City, segment.In, segment.Cities{"Ankara"}))

	const brief = "İzmir'de KIŞ indirimi gönder"
	approved := func(brief string, rule segment.Rule, day int) int64 {
		t.Helper()
		id := readyCampaign(t, f.store, brief, rule).ID
		produce(t, f.store, id, oldTexts, "")
		_, err := f.pool.Exec(ctx, "UPDATE campaigns SET approved_at = $2 WHERE id = $1",
			id, time.Date(2026, time.March, day, 10, 0, 0, 0, turkey))
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	type same struct{ brief, rule bool }
	want := map[int64]same{
		approved(brief, ankara, 1):                                {true, false},
		approved("izmir'de kış indirimi gönder", ankara, 2):       {true, false},
		approved("  İZMİR'DE   KIŞ İNDİRİMİ\n\tGÖNDER  ", van, 3): {true, false},
		approved("Başka sözler", izmir, 4):                        {false, true},
		approved(brief, izmir, 5):                                 {true, true},
	}
	approved("Başka sözler de", van, 6)
	approved("İzmir'de yaz indirimi gönder", ankara, 7)
	// Not approved.
	readyCampaign(t, f.store, brief, izmir)
	create(t, f.store, brief)

	id := readyCampaign(t, f.store, brief, izmir).ID
	got := preview(t, f.store, id, now)
	seen := map[int64]same{}
	for _, r := range got.Repeats {
		seen[r.ID] = same{r.SameBrief, r.SameRule}
		var at time.Time
		if err := f.pool.QueryRow(ctx, "SELECT approved_at FROM campaigns WHERE id = $1", r.ID).Scan(&at); err != nil ||
			!at.Equal(r.ApprovedAt) {
			t.Errorf("repeat %d approved at %v, want %v (%v)", r.ID, r.ApprovedAt, at, err)
		}
	}
	if len(got.Repeats) != len(want) || !maps.Equal(seen, want) {
		t.Errorf("repeats %v, want %v", seen, want)
	}
}

// Row 34: what cannot be previewed.
func TestThePreviewOfACampaignWithoutSegmentIsRefused(t *testing.T) {
	_, store := campaigns(t)
	if _, err := store.Preview(context.Background(), 999, now); !errors.Is(err, db.ErrNoCampaign) {
		t.Errorf("no campaign: %v", err)
	}
	c := create(t, store, "a brief")
	if _, err := store.Preview(context.Background(), c.ID, now); !errors.Is(err, db.ErrNotReady) {
		t.Errorf("preparing: %v, want ErrNotReady", err)
	}
}
