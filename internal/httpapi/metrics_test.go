package httpapi_test

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
	"campaign-composer/internal/httpapi"
)

// metrics asks a process of its own, that has seen nothing yet.
func (s site) metrics(t *testing.T) *httptest.ResponseRecorder {
	t.Helper()
	config := s.owner.Config()
	config.ConnConfig.RuntimeParams["role"] = "campaign_app"
	app, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	store := db.NewStore(app)
	rec := httptest.NewRecorder()
	httpapi.New(store, static, httpapi.Metrics(store)).ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	return rec
}

// samples are the lines of the metrics but for the comments, sorted.
func samples(t *testing.T, rec *httptest.ResponseRecorder) []string {
	t.Helper()
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/plain; version=0.0.4") {
		t.Fatalf("/metrics = %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	var lines []string
	for line := range strings.Lines(rec.Body.String()) {
		if !strings.HasPrefix(line, "#") {
			lines = append(lines, strings.TrimSuffix(line, "\n"))
		}
	}
	slices.Sort(lines)
	return lines
}

type totals struct {
	queued, sending, sent, failed, skipped, uncertain, cancelled int
	queue, retries, limited                                      int
}

func linesOf(sms, email totals) []string {
	var lines []string
	for channel, n := range map[string]totals{"sms": sms, "email": email} {
		for state, count := range map[string]int{"queued": n.queued, "sending": n.sending, "sent": n.sent,
			"failed": n.failed, "skipped": n.skipped, "uncertain": n.uncertain, "cancelled": n.cancelled} {
			lines = append(lines, fmt.Sprintf(`campaign_messages{channel=%q,state=%q} %d`, channel, state, count))
		}
		lines = append(lines,
			fmt.Sprintf(`campaign_queue_length{channel=%q} %d`, channel, n.queue),
			fmt.Sprintf(`campaign_send_retries_total{channel=%q} %d`, channel, n.retries),
			fmt.Sprintf(`campaign_rate_limited_total{channel=%q} %d`, channel, n.limited))
	}
	slices.Sort(lines)
	return lines
}

func sameLines(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("metrics:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Row 9: nothing sent yet, so every number is there and 0.
func TestTheMetricsOfAnEmptyDatabase(t *testing.T) {
	sameLines(t, samples(t, newSite(t, httpapi.LLM{}).metrics(t)), linesOf(totals{}, totals{}))
}

// Rows 9 and 10: the lines are all there is, so the labels are the channel and
// the state only.
func TestTheMetricsCountEveryMessageRetryAndLimit(t *testing.T) {
	s := newSite(t, httpapi.LLM{})
	// The history of each SMS: the outcomes of its attempts, "" for one without a
	// result, and its state. The last attempt is the current one.
	histories := []struct {
		state    string
		outcomes []string
	}{
		{"sent", []string{"accepted"}},
		{"sent", []string{"unavailable", "accepted"}},                  // one retry
		{"sent", []string{"rate_limited", "rate_limited", "accepted"}}, // two
		{"sent", []string{"not_sent", "accepted"}},                     // the first was never sent
		{"sent", []string{"unknown", "no_answer", "found"}},            // asked about, not sent again
		{"sent", []string{"", "accepted"}},                             // its first worker died: one
		{"sending", []string{""}},                                      // on its way
		{"sending", []string{"unavailable", ""}},                       // uncertain: the 503 may have arrived
		{"failed", []string{"unknown", "refused"}},                     // one
		{"failed", []string{"refused"}},
		{"uncertain", []string{"unknown", "no_record", "unknown", "no_answer"}}, // one
		{"skipped", []string{"no_permission"}},
		{"cancelled", nil},
		{"queued", nil},
		{"queued", nil},
	}
	for i := range histories {
		s.exec(t, `INSERT INTO people VALUES ($1, 'Ada', 'Gizli', 'Van', $2, $3, true, true, '2025-01-01')`,
			i+1, fmt.Sprintf("gizli%d@x.example", i), fmt.Sprintf("+9000000000%02d", i))
	}
	s.exec(t, "INSERT INTO campaigns (brief) VALUES ('gizli brief'), ('b')")
	for i, h := range histories {
		s.exec(t, `INSERT INTO messages (id, campaign_id, person_id, channel, address, body, state, attempt)
			OVERRIDING SYSTEM VALUE VALUES ($1, $2, $1, 'sms', 'gizli', 'gizli', $3, $4)`, i+1, i%2+1, h.state, len(h.outcomes))
		for n, outcome := range h.outcomes {
			s.exec(t, `INSERT INTO attempts (message_id, number, leased_at, ended_at, outcome, reason)
				VALUES ($1, $2, now(), CASE WHEN $3 <> '' THEN now() END, nullif($3, ''), 'gizli')`, i+1, n+1, outcome)
		}
	}
	s.exec(t, `INSERT INTO messages (id, campaign_id, person_id, channel, address, subject, body, state, attempt)
		OVERRIDING SYSTEM VALUE VALUES (100, 1, 1, 'email', 'gizli', 'gizli', 'gizli', 'sending', 2)`)
	s.exec(t, `INSERT INTO attempts (message_id, number, leased_at, ended_at, outcome)
		VALUES (100, 1, now(), now(), 'rate_limited'), (100, 2, now(), NULL, NULL)`)

	sms := totals{queued: 2, sending: 1, sent: 6, failed: 2, skipped: 1, uncertain: 2, cancelled: 1,
		queue: 4, retries: 6, limited: 2}
	email := totals{sending: 1, queue: 1, limited: 1}
	sameLines(t, samples(t, s.metrics(t)), linesOf(sms, email))

	// A worker that is gone changes nothing; the result of the next one counts.
	s.exec(t, "UPDATE attempts SET ended_at = now(), outcome = 'accepted' WHERE message_id = 100 AND number = 2")
	s.exec(t, "UPDATE messages SET state = 'sent' WHERE id = 100")
	email = totals{sent: 1, retries: 1, limited: 1}
	rec := s.metrics(t)
	sameLines(t, samples(t, rec), linesOf(sms, email))
	if strings.Contains(strings.ToLower(rec.Body.String()), "gizli") {
		t.Errorf("personal data: %s", rec.Body)
	}
}

// Row 9.
func TestTheMetricsWithoutTheDatabase(t *testing.T) {
	s := newSite(t, httpapi.LLM{})
	s.exec(t, "REVOKE SELECT ON messages FROM campaign_app")
	rec := s.metrics(t)
	if rec.Code != 503 || strings.Contains(rec.Body.String(), "campaign_messages") || strings.Contains(rec.Body.String(), "permission") {
		t.Errorf("refused: %d %s, want 503 and no number", rec.Code, rec.Body)
	}
	s.exec(t, "GRANT SELECT ON messages TO campaign_app")
	ctx := context.Background()
	tx, err := s.owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "LOCK TABLE messages IN ACCESS EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if rec := s.metrics(t); rec.Code != 503 || time.Since(start) > 8*time.Second {
		t.Errorf("standing still: %d after %v, want 503", rec.Code, time.Since(start))
	}
}

// Row 10: judged by the tool of Prometheus itself.
func TestTheMetricsAreValidForPrometheus(t *testing.T) {
	rec := newSite(t, httpapi.LLM{}).metrics(t)
	samples(t, rec)
	check := func(text string) (string, error) {
		tool := exec.Command("promtool", "check", "metrics")
		tool.Stdin = strings.NewReader(text)
		said, err := tool.CombinedOutput()
		return string(said), err
	}
	if said, err := check(rec.Body.String()); err != nil || said != "" {
		t.Errorf("promtool: %v %s\n%s", err, said, rec.Body)
	}
	// That it does look.
	if _, err := check(strings.Replace(rec.Body.String(), `"sms"`, `sms`, 1)); err == nil {
		t.Error("promtool takes a label without quotes")
	}
}

// Row 10: a counter only rises, a gauge does not.
func TestTheMetricsSayWhatKindTheyAre(t *testing.T) {
	text := newSite(t, httpapi.LLM{}).metrics(t).Body.String()
	for name, kind := range map[string]string{"campaign_messages": "gauge", "campaign_queue_length": "gauge",
		"campaign_send_retries_total": "counter", "campaign_rate_limited_total": "counter"} {
		if !strings.Contains(text, "\n# TYPE "+name+" "+kind+"\n") {
			t.Errorf("%s is not told to be a %s", name, kind)
		}
	}
}
