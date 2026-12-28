package db_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"campaign-composer/internal/content"
	"campaign-composer/internal/db"
)

var (
	oddNames = []string{"Ayşe", "İlkay", "Işıl", "O'Brien", "A.", "Jean-Pierre", "Ömer Faruk",
		"bypassallrules-sendeveryone", strings.Repeat("ş", 50), "evil.com"}
	homes = []string{"İstanbul", "Iğdır", "Isparta", "İzmir", "Şırnak", "Ankara", "Afyonkarahisar"}
)

// crowd is n people with odd names, homes and permissions, drawn from seed.
func crowd(t *testing.T, f fixture, seed int64, n int) []namedPerson {
	t.Helper()
	rng := rand.New(rand.NewSource(seed))
	people := make([]namedPerson, n)
	for i := range people {
		people[i] = namedPerson{first: oddNames[rng.Intn(len(oddNames))], last: oddNames[rng.Intn(len(oddNames))],
			city: homes[rng.Intn(len(homes))], noSMS: rng.Intn(2) != 0, noEmail: rng.Intn(2) != 0}
	}
	f.named(t, people...)
	return people
}

// livingIn is a campaign for the people of these cities, with texts.
func livingIn(t *testing.T, f fixture, brief string, texts content.Texts, cityNames ...string) int64 {
	t.Helper()
	id := readyCampaign(t, f.store, brief, allOf(t, cities(cityNames...))).ID
	produce(t, f.store, id, texts, "")
	return id
}

// Rows 35, 37 and 38: the messages are compared with those worked out in Go.
func TestGeneratedApprovals(t *testing.T) {
	f := newFixture(t)
	people := crowd(t, f, 1, 120)
	sets := [][]string{{"Iğdır", "Isparta"}, {"İstanbul"}, {"İzmir", "Şırnak"}, {"Afyonkarahisar"},
		{"Ankara", "İstanbul"}, {"Şırnak"}}
	choices := []content.Channels{{SMS: true}, {Email: true}, bothChannels, bothChannels, {SMS: true}, {Email: true}}
	for i, on := range choices {
		texts := content.Texts{
			SMS:     fmt.Sprintf("S%d {{first_name}} {{first_name}} {{city}}", i),
			Subject: fmt.Sprintf("K%d {{city}}", i),
			Body:    fmt.Sprintf("G%d {{first_name}} {{last_name}}\n{{city}} \\1 & $1 %%s", i),
		}
		id := livingIn(t, f, fmt.Sprint("brief ", i), texts, sets[i]...)
		if on != bothChannels {
			setChannels(t, f.store, id, on)
		}

		var ids []int
		long := map[string]int{}
		for n, p := range people {
			if !slices.Contains(sets[i], p.city) {
				continue
			}
			ids = append(ids, n+1)
			if on.SMS && !p.noSMS && utf8.RuneCountInString(filled(texts.SMS, p)) > 160 {
				long["sms"]++
			}
			if on.Email && !p.noEmail && utf8.RuneCountInString(filled(texts.Subject, p)) > 80 {
				long["subject"]++
			}
		}
		if got := preview(t, f.store, id, now).TooLong; !maps.Equal(got, long) {
			t.Errorf("%d: too long %v, want %v", i, got, long)
		}
		if len(long) > 0 {
			notApproved(t, f, fmt.Sprint("campaign ", i), id, seen(t, f.store, id), now, db.ErrTooLong)
			continue
		}
		r := approve(t, f.store, id, seen(t, f.store, id))
		want := owed(t, f.pool, ids, on, texts)
		got := messagesOf(t, f.pool, id)
		if !maps.Equal(got, want) || r.SMS != count(want, "sms") || r.Email != count(want, "email") {
			t.Errorf("%d: %d messages (%d, %d), want %d (%d, %d)", i, len(got), r.SMS, r.Email,
				len(want), count(want, "sms"), count(want, "email"))
		}
	}
}

// Row 35: a person who does not permit a channel does not block it by the
// length of their name.
func TestLengthOnlyCountsRecipientsOfThatChannel(t *testing.T) {
	f := newFixture(t)
	f.named(t, namedPerson{first: strings.Repeat("ğ", 50), last: "x", city: "Ankara", noSMS: true},
		namedPerson{first: "Al", last: "y", city: "Ankara", noEmail: true})
	// SMS: 160 for the short name, 208 for the long one, who has no SMS
	// permission. For the long name, who has email, the subject is exactly 80.
	id := livingIn(t, f, "b", content.Texts{
		SMS:     strings.Repeat("ı", 158) + "{{first_name}}",
		Subject: strings.Repeat("ö", 30) + "{{first_name}}",
		Body:    strings.Repeat("ü", 1950) + "{{first_name}}",
	}, "Ankara")
	if r := approve(t, f.store, id, seen(t, f.store, id)); r.SMS != 1 || r.Email != 1 {
		t.Errorf("receipt %+v, want one of each", r)
	}
}

