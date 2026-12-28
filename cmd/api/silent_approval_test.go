package main

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/mockllm"
)

// The network goes silent between the messages of an approval and its commit.
// The database never sees the connection end: its side stays open, with the
// transaction, for the whole test.

// freeWithin is how long after the silence the half-done approval may be in the
// way of others.
const freeWithin = 30 * time.Second

// until sends the request again, while it is refused or gets no answer, until it
// succeeds or done says that it has had its effect. It fails at the deadline.
func until(t *testing.T, deadline time.Time, what, method, url, body string, done func() bool) {
	t.Helper()
	var last string
	for time.Now().Before(deadline) {
		ctx, cancel := context.WithDeadline(context.Background(), deadline)
		req, err := http.NewRequestWithContext(ctx, method, url, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		response, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
		if err != nil {
			last = err.Error()
		} else {
			last = response.Status
			response.Body.Close()
		}
		cancel()
		if err == nil && response.StatusCode < 300 || done() {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("%s is still blocked %v after the silence: %s", what, freeWithin, last)
}

// The name starts with TestLogin because it sets the password of the role of the
// app.
func TestLoginOfTheProcessSilentInAnApprovalDoesNotBlockTheOthers(t *testing.T) {
	t.Parallel()
	for _, then := range []string{"approve", "produce again", "channels"} {
		t.Run(then, func(t *testing.T) {
			t.Parallel()
			dbtest.ShareAppRole(t)
			observer, direct := environment(t)
			p, getenv := muted(t, direct) // its server side stays open until the end
			silent, kill := childThrough(t, getenv)

			first, firstPeople := fresh(t, observer, 1)
			other, otherPeople := fresh(t, observer, 2)
			want := func(people []customerRow) map[string]queued {
				all := expected(people, "Merhaba {{first_name}}", "Konu {{city}}", "Metin {{last_name}}")
				if len(all) == 0 {
					t.Fatal("a campaign with nobody")
				}
				return all
			}
			firstBody, otherBody := approvalBody(t, silent, first, 1), approvalBody(t, silent, other, 1)

			fired := p.silenceAt(`(?i)^\s*commit`, false)
			posting(fmt.Sprintf("%s/api/campaigns/%d/approval", silent, first), firstBody, "")
			silenced(t, fired)
			deadline := time.Now().Add(freeWithin)
			kill()
			// The inserts have run: the transaction of the app is open.
			shows(t, observer, `SELECT count(*) = 1 FROM pg_stat_activity
				WHERE datname = current_database() AND usename = 'campaign_app' AND state = 'idle in transaction'`)

			base, _ := serving(t, direct, mockllm.New())
			campaign := fmt.Sprintf("%s/api/campaigns/%d", base, first)
			is := func(condition string) func() bool {
				return func() (is bool) {
					err := observer.QueryRow(context.Background(),
						"SELECT "+condition+" FROM campaigns WHERE id = $1", first).Scan(&is)
					if err != nil {
						t.Fatal(err)
					}
					return is
				}
			}
			never := func() bool { return false }

			switch then {
			case "approve":
				until(t, deadline, "approving another campaign", "POST",
					fmt.Sprintf("%s/api/campaigns/%d/approval", base, other), otherBody, never)
				if !allOrNothing(t, observer, other, want(otherPeople)) {
					t.Error("the other campaign is not approved")
				}
				if n := len(queuedOf(t, observer, first)); n != 0 || approvedNow(t, observer, first) {
					t.Errorf("the half-done approval left %d messages", n)
				}
				until(t, deadline, "the same approval", "POST", campaign+"/approval", firstBody, never)
				if !allOrNothing(t, observer, first, want(firstPeople)) {
					t.Error("the first campaign is not approved")
				}
			case "produce again":
				until(t, deadline, "producing again", "POST", campaign+"/content", `{"version":1}`,
					is("content_attempt > 0"))
				contentOf(t, base, first, "ready")
			case "channels":
				until(t, deadline, "turning SMS off", "PUT", campaign+"/channels",
					`{"version":1,"sms":false,"email":true}`, is("NOT sms_on"))
			}
			if then != "approve" {
				if n := len(queuedOf(t, observer, first)); n != 0 || approvedNow(t, observer, first) {
					t.Errorf("the half-done approval left %d messages", n)
				}
			}
			t.Logf("done %v after the silence", (freeWithin - time.Until(deadline)).Round(time.Millisecond))
		})
	}
}
