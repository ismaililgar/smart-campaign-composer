package provider_test

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"campaign-composer/internal/provider"
)

// Row 1.
func TestAMessageOfEachChannelIsAcceptedAndStoredAsSent(t *testing.T) {
	t.Parallel()
	pool := database(t)
	base := serving(t, pool, provider.Options{})

	odd := email("7:12:email")
	odd.Subject = "İndirim '; DROP TABLE messages; --"
	odd.Body = "satır\n\"iki\" 🎁"
	for _, m := range []provider.Message{sms("7:12:sms"), odd} {
		before := time.Now().Add(-time.Second)
		a := send(t, base, m)
		at, err := time.Parse(time.RFC3339Nano, a.At)
		if a.status != 200 || a.State != "accepted" || a.ID == 0 || err != nil || at.Before(before) {
			t.Fatalf("%s: %+v", m.Key, a)
		}
	}
	// A subject of "" is what the app stores for an SMS, and is accepted.
	if a, err := exchange("POST", base+"/messages",
		`{"key":"k3","channel":"sms","address":"+905550000003","subject":"","body":"b"}`); err != nil || a.status != 200 {
		t.Fatalf("an empty subject of an SMS: %+v %v", a, err)
	}
	want := []string{
		"7:12:email|email|a@example.com|" + odd.Subject + "|" + odd.Body,
		"7:12:sms|sms|+905550000001||Merhaba",
		"k3|sms|+905550000003||b",
	}
	if got := records(t, pool); !slices.Equal(got, want) {
		t.Errorf("stored %q, want %q", got, want)
	}
}

// Row 1.
func TestAnUnusableRequestIsRefusedAndNothingIsStored(t *testing.T) {
	t.Parallel()
	pool := database(t)
	base := serving(t, pool, provider.Options{})

	const good = `"key":"k","channel":"email","address":"a@example.com","subject":"s","body":"b"`
	cases := map[string]string{
		"not JSON":                  `key=k`,
		"nothing":                   ``,
		"a list":                    `[{` + good + `}]`,
		"two objects":               `{` + good + `}{` + good + `}`,
		"cut off":                   `{` + good,
		"an unknown field":          `{` + good + `,"priority":1}`,
		"an unknown channel":        `{"key":"k","channel":"push","address":"a","subject":"s","body":"b"}`,
		"a channel in capitals":     `{"key":"k","channel":"SMS","address":"a","body":"b"}`,
		"a subject for an SMS":      `{"key":"k","channel":"sms","address":"a","subject":"s","body":"b"}`,
		"too large":                 `{"key":"k","channel":"sms","address":"a","body":"` + strings.Repeat("a", 100_000) + `"}`,
		"a key too long":            `{"key":"` + strings.Repeat("k", 201) + `","channel":"sms","address":"a","body":"b"}`,
		"a zero byte in a key":      `{"key":"k\u0000","channel":"sms","address":"a","body":"b"}`,
		"a zero byte in an address": `{"key":"k","channel":"sms","address":"a\u0000","body":"b"}`,
		"a zero byte in a subject":  `{"key":"k","channel":"email","address":"a","subject":"\u0000","body":"b"}`,
		"a zero byte in a body":     `{"key":"k","channel":"sms","address":"a","body":"\u0000"}`,
	}
	for _, field := range []string{"key", "channel", "address", "subject", "body"} {
		values := map[string]string{"key": `"k"`, "channel": `"email"`, "address": `"a"`, "subject": `"s"`, "body": `"b"`}
		for name, value := range map[string]string{"missing": "", "empty": `""`, "null": "null", "a number": "5", "a list": `["x"]`} {
			var fields []string
			for _, f := range []string{"key", "channel", "address", "subject", "body"} {
				v := values[f]
				if f == field {
					v = value
				}
				if v != "" {
					fields = append(fields, `"`+f+`":`+v)
				}
			}
			cases[field+" "+name] = "{" + strings.Join(fields, ",") + "}"
		}
	}
	for name, body := range cases {
		a, err := exchange("POST", base+"/messages", body)
		if err != nil || a.status != 400 {
			t.Errorf("%s: %d %v, want 400", name, a.status, err)
		}
	}
	if got := records(t, pool); len(got) != 0 {
		t.Errorf("stored %q", got)
	}
}

// sendUntilJudged does what a client does with a 429: it waits and sends again.
func sendUntilJudged(base string, m provider.Message) (answer, error) {
	for deadline := time.Now().Add(15 * time.Second); ; time.Sleep(time.Second) {
		a, err := exchange("POST", base+"/messages", text(m))
		if err != nil || a.status != 429 || time.Now().After(deadline) {
			return a, err
		}
	}
}

// atOnce sends the messages at the same time.
func atOnce(t *testing.T, base string, messages []provider.Message) []answer {
	t.Helper()
	answers := make([]answer, len(messages))
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i, m := range messages {
		wg.Go(func() {
			<-start
			a, err := sendUntilJudged(base, m)
			if err != nil {
				t.Errorf("send %s: %v", m.Key, err)
			}
			answers[i] = a
		})
	}
	close(start)
	wg.Wait()
	return answers
}

