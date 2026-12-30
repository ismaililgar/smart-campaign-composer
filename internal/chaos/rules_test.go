package chaos

// The rules of DECISIONS.md, "Test strategy", for every message and every
// request, without tolerance.

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// moment is how long after a permission was withdrawn or a campaign stopped a
// request whose check was before it can still leave: the check and the request
// are one right after the other. A request whose check is certainly later is not
// given even that.
const moment = time.Second

// broken collects the breaches of one rule, and shows the first ones.
type broken map[string][]string

func (b broken) add(rule, format string, args ...any) {
	b[rule] = append(b[rule], fmt.Sprintf(format, args...))
}

// left holds what left the workers for the given messages against the time after
// which no check may let one go.
func (s *system) left(b broken, rule string, keys func(string) bool, after time.Time, idle map[string]bool) {
	p := s.proxy
	p.mu.Lock()
	defer p.mu.Unlock()
	checkedLater := map[string]bool{} // an answer came after: the next check is later
	for i, e := range p.log {
		if !keys(e.key) || !e.post {
			continue
		}
		at, marked := p.idle[e.key]
		switch {
		case idle[e.key] && marked && i >= at:
			b.add(rule, "%s left although nobody held it then", e.key)
		case e.left.After(after) && checkedLater[e.key]:
			b.add(rule, "%s left again %s after, when its earlier answer had come after", e.key, e.left.Sub(after))
		case e.left.Sub(after) > moment:
			b.add(rule, "%s left %s after", e.key, e.left.Sub(after))
		}
		if e.answered.After(after) {
			checkedLater[e.key] = true
		}
	}
}

type record struct{ key, channel, address, subject, body, state string }

func (s *system) check(ids [2]int64) {
	s.t.Helper()
	ctx := context.Background()
	b := broken{}
	collect := func(rows pgx.Rows, err error) []record {
		if err != nil {
			s.t.Fatal(err)
		}
		all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (r record, err error) {
			err = row.Scan(&r.key, &r.channel, &r.address, &r.subject, &r.body, &r.state)
			return r, err
		})
		if err != nil {
			s.t.Fatal(err)
		}
		return all
	}
	here := collect(s.pool.Query(ctx, `SELECT c.send_key || ':' || m.person_id || ':' || m.channel, m.channel,
		m.address, m.subject, m.body, m.state FROM messages m JOIN campaigns c ON c.id = m.campaign_id`))
	there := collect(s.records.Query(ctx, `SELECT key, channel, address, subject, body, state FROM messages`))

	// Rule 1: once per campaign, person and channel.
	byKey, delivered := map[string][]record{}, map[record]int{}
	known := map[string]record{}
	for _, m := range here {
		known[m.key] = m
	}
	for _, d := range there {
		byKey[d.key] = append(byKey[d.key], d)
		if d.state == "accepted" {
			delivered[record{channel: d.channel, address: d.address, subject: d.subject, body: d.body}]++
		}
		m, ok := known[d.key]
		if !ok {
			b.add("rule 1: a key that is of no approved message", "%s", d.key)
		} else if d.state == "cancelled" {
			continue // nothing was delivered, and there is no content
		} else if d.address != m.address || d.subject != m.subject || d.body != m.body || d.channel != m.channel {
			b.add("nobody outside the approved audience", "%s reached %s with another content", d.key, d.address)
		}
	}
	for key, records := range byKey {
		if len(records) > 1 {
			b.add("rule 1: the provider stored a key twice", "%s: %d times", key, len(records))
		}
	}
	for m, n := range delivered {
		if n > 1 {
			b.add("rule 1: somebody got a message twice", "%s %s: %d times", m.channel, m.address, n)
		}
	}

	// Rules 5 and 6.
	states := map[string]int{}
	for _, m := range here {
		states[m.state]++
		accepted := slices.ContainsFunc(byKey[m.key], func(r record) bool { return r.state == "accepted" })
		switch {
		case m.state == "queued" || m.state == "sending":
			b.add("rule 5: not final", "%s is %s", m.key, m.state)
		case m.state == "sent" && !accepted:
			b.add("rule 6: sent here, not accepted by the provider", "%s", m.key)
		case m.state != "sent" && m.state != "uncertain" && accepted:
			b.add("rule 6: accepted by the provider, not sent here", "%s is %s", m.key, m.state)
		}
	}

	// Rule 2.
	for _, w := range s.withdrawn {
		idle := map[string]bool{}
		for _, key := range w.idle {
			idle[key] = true
		}
		s.left(b, "rule 2: left after the permission was withdrawn",
			func(key string) bool { return s.keys[key].person == w.person }, w.at, idle)
	}
	// Rule 3.
	if !s.stopped.IsZero() {
		s.left(b, "rule 3: left after the stop",
			func(key string) bool { m, ok := s.keys[key]; return ok && m.at == 0 }, s.stopped, s.cancelled)
	}

	s.unmoved(b)

	// Rule 4, by the records of the provider: what arrived, messages and
	// cancels, injected 429 too; and no refusal of its own for the limit.
	over := 0
	outcomes := map[string]int{}
	rows, err := s.records.Query(ctx, `SELECT coalesce(channel, substring(key from ':(sms|email)'), ''), at, outcome
		FROM requests ORDER BY at, id`)
	if err != nil {
		s.t.Fatal(err)
	}
	arrivals := map[string][]time.Time{}
	var channel, outcome string
	var at time.Time
	if _, err := pgx.ForEachRow(rows, []any{&channel, &at, &outcome}, func() error {
		arrivals[channel] = append(arrivals[channel], at)
		outcomes[outcome]++
		if outcome == "over_limit" {
			over++
		}
		return nil
	}); err != nil {
		s.t.Fatal(err)
	}
	most := map[string]int{}
	for channel, times := range arrivals {
		from := 0
		for i, at := range times {
			for at.Sub(times[from]) >= time.Second {
				from++
			}
			most[channel] = max(most[channel], i-from+1)
		}
		if most[channel] > 100 {
			b.add("rule 4: more than 100 requests arrived in a second", "%s: %d", channel, most[channel])
		}
	}
	if over > 0 {
		b.add("rule 4: the provider refused for the limit", "%d requests", over)
	}

	if ids != [2]int64{} {
		s.page(b, ids)
		s.happened(outcomes, states)
	}
	s.t.Logf("states: %v; at the provider: %v; most in a second: %v", states, outcomes, most)
	rules := make([]string, 0, len(b))
	for rule := range b {
		rules = append(rules, rule)
	}
	slices.Sort(rules)
	for _, rule := range rules {
		s.t.Errorf("%s: %d, for example: %s", rule, len(b[rule]), strings.Join(b[rule][:min(3, len(b[rule]))], "; "))
	}
}

