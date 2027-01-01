package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/mockllm"
)

type queued struct{ address, subject, body, state string }

type customerRow struct {
	id                int64
	first, last, city string
	phone, email      string
	sms, mail         bool
}

func customers(t *testing.T, observer *pgxpool.Pool) []customerRow {
	t.Helper()
	rows, err := observer.Query(context.Background(), `SELECT id, first_name, last_name, city, phone, email,
		sms_permission, email_permission FROM people ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (c customerRow, err error) {
		err = row.Scan(&c.id, &c.first, &c.last, &c.city, &c.phone, &c.email, &c.sms, &c.mail)
		return c, err
	})
	if err != nil {
		t.Fatal(err)
	}
	return all
}

// expected is the message of each of people for each permitted channel, by
// "person channel".
func expected(people []customerRow, sms, subject, body string) map[string]queued {
	all := map[string]queued{}
	for _, p := range people {
		fill := strings.NewReplacer("{{first_name}}", p.first, "{{last_name}}", p.last, "{{city}}", p.city).Replace
		if p.sms {
			all[fmt.Sprintf("%d sms", p.id)] = queued{p.phone, "", fill(sms), "queued"}
		}
		if p.mail {
			all[fmt.Sprintf("%d email", p.id)] = queued{p.email, fill(subject), fill(body), "queued"}
		}
	}
	return all
}

func queuedOf(t *testing.T, observer *pgxpool.Pool, id int64) map[string]queued {
	t.Helper()
	rows, err := observer.Query(context.Background(), `SELECT person_id || ' ' || channel, address, subject, body, state
		FROM messages WHERE campaign_id = $1`, id)
	if err != nil {
		t.Fatal(err)
	}
	all := map[string]queued{}
	var key string
	var m queued
	_, err = pgx.ForEachRow(rows, []any{&key, &m.address, &m.subject, &m.body, &m.state}, func() error {
		if _, twice := all[key]; twice {
			t.Errorf("two messages for %s", key)
		}
		all[key] = m
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return all
}

// shoppers is the audience of the example brief, chosen here from the events:
// İstanbul, a cart addition in the last 30 days and no order in them.
func shoppers(t *testing.T, observer *pgxpool.Pool) []customerRow {
	t.Helper()
	since := calendar.Today(time.Now()).AddDays(-30).Start()
	with := func(table, column string) map[int64]bool {
		rows, err := observer.Query(context.Background(), "SELECT person_id, "+column+" FROM "+table)
		if err != nil {
			t.Fatal(err)
		}
		found := map[int64]bool{}
		var id int64
		var at time.Time
		if _, err := pgx.ForEachRow(rows, []any{&id, &at}, func() error {
			if !at.Before(since) && !at.After(time.Now()) {
				found[id] = true
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return found
	}
	carts, orders := with("cart_additions", "added_at"), with("orders", "ordered_at")
	return slices.DeleteFunc(customers(t, observer), func(c customerRow) bool {
		return c.city != "İstanbul" || !carts[c.id] || orders[c.id]
	})
}

type previewed struct {
	List    string
	Repeats []struct{ ID int64 }
}

// approvalBody is the approval of what the process shows now.
func approvalBody(t *testing.T, base string, id int64, version int) string {
	t.Helper()
	status, body := request(t, "GET", fmt.Sprintf("%s/api/campaigns/%d/approval", base, id), "")
	var p previewed
	if status != 200 || json.Unmarshal([]byte(body), &p) != nil {
		t.Fatalf("approval of %d: %d %s", id, status, body)
	}
	return fmt.Sprintf(`{"version":%d,"list":%q,"repeats":[]}`, version, p.List)
}

// Row 37. The name starts with TestLogin because it sets the password of the
// role of the app.
func TestLoginOfTheProcessQueuesTheMessagesOfTheExampleBrief(t *testing.T) {
	dbtest.LockAppRole(t)
	observer, getenv := environment(t)
	base, _ := running(t, func(ctx context.Context, listen func() (net.Listener, error)) error {
		return run(ctx, getenv, listen)
	})
	id := post(t, base, mockllm.Examples[0])
	c := contentOf(t, base, id, "ready")
	audience := shoppers(t, observer)
	want := expected(audience, c.Content.SMS, c.Content.Subject, c.Content.Body)
	if len(audience) < 100 {
		t.Fatalf("%d people chosen here", len(audience))
	}

	body := approvalBody(t, base, id, c.Version)
	status, answer := request(t, "POST", fmt.Sprintf("%s/api/campaigns/%d/approval", base, id), body)
	var receipt struct{ SMS, Email int }
	if status != 200 || json.Unmarshal([]byte(answer), &receipt) != nil {
		t.Fatalf("approve: %d %s", status, answer)
	}
	got := queuedOf(t, observer, id)
	sms := 0
	for key, m := range got {
		if strings.HasSuffix(key, " sms") {
			sms++
		}
		if m.body == "" || strings.ContainsAny(m.body+m.subject, "{}") {
			t.Fatalf("message %s is not filled: %+v", key, m)
		}
	}
	if !maps.Equal(got, want) {
		t.Errorf("%d messages, want %d; first differences: %s", len(got), len(want), differences(got, want))
	}
	if receipt.SMS != sms || receipt.Email != len(got)-sms {
		t.Errorf("receipt %+v, %d SMS and %d email queued", receipt, sms, len(got)-sms)
	}
}

func differences(got, want map[string]queued) (out string) {
	n := 0
	for key, w := range want {
		if got[key] != w && n < 3 {
			n++
			out += fmt.Sprintf("[%s: %+v, want %+v]", key, got[key], w)
		}
	}
	for key, g := range got {
		if _, ok := want[key]; !ok && n < 6 {
			n++
			out += fmt.Sprintf("[%s: %+v, not wanted]", key, g)
		}
	}
	return out
}

// cutter is a proxy between the app and its database that cuts the connection at
// a chosen message of the app.
type cutter struct {
	mu      sync.Mutex
	chosen  func(message []byte) bool // nil: none
	forward bool                      // whether the chosen message still reaches the database
	stall   bool                      // the app is left waiting instead of being cut off
	hit     bool                      // whether a message was chosen since the last arm; set before the app can notice
	cut     chan struct{}             // receives when a connection was cut
}

func cutting(t *testing.T, getenv func(string) string) (*cutter, func(string) string) {
	t.Helper()
	address, err := url.Parse(getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p, target := &cutter{cut: make(chan struct{}, 10)}, address.Host
	var conns []net.Conn
	var mu sync.Mutex
	t.Cleanup(func() {
		listener.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, c := range conns {
			c.Close()
		}
	})
	go func() {
		for {
			client, err := listener.Accept()
			if err != nil {
				return
			}
			server, err := net.Dial("tcp", target)
			if err != nil {
				client.Close()
				continue
			}
			mu.Lock()
			conns = append(conns, client, server)
			mu.Unlock()
			go func() {
				p.back(client, server)
			}()
			go p.pass(client, server.(*net.TCPConn))
		}
	}()
	address.Host = listener.Addr().String()
	return p, func(name string) string {
		if name == "DATABASE_URL" {
			return address.String()
		}
		return getenv(name)
	}
}

func (p *cutter) pass(client net.Conn, server *net.TCPConn) {
	buffer := make([]byte, 1<<20)
	for {
		n, err := client.Read(buffer)
		if n > 0 {
			p.mu.Lock()
			hit := p.chosen != nil && p.chosen(buffer[:n])
			forward, stall := p.forward, p.stall
			if hit {
				p.chosen, p.hit = nil, true
			}
			p.mu.Unlock()
			if !hit {
				server.Write(buffer[:n])
			} else {
				if forward {
					server.Write(buffer[:n])
				}
				// The database reads what it got and then the end.
				server.CloseWrite()
				if !stall {
					client.Close()
				}
				p.cut <- struct{}{}
				return
			}
		}
		if err != nil {
			server.Close()
			return
		}
	}
}

func (p *cutter) arm(forward, stall bool, chosen func([]byte) bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.chosen, p.forward, p.stall, p.hit = chosen, forward, stall, false
}

// back passes on what the database answers. An app that is left waiting gets
// neither the answer nor the end of the connection.
func (p *cutter) back(client, server net.Conn) {
	buffer := make([]byte, 1<<16)
	for {
		n, err := server.Read(buffer)
		p.mu.Lock()
		waiting := p.hit && p.stall
		p.mu.Unlock()
		if waiting {
			return
		}
		if n > 0 {
			client.Write(buffer[:n])
		}
		if err != nil {
			client.Close()
			return
		}
	}
}

// wasHit waits for the cut if a message was chosen, and reports whether one was.
func (p *cutter) wasHit() bool {
	p.mu.Lock()
	hit := p.hit
	p.mu.Unlock()
	if hit {
		<-p.cut
	}
	return hit
}

// nth chooses the n-th message from now on.
func nth(n int) func([]byte) bool {
	return func([]byte) bool { n--; return n == 0 }
}

// commits chooses the end of a transaction.
func commits(message []byte) bool { return bytes.Contains(bytes.ToLower(message), []byte("commit")) }

// quiet waits until no statement of the process runs or holds a transaction.
func quiet(t *testing.T, observer *pgxpool.Pool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		var busy int
		err := observer.QueryRow(context.Background(), `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND pid <> pg_backend_pid() AND usename = 'campaign_app'
			AND state <> 'idle'`).Scan(&busy)
		if err != nil {
			t.Fatal(err)
		}
		if busy == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("a statement of the process still runs")
		}
	}
}

// fresh stores a campaign with a text for everyone under a brief and a rule of
// its own, and returns the people it reaches.
func fresh(t *testing.T, observer *pgxpool.Pool, round int) (id int64, people []customerRow) {
	t.Helper()
	// A city of its own for each round, one that has people to reach.
	var city string
	err := observer.QueryRow(context.Background(), `SELECT city FROM people WHERE sms_permission OR email_permission
		GROUP BY city ORDER BY count(*) DESC, city OFFSET $1 LIMIT 1`, round).Scan(&city)
	if err != nil {
		t.Fatalf("a city for round %d: %v", round, err)
	}
	rule := `{"version":1,"root":{"connective":"and","children":[{"field":"city","operator":"in","cities":["` +
		city + `"]}]}}`
	err = observer.QueryRow(context.Background(), `INSERT INTO campaigns
		(brief, state, rule, sms_text, email_subject, email_body)
		VALUES ($1, 'ready', $2, 'Merhaba {{first_name}}', 'Konu {{city}}', 'Metin {{last_name}}') RETURNING id`,
		fmt.Sprintf("brief %d", round), rule).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	people = slices.DeleteFunc(customers(t, observer), func(c customerRow) bool { return c.city != city })
	return id, people
}

func approvedNow(t *testing.T, observer *pgxpool.Pool, id int64) (approved bool) {
	t.Helper()
	err := observer.QueryRow(context.Background(),
		"SELECT approved_at IS NOT NULL FROM campaigns WHERE id = $1", id).Scan(&approved)
	if err != nil {
		t.Fatal(err)
	}
	return approved
}

// allOrNothing fails unless the campaign is approved with every message, or not
// approved without any.
func allOrNothing(t *testing.T, observer *pgxpool.Pool, id int64, want map[string]queued) (approved bool) {
	t.Helper()
	approved = approvedNow(t, observer, id)
	got := queuedOf(t, observer, id)
	if approved && !maps.Equal(got, want) || !approved && len(got) != 0 {
		t.Errorf("campaign %d: approved %v with %d of %d messages", id, approved, len(got), len(want))
	}
	return approved
}

// approveAgain sends the approval until the process has a working connection
// again.
func approveAgain(t *testing.T, base string, id int64, body string) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		status, answer := request(t, "POST", fmt.Sprintf("%s/api/campaigns/%d/approval", base, id), body)
		if status == 200 {
			return
		}
		if status != 500 || time.Now().After(deadline) {
			t.Fatalf("the same approval afterwards: %d %s", status, answer)
		}
	}
}

// Row 40.
func TestLoginOfTheProcessCutOffDuringAnApproval(t *testing.T) {
	for name, forward := range map[string]bool{"the statement is lost": false, "the answer is lost": true} {
		t.Run(name, func(t *testing.T) {
			dbtest.LockAppRole(t)
			observer, direct := environment(t)
			p, getenv := cutting(t, direct)
			base, _ := serving(t, getenv, mockllm.New())

			cuts, nothing, all := 0, 0, 0
			// Every message in turn, until an approval gets through uncut. The number of
			// messages differs between rounds, so that the count can miss the commit: the
			// last round cuts at the commit by its name.
			atCommit := false
			for n := 1; ; n++ {
				if n > 39 {
					t.Fatal("the approval never gets through")
				}
				id, people := fresh(t, observer, n)
				want := expected(people, "Merhaba {{first_name}}", "Konu {{city}}", "Metin {{last_name}}")
				if len(want) == 0 {
					t.Fatalf("nobody in campaign %d", id)
				}
				body := approvalBody(t, base, id, 1)
				chosen := nth(n)
				if atCommit {
					chosen = commits
				}
				p.arm(forward, false, chosen)
				status, answer := request(t, "POST", fmt.Sprintf("%s/api/campaigns/%d/approval", base, id), body)
				wasCut := p.wasHit()
				p.arm(false, false, nil)
				quiet(t, observer)
				approved := allOrNothing(t, observer, id, want)
				if status == 200 && !approved {
					t.Errorf("cut %d: answered 200 %s without an approval", n, answer)
				}
				if wasCut {
					cuts++
					if approved {
						all++
					} else {
						nothing++
					}
				}
				approveAgain(t, base, id, body)
				if !allOrNothing(t, observer, id, want) {
					t.Errorf("cut %d: not approved afterwards", n)
				}
				if atCommit {
					if !wasCut || approved != forward {
						t.Errorf("at the commit: cut %v, approved %v, want %v", wasCut, approved, forward)
					}
					break
				}
				atCommit = !wasCut
			}
			t.Logf("%d cuts: %d left nothing, %d all", cuts, nothing, all)
			if cuts < 3 || nothing == 0 || forward && all == 0 {
				t.Errorf("%d cuts, %d left nothing, %d left all: the commit was not reached", cuts, nothing, all)
			}
		})
	}
}

// Row 40.
func TestLoginOfTheProcessKilledDuringAnApproval(t *testing.T) {
	for name, forward := range map[string]bool{"before the commit": false, "when the commit is sent": true} {
		t.Run(name, func(t *testing.T) {
			dbtest.LockAppRole(t)
			observer, direct := environment(t)
			p, getenv := cutting(t, direct)

			child := exec.Command(os.Args[0])
			child.Env = append(os.Environ(), childProcess+"=1")
			for _, name := range []string{"DATABASE_URL", "MIGRATION_DATABASE_URL", "SEED_PEOPLE", "STATIC_DIR"} {
				child.Env = append(child.Env, name+"="+getenv(name))
			}
			child.Stderr = os.Stderr
			out, err := child.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := child.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { child.Process.Kill() })
			said := make(chan string, 10)
			go func() {
				for lines := bufio.NewScanner(out); lines.Scan(); {
					said <- lines.Text()
				}
				close(said)
			}()
			var base string
			select {
			case line := <-said:
				base = "http://" + strings.TrimPrefix(line, "listening ")
			case <-time.After(30 * time.Second):
				t.Fatal("the process does not listen")
			}
			id, people := fresh(t, observer, 16)
			want := expected(people, "Merhaba {{first_name}}", "Konu {{city}}", "Metin {{last_name}}")
			body := approvalBody(t, base, id, 1)

			p.arm(forward, true, commits)
			answered := posting(fmt.Sprintf("%s/api/campaigns/%d/approval", base, id), body, "")
			select {
			case <-p.cut:
			case got := <-answered:
				t.Fatalf("answered %d %s without a commit passing", got.status, got.body)
			case <-time.After(10 * time.Second):
				t.Fatal("no commit passed")
			}
			if err := child.Process.Kill(); err != nil { // SIGKILL
				t.Fatal(err)
			}
			child.Wait()
			<-answered
			quiet(t, observer)
			if approved := allOrNothing(t, observer, id, want); approved != forward {
				t.Errorf("approved %v, want %v", approved, forward)
			}

			base, _ = serving(t, direct, mockllm.New())
			approveAgain(t, base, id, body)
			if !allOrNothing(t, observer, id, want) {
				t.Error("not approved afterwards")
			}
		})
	}
}