// Row 2.
func TestTheSameRequestAgainGivesTheFirstResult(t *testing.T) {
	t.Parallel()
	pool := database(t)
	base := serving(t, pool, provider.Options{})

	first := send(t, base, sms("k"))
	again := send(t, base, sms("k"))
	if first.status != 200 || again != first {
		t.Errorf("first %+v, again %+v", first, again)
	}

	m := sms("at once")
	answers := atOnce(t, base, slices.Repeat([]provider.Message{m}, 200))
	for _, a := range answers {
		if a.status != 200 || a != answers[0] {
			t.Fatalf("answers %+v and %+v", answers[0], a)
		}
	}
	if got := records(t, pool); len(got) != 2 {
		t.Errorf("stored %q, want one record for each key", got)
	}
}

// Row 3.
func TestTheSameKeyWithAnotherContentIsRefused(t *testing.T) {
	t.Parallel()
	pool := database(t)
	base := serving(t, pool, provider.Options{})

	first := send(t, base, email("k"))
	for name, change := range map[string]func(*provider.Message){
		"channel": func(m *provider.Message) { m.Channel, m.Subject, m.Address = "sms", "", "+905550000001" },
		"address": func(m *provider.Message) { m.Address = "b@example.com" },
		"subject": func(m *provider.Message) { m.Subject = "Konu " },
		"body":    func(m *provider.Message) { m.Body = "merhaba" },
		// The same characters, divided differently between two fields.
		"subject and body": func(m *provider.Message) { m.Subject, m.Body = "KonuM", "erhaba" },
	} {
		m := email("k")
		change(&m)
		if a := send(t, base, m); a.status != 409 || a.State != "" {
			t.Errorf("another %s: %+v, want 409", name, a)
		}
	}
	if a := state(t, base, "k"); a.status != 200 || a.ID != first.ID || a.At != first.At {
		t.Errorf("the record became %+v, first %+v", a, first)
	}
	want := []string{"k|email|a@example.com|Konu|Merhaba"}
	if got := records(t, pool); !slices.Equal(got, want) {
		t.Errorf("stored %q", got)
	}

	// At the same time: one content wins, every other one is refused.
	var messages []provider.Message
	for i := range 100 {
		m := sms("race")
		m.Body = []string{"a", "b"}[i%2]
		messages = append(messages, m)
	}
	accepted := map[string]int{}
	for i, a := range atOnce(t, base, messages) {
		switch a.status {
		case 200:
			accepted[messages[i].Body]++
		case 409:
		default:
			t.Fatalf("got %+v", a)
		}
	}
	if len(accepted) != 1 || accepted["a"]+accepted["b"] != 50 {
		t.Errorf("accepted %v, want 50 of one content", accepted)
	}
}

// Row 4, at the level of the handler and the database: another process on the
// same database, after the database has closed every connection.
func TestTheRecordOutlivesTheProcessAndItsConnections(t *testing.T) {
	t.Parallel()
	pool := database(t)
	first := send(t, serving(t, pool, provider.Options{}), sms("k"))

	ctx := context.Background()
	if _, err := pool.Exec(ctx, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity
		WHERE datname = current_database() AND pid <> pg_backend_pid()`); err != nil {
		t.Fatal(err)
	}
	pool.Reset()
	base := serving(t, pool, provider.Options{})
	if a := send(t, base, sms("k")); a != first || a.status != 200 {
		t.Errorf("after the restart %+v, first %+v", a, first)
	}
	if a := state(t, base, "k"); a.status != 200 || a.ID != first.ID || a.At != first.At {
		t.Errorf("state after the restart %+v", a)
	}
	// What a restart of PostgreSQL keeps: a logged table.
	var logged bool
	err := pool.QueryRow(ctx, `SELECT bool_and(relpersistence = 'p') FROM pg_class
		WHERE relname IN ('messages', 'messages_pkey')`).Scan(&logged)
	if err != nil || !logged {
		t.Errorf("the records are logged: %v %v", logged, err)
	}
}

// Row 6, the states without a chosen error.
func TestTheStateOfAKeyCanBeAsked(t *testing.T) {
	t.Parallel()
	base := serving(t, database(t), provider.Options{})

	sent := send(t, base, sms("7:12/sms ?"))
	a := state(t, base, "7:12/sms ?")
	if a.status != 200 || a.State != "accepted" || a.ID != sent.ID || a.At != sent.At || a.ID == 0 {
		t.Errorf("accepted: %+v, sent %+v", a, sent)
	}
	for _, key := range []string{"unknown", "7:12", "7:12/SMS ?", "' OR true --"} {
		if a := state(t, base, key); a.status != 404 {
			t.Errorf("%q: %+v, want 404", key, a)
		}
	}
}