// unmoved holds what a jump of the clock must not do. The six rules cannot see
// it: the key keeps a second send from a second delivery.
func (s *system) unmoved(b broken) {
	s.t.Helper()
	// No round lasts an hour.
	if n := s.number("SELECT count(*) FROM messages WHERE reason = 'not accepted within an hour'"); n > 0 {
		b.add("jump: given up as an hour old", "%d messages", n)
	}
	// An attempt is left without a result, and the message taken again, only
	// when its lease ends: that of the killed worker.
	rows, err := s.pool.Query(context.Background(), `SELECT format('message %s, attempt %s', a.message_id, a.number)
		FROM attempts a JOIN leased l ON l.message_id = a.message_id AND l.number = a.number
		WHERE a.ended_at IS NULL AND l.at >= $1
			AND EXISTS (SELECT FROM attempts n WHERE n.message_id = a.message_id AND n.number > a.number)`, s.killed)
	if err != nil {
		s.t.Fatal(err)
	}
	ended, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		s.t.Fatal(err)
	}
	for _, attempt := range ended {
		b.add("jump: the lease of a living worker ended", "%s", attempt)
	}
}

// freedByRepeat counts the late places freed before their time for a message
// whose key nobody asked to cancel: by the answer to a repeat.
func (s *system) freedByRepeat() (n int) {
	s.t.Helper()
	ids := []int64{}
	s.proxy.mu.Lock()
	for _, e := range s.proxy.log {
		if !e.post {
			ids = append(ids, s.keys[e.key].id)
		}
	}
	s.proxy.mu.Unlock()
	return s.number("SELECT count(*) FROM freed_early WHERE NOT message_id = ANY($1)", ids)
}

// page holds the numbers the marketer sees against the messages.
func (s *system) page(b broken, ids [2]int64) {
	for i, id := range ids {
		_, c := s.call("GET", fmt.Sprintf("/api/campaigns/%d", id), "", "")
		progress, _ := c["progress"].(map[string]any)
		approved, _ := c["approved"].(map[string]any)
		if progress == nil || approved == nil {
			b.add("the numbers of the page", "campaign %d shows none", id)
			continue
		}
		number := func(of map[string]any, name string) int { n, _ := of[name].(float64); return int(n) }
		sum := 0
		for _, state := range []string{"queued", "sending", "sent", "failed", "skipped", "uncertain", "cancelled"} {
			shown := number(progress, state)
			sum += shown
			if are := s.number("SELECT count(*) FROM messages WHERE campaign_id = $1 AND state = $2", id, state); are != shown {
				b.add("the numbers of the page", "campaign %d shows %d %s, there are %d", id, shown, state, are)
			}
		}
		if want := number(approved, "sms") + number(approved, "email"); sum != want || want != s.total(id) {
			b.add("the numbers of the page", "campaign %d: %d in the states, %d approved, %d messages", id, sum, want, s.total(id))
		}
		if stopped, _ := progress["stopped"].(bool); progress["completed"] != true || stopped != (i == 0) {
			b.add("the numbers of the page", "campaign %d: completed %v, stopped %v", id, progress["completed"], stopped)
		}
	}
}

// happened fails a round in which some kind of event did not happen: it would
// prove nothing about it.
func (s *system) happened(outcomes, states map[string]int) {
	events := map[string]int{
		"503 of the provider":                   outcomes["temporary"],
		"permanent refusal (422)":               outcomes["refused"],
		"answer dropped":                        outcomes["dropped"],
		"answer delayed":                        outcomes["delayed"],
		"429 injected":                          outcomes["rate_limited"],
		"cancel: accepted before":               outcomes["found"],
		"cancel: cancelled":                     outcomes["cancelled"],
		"late request of a cancelled key":       outcomes["gone"],
		"late place freed by a repeat":          s.freedByRepeat(),
		"jump of the clock":                     s.jumps,
		"400":                                   s.proxy.counted[fail400],
		"503 answered after stop or withdrawal": s.proxy.counted[fail503],
		"requests late in the network":          s.proxy.counted[lateCut],
		"requests lost in the network":          s.proxy.counted[lost],
		"worker killed":                         s.proxy.counted[kill],
		"messages the killed worker held":       s.orphans,
		"skipped: permission withdrawn":         states["skipped"],
		"cancelled":                             states["cancelled"],
		"retried":                               s.number("SELECT count(*) FROM messages WHERE attempt > 1"),
	}
	s.t.Logf("events: %v", events)
	for event, n := range events {
		if n == 0 {
			s.t.Errorf("did not happen, so the round proves nothing about it: %s", event)
		}
	}
}