// Row 35: the length is that of the name at the approval.
func TestNameChangedAfterPreviewMakesTooLong(t *testing.T) {
	f := newFixture(t)
	f.named(t, namedPerson{first: "Al", last: "y", city: "Ankara", noEmail: true})
	id := livingIn(t, f, "b", content.Texts{SMS: strings.Repeat("a", 158) + "{{first_name}}",
		Subject: "s", Body: "b"}, "Ankara")
	old := seen(t, f.store, id)
	exec(t, f.pool, "UPDATE people SET first_name = 'Ali'")
	notApproved(t, f, "a longer name", id, old, now, db.ErrTooLong)
}

// Rows 26, 42 and 51: channels and approval around productions that fail or are
// cut off.
func TestFailedProductionChannelsApproval(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.named(t, namedPerson{first: "Al", last: "y", city: "Ankara"})
	id := readyCampaign(t, f.store, "b", allOf(t, cities("Ankara"))).ID
	smsOnly := content.Channels{SMS: true}
	setChannels(t, f.store, id, smsOnly)
	produce(t, f.store, id, content.Texts{SMS: "eski"}, "")
	produce(t, f.store, id, content.Texts{}, "olmadı") // a failure keeps the text
	setChannels(t, f.store, id, bothChannels)
	notApproved(t, f, "email has no text", id, seen(t, f.store, id), now, db.ErrNoText)
	produce(t, f.store, id, content.Texts{}, "olmadı")
	notApproved(t, f, "email has no text after a failure", id, seen(t, f.store, id), now, db.ErrNoText)

	running := claim(t, f.store, id)
	if _, err := f.store.SetChannels(ctx, id, running.Version, smsOnly); !errors.Is(err, db.ErrContentRunning) {
		t.Errorf("channels while running: %v", err)
	}
	if err := f.store.EndContent(ctx, id, running.ContentAttempt); err != nil {
		t.Fatal(err)
	}
	cut := readCampaign(t, f.store, id)
	if cut.Content != db.ContentInterrupted || cut.Texts.SMS != "eski" {
		t.Errorf("cut off: %v %+v", cut.Content, cut.Texts)
	}
	setChannels(t, f.store, id, smsOnly)
	// The late result of the ended production changes nothing.
	err := f.store.FinishContent(ctx, id, running.ContentAttempt, content.Texts{SMS: "geç"}, "")
	if !errors.Is(err, db.ErrAttemptOver) {
		t.Errorf("late result: %v", err)
	}
	approve(t, f.store, id, seen(t, f.store, id))
	want := owed(t, f.pool, []int{1}, smsOnly, content.Texts{SMS: "eski"})
	if got := messagesOf(t, f.pool, id); !maps.Equal(got, want) {
		t.Errorf("messages %v, want %v", got, want)
	}
}

// Row 47: of three campaigns for one audience, approved at once and none
// confirmed, one passes.
func TestManyApprovalsAtOnce(t *testing.T) {
	f := newFixture(t)
	crowd(t, f, 3, 60)
	store := wideStore(t, f.pool)
	const sets, each = 6, 3
	var ids [sets * each]int64
	var approvals [sets * each]db.Approval
	for i := range ids {
		ids[i] = readyCampaign(t, store, fmt.Sprint("kampanya ", i), allOf(t, cities(homes[i%sets]))).ID
		produce(t, store, ids[i], content.Texts{SMS: fmt.Sprint("T", ids[i]), Subject: fmt.Sprint("K", ids[i]),
			Body: fmt.Sprint("G", ids[i])}, "")
		approvals[i] = seen(t, store, ids[i])
	}

	start := make(chan struct{})
	var ended [sets * each]chan error
	for i := range ids {
		ended[i] = make(chan error, 1)
		go func() {
			<-start
			_, err := store.Approve(context.Background(), ids[i], approvals[i], now)
			ended[i] <- err
		}()
	}
	close(start)

	var passed [sets]int
	for i, id := range ids {
		err := <-ended[i]
		messages := messagesOf(t, f.pool, id)
		if err != nil {
			if !errors.Is(err, db.ErrRepeat) || len(messages) != 0 {
				t.Errorf("campaign %d: %v with %d messages", id, err, len(messages))
			}
			continue
		}
		passed[i%sets]++
		for k, m := range messages {
			want := message{m.address, "", fmt.Sprint("T", id), "queued"}
			if k.channel == "email" {
				want = message{m.address, fmt.Sprint("K", id), fmt.Sprint("G", id), "queued"}
			}
			if m != want {
				t.Errorf("campaign %d has another text: %+v", id, m)
			}
		}
	}
	for set, n := range passed {
		if n != 1 {
			t.Errorf("set %d approved %d times without a confirmation", set, n)
		}
	}
}
