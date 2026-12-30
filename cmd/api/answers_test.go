package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/db/dbtest"
)

const ambiguous = "Son 30 günde sepetine ürün ekleyip alışveriş yapmayan İstanbul'daki kullanıcılara " +
	"%30 indirim hatırlatması gönder. Samimi ama kısa olsun."

// optionsOf waits for the only question of a campaign and returns its options.
func optionsOf(t *testing.T, base string, id int64) []string {
	t.Helper()
	reaches(t, base, id, "question")
	_, body := request(t, "GET", fmt.Sprintf("%s/api/campaigns/%d", base, id), "")
	var c struct {
		Questions struct {
			Items []struct{ Options []string }
		}
	}
	if err := json.Unmarshal([]byte(body), &c); err != nil || len(c.Questions.Items) != 1 {
		t.Fatalf("campaign %d: %s, want one question", id, body)
	}
	return c.Questions.Items[0].Options
}

func choose(t *testing.T, base string, id int64, option int) {
	t.Helper()
	status, body := request(t, "POST", fmt.Sprintf("%s/api/campaigns/%d/answers", base, id),
		fmt.Sprintf(`{"round":1,"answers":[{"option":%d}]}`, option))
	if status != 202 {
		t.Fatalf("answer %d of campaign %d: %d %s", option, id, status, body)
	}
}

// waiters is the other reading of the brief, chosen here from the events:
// İstanbul, a cart addition in the last 30 days and no order after the last one.
func waiters(t *testing.T, observer *pgxpool.Pool) []customerRow {
	t.Helper()
	latest := func(table, column string) map[int64]time.Time {
		rows, err := observer.Query(context.Background(), "SELECT person_id, "+column+" FROM "+table)
		if err != nil {
			t.Fatal(err)
		}
		found := map[int64]time.Time{}
		var id int64
		var at time.Time
		if _, err := pgx.ForEachRow(rows, []any{&id, &at}, func() error {
			if at.After(found[id]) {
				found[id] = at
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return found
	}
	since := calendar.Today(time.Now()).AddDays(-30).Start()
	carts, orders := latest("cart_additions", "added_at"), latest("orders", "ordered_at")
	return slices.DeleteFunc(customers(t, observer), func(c customerRow) bool {
		return c.city != "İstanbul" || carts[c.id].Before(since) || orders[c.id].After(carts[c.id])
	})
}

// Row 27, outcome 5: from the brief to the queue, the people are those of the
// option that was read and chosen. The name starts with TestLogin because it
// sets the password of the role of the app.
func TestLoginOfTheProcessQueuesTheReadingThatWasChosen(t *testing.T) {
	dbtest.LockAppRole(t)
	observer, getenv := environment(t)
	base, _ := running(t, func(ctx context.Context, listen func() (net.Listener, error)) error {
		return run(ctx, getenv, listen)
	})
	audiences := map[string][]customerRow{
		"Son 30 günde hiç alışveriş yapmadı":              shoppers(t, observer),
		"Sepete son eklemesinden sonra alışveriş yapmadı": waiters(t, observer),
	}
	if a, b := len(audiences["Son 30 günde hiç alışveriş yapmadı"]), len(audiences["Sepete son eklemesinden sonra alışveriş yapmadı"]); a < 100 || b <= a {
		t.Fatalf("%d and %d people chosen here", a, b)
	}
	for i := range 2 {
		// Another discount, or the second would be a repeat of the same brief.
		id := post(t, base, strings.Replace(ambiguous, "%30", fmt.Sprintf("%%%d", 30+i), 1))
		option := optionsOf(t, base, id)[i]
		people, known := audiences[option]
		if !known {
			t.Fatalf("option %q", option)
		}
		choose(t, base, id, i+1)
		c := contentOf(t, base, id, "ready")
		want := expected(people, c.Content.SMS, c.Content.Subject, c.Content.Body)
		status, answer := request(t, "POST", fmt.Sprintf("%s/api/campaigns/%d/approval", base, id),
			approvalBody(t, base, id, c.Version))
		if status != 200 {
			t.Fatalf("approve %q: %d %s", option, status, answer)
		}
		if got := queuedOf(t, observer, id); !maps.Equal(got, want) {
			t.Errorf("%q: %d messages, want %d; first differences: %s", option, len(got), len(want), differences(got, want))
		}
	}
}

// Row 9: killed after the answer was taken, before the LLM said anything.
func TestLoginOfTheProcessKilledAfterAnAnswer(t *testing.T) {
	dbtest.LockAppRole(t)
	observer, getenv := environment(t)
	start := func(ctx context.Context, listen func() (net.Listener, error)) error { return run(ctx, getenv, listen) }
	base, stop := running(t, start)
	id := post(t, base, ambiguous)
	optionsOf(t, base, id)
	stop()

	child, kill := childThrough(t, getenv)
	choose(t, child, id, 2)
	kill()

	if _, err := observer.Exec(context.Background(), "UPDATE campaigns SET attempt_ends_at = steady_now() WHERE id = $1", id); err != nil {
		t.Fatal(err) // instead of 70 s
	}
	base, _ = running(t, start)
	reaches(t, base, id, "interrupted")
	if status, body := request(t, "POST", fmt.Sprintf("%s/api/campaigns/%d/segment", base, id), ""); status != 202 {
		t.Fatalf("a new attempt: %d %s", status, body)
	}
	c := reaches(t, base, id, "ready")
	conditions, _ := json.Marshal(c.Conditions)
	if !strings.Contains(string(conditions), "sonra alışveriş yapmadı") {
		t.Errorf("conditions %s, want those of the second option", conditions)
	}
	var rounds int
	if err := observer.QueryRow(context.Background(), "SELECT count(*) FROM clarifications WHERE campaign_id = $1", id).Scan(&rounds); err != nil || rounds != 1 {
		t.Errorf("%d rounds, %v; want 1", rounds, err)
	}
}
