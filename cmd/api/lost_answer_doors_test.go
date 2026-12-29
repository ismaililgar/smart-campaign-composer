package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/mockllm"
)

// becomes waits until query, with the id of a campaign, is true.
func becomes(t *testing.T, observer *pgxpool.Pool, query string, id int64) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		var yes bool
		if err := observer.QueryRow(context.Background(), query, id).Scan(&yes); err != nil {
			t.Fatal(err)
		}
		if yes {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("campaign %d: not true: %s", id, query)
		}
	}
}

// Row B16: an approval, the channels and typed texts are stored, and the page
// must not say that they are not.
func TestLoginOfTheProcessThatLosesTheAnswerToAChange(t *testing.T) {
	t.Parallel()
	idAndVersion := func(id int64) string {
		param := binary.BigEndian.AppendUint64([]byte{0, 0, 0, 8}, uint64(id))
		return string(binary.BigEndian.AppendUint32(append(param, 0, 0, 0, 4), 1))
	}
	for door, c := range map[string]struct {
		method, path string
		body         func(t *testing.T, base string, id int64) string
		marker       func(id int64) string
		stored       string
		message      string
	}{
		"approval": {"POST", "approval", func(t *testing.T, base string, id int64) string { return approvalBody(t, base, id, 1) },
			func(int64) string { return "commit" }, "SELECT approved_at IS NOT NULL FROM campaigns WHERE id = $1",
			"Kampanyanın onaylanıp onaylanmadığı bilinmiyor; kampanyanın durumuna bakın."},
		"channels": {"PUT", "channels", func(*testing.T, string, int64) string { return `{"version":1,"sms":true,"email":false}` },
			idAndVersion, "SELECT NOT email_on FROM campaigns WHERE id = $1",
			"Kanalların kaydedilip kaydedilmediği bilinmiyor; kampanyanın durumuna bakın."},
		"texts": {"PUT", "texts", func(*testing.T, string, int64) string {
			return `{"version":1,"sms":"ellemetin","subject":"ellekonu","body":"ellegovde"}`
		}, func(int64) string { return "ellemetin" }, "SELECT sms_text = 'ellemetin' FROM campaigns WHERE id = $1",
			"Metinlerin kaydedilip kaydedilmediği bilinmiyor; kampanyanın durumuna bakın."},
	} {
		for name, cut := range answers {
			t.Run(door+", "+name, func(t *testing.T) {
				t.Parallel()
				dbtest.ShareAppRole(t)
				observer, direct := environment(t)
				p, getenv := proxied(t, direct)
				base, _ := serving(t, getenv, mockllm.New())
				id, _ := fresh(t, observer, 0)
				body := c.body(t, base, id)

				caught := p.catch(c.marker(id), true)
				done := sending(c.method, fmt.Sprintf("%s/api/campaigns/%d/%s", base, id, c.path), body)
				h := wait(t, caught)
				becomes(t, observer, c.stored, id)
				lose(t, h, cut, done, c.message)
			})
		}
	}
}

// The stop is stored after its connection is gone: when that is cut, it waits for
// another stop of the campaign, which is then taken back.
func TestLoginOfTheProcessThatLosesTheAnswerToAStop(t *testing.T) {
	t.Parallel()
	dbtest.ShareAppRole(t)
	ctx := context.Background()
	observer, direct := environment(t)
	p, getenv := proxied(t, direct)
	base, _ := serving(t, getenv, mockllm.New())
	id, _ := fresh(t, observer, 0)
	approve := <-posting(fmt.Sprintf("%s/api/campaigns/%d/approval", base, id), approvalBody(t, base, id, 1), "")
	if approve.status != 200 {
		t.Fatalf("approve: %d %s", approve.status, approve.body)
	}

	tx, err := observer.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "INSERT INTO campaign_stops (campaign_id) VALUES ($1)", id); err != nil {
		t.Fatal(err)
	}
	done := posting(fmt.Sprintf("%s/api/campaigns/%d/stop", base, id), "", "")
	becomes(t, observer, `SELECT EXISTS (SELECT FROM pg_stat_activity WHERE datname = current_database()
		AND wait_event_type = 'Lock' AND query LIKE 'INSERT INTO campaign_stops%') AND $1::bigint > 0`, id)
	p.setDown(true) // also for the request to cancel, which pgx sends on a connection of its own
	got := <-done
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	becomes(t, observer, "SELECT EXISTS (SELECT FROM campaign_stops WHERE campaign_id = $1)", id)
	const want = `{"error":"Gönderimin durup durmadığı bilinmiyor; kampanyanın durumuna bakın."}`
	if got.status != 500 || got.body != want {
		t.Errorf("got %d %s, want 500 %s", got.status, got.body, want)
	}
}

// sending is posting with another method.
func sending(method, url, body string) <-chan reply {
	if method == "POST" {
		return posting(url, body, "")
	}
	done := make(chan reply, 1)
	go func() {
		start := time.Now()
		req, err := http.NewRequest(method, url, strings.NewReader(body))
		if err != nil {
			done <- reply{body: err.Error()}
			return
		}
		response, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
		if err != nil {
			done <- reply{body: err.Error()}
			return
		}
		defer response.Body.Close()
		read, _ := io.ReadAll(response.Body)
		done <- reply{response.StatusCode, strings.TrimSpace(string(read)), time.Since(start)}
	}()
	return done
}
