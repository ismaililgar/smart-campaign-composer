package httpapi_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"campaign-composer/internal/llm"
)

// turn is one content call that the test writes piece by piece.
type turn struct {
	brief  string
	pieces chan string
	last   chan func() (string, error)
}

func (u turn) give(t *testing.T, piece string) {
	t.Helper()
	select {
	case u.pieces <- piece:
	case <-time.After(5 * time.Second):
		t.Fatal("the production does not take the next piece")
	}
}

func (u turn) finish(t *testing.T, answer string, err error) {
	t.Helper()
	u.end(t, func() (string, error) { return answer, err })
}

func (u turn) end(t *testing.T, last func() (string, error)) {
	t.Helper()
	select {
	case u.last <- last:
	case <-time.After(5 * time.Second):
		t.Fatal("the production does not end")
	}
}

type steered struct {
	site
	url   string
	hold  atomic.Bool // content calls wait for the test
	asked atomic.Int32
	turns chan turn
}

func newSteered(t *testing.T) *steered {
	t.Helper()
	s := &steered{turns: make(chan turn, 10)}
	s.site = newSite(t, writer(&s.asked, func(ctx context.Context, _ int, r llm.Request) (string, error) {
		if !s.hold.Load() {
			return textsOf("eski", "eski", "eski"), nil
		}
		var first struct{ Brief string }
		if err := json.Unmarshal([]byte(r.Messages[0].Text), &first); err != nil {
			return "", err
		}
		u := turn{first.Brief, make(chan string), make(chan func() (string, error))}
		s.turns <- u
		for {
			select {
			case p := <-u.pieces:
				if r.Piece != nil {
					r.Piece(p)
				}
			case last := <-u.last:
				return last()
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}
	}))
	server := httptest.NewServer(s.handler)
	s.url = server.URL
	t.Cleanup(func() {
		s.jobs.Stop()
		server.CloseClientConnections()
		server.Close()
	})
	return s
}

func (s *steered) next(t *testing.T) turn {
	t.Helper()
	select {
	case u := <-s.turns:
		return u
	case <-time.After(10 * time.Second):
		t.Fatal("the LLM was not asked for content")
		return turn{}
	}
}

// ready posts a campaign that has the text "eski".
func (s *steered) ready(t *testing.T, brief string) (int64, int) {
	t.Helper()
	s.hold.Store(false)
	id := s.post(t, brief)
	return id, s.content(t, id, "ready").Version
}

// writing starts a new production and returns its first call.
func (s *steered) writing(t *testing.T, id int64, version int) turn {
	t.Helper()
	s.hold.Store(true)
	s.produceAgain(t, id, version)
	return s.next(t)
}

type texts struct{ SMS, Subject, Body string }

type event struct{ kind, data string }

type reading struct {
	events chan event // closed when the response ends
	leave  context.CancelFunc
}

// read opens the stream of a campaign.
func (s *steered) read(t *testing.T, id int64) reading {
	t.Helper()
	ctx, leave := context.WithCancel(context.Background())
	t.Cleanup(leave)
	request, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("%s/api/campaigns/%d/content", s.url, id), nil)
	if err != nil {
		t.Fatal(err)
	}
	stuck := time.AfterFunc(5*time.Second, leave)
	response, err := http.DefaultClient.Do(request)
	if err != nil || !stuck.Stop() {
		t.Fatalf("stream of %d: no answer: %v", id, err)
	}
	h := response.Header
	if response.StatusCode != 200 || h.Get("Content-Type") != "text/event-stream" || h.Get("Cache-Control") != "no-store" {
		t.Fatalf("stream of %d: %d %q %q", id, response.StatusCode, h.Get("Content-Type"), h.Get("Cache-Control"))
	}
	r := reading{make(chan event, 5000), leave}
	go func() {
		defer close(r.events)
		defer response.Body.Close()
		var e event
		for lines := bufio.NewScanner(response.Body); lines.Scan(); {
			switch name, value, _ := strings.Cut(lines.Text(), ": "); name {
			case "event":
				e.kind = value
			case "data":
				e.data += value
			case "":
				r.events <- e
				e = event{}
			}
		}
	}()
	return r
}

// event returns the next event; open is false when the response has ended.
func (r reading) event(t *testing.T) (e event, got texts, open bool) {
	t.Helper()
	select {
	case e, open = <-r.events:
	case <-time.After(5 * time.Second):
		t.Fatal("the stream says nothing")
	}
	if open && e.kind == "text" {
		var all struct{ SMS, Subject, Body *string }
		if err := json.Unmarshal([]byte(e.data), &all); err != nil || all.SMS == nil || all.Subject == nil || all.Body == nil {
			t.Fatalf("data %q, want the three texts", e.data)
		}
		got = texts{*all.SMS, *all.Subject, *all.Body}
	}
	return e, got, open
}

// until reads until the texts are want; nothing else than a beginning of them may
// come before.
func (r reading) until(t *testing.T, want texts) {
	t.Helper()
	for {
		e, got, open := r.event(t)
		if !open || e.kind != "text" || !strings.HasPrefix(want.SMS, got.SMS) ||
			!strings.HasPrefix(want.Subject, got.Subject) || !strings.HasPrefix(want.Body, got.Body) {
			t.Fatalf("event %+v (open %v), want %+v", e, open, want)
		}
		if got == want {
			return
		}
	}
}

// ends reads the rest: texts, then end, then nothing.
func (r reading) ends(t *testing.T) {
	t.Helper()
	for {
		e, _, open := r.event(t)
		if open && e.kind == "text" {
			continue
		}
		if !open || e != (event{"end", "{}"}) {
			t.Fatalf("event %+v (open %v), want end", e, open)
		}
		break
	}
	if e, _, open := r.event(t); open {
		t.Fatalf("after the end: %+v", e)
	}
}

// Row 4.
func TestEveryReaderGetsTheTextsOfItsProduction(t *testing.T) {
	t.Parallel()
	s := newSteered(t)
	id, version := s.ready(t, simpleBrief)
	u := s.writing(t, id, version)

	early := s.read(t, id)
	if e, got, _ := early.event(t); e.kind != "text" || got != (texts{}) {
		t.Fatalf("the first event is %+v, want empty texts", e)
	}
	u.give(t, `{"sms":"Mer`)
	early.until(t, texts{SMS: "Mer"})
	late := s.read(t, id)
	if _, got, _ := late.event(t); got != (texts{SMS: "Mer"}) {
		t.Fatalf("a late reader first gets %+v, want what there is", got)
	}
	early.leave()
	u.give(t, `haba","subject":"Konu","body":"Me`)
	back := s.read(t, id)
	half := texts{"Merhaba", "Konu", "Me"}
	late.until(t, half)
	back.until(t, half)
	u.give(t, `tin"}`)
	// While the text cannot be stored, there is no end.
	lock, err := s.owner.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback(context.Background())
	if _, err := lock.Exec(context.Background(), "SELECT 1 FROM campaigns FOR UPDATE"); err != nil {
		t.Fatal(err)
	}
	u.finish(t, textsOf("Merhaba", "Konu", "Metin"), nil)
	for waited := time.After(300 * time.Millisecond); waited != nil; {
		select {
		case e, open := <-late.events:
			if !open || e.kind != "text" {
				t.Fatalf("before the text is stored: %+v (open %v)", e, open)
			}
		case <-waited:
			waited = nil
		}
	}
	lock.Rollback(context.Background())
	late.ends(t)
	if c := s.campaign(t, id); c.Content.State != "ready" || c.Content.Body != "Metin" {
		t.Errorf("after the end: %+v", c.Content)
	}
	back.ends(t)

	// The next production shows nothing of this one.
	u = s.writing(t, id, s.campaign(t, id).Version)
	next := s.read(t, id)
	if _, got, _ := next.event(t); got != (texts{}) {
		t.Errorf("a new production starts with %+v", got)
	}
	u.give(t, `{"sms":"Yeni`)
	next.until(t, texts{SMS: "Yeni"})
	u.finish(t, textsOf("Yeni", "k", "m"), nil)
	next.ends(t)
	if n := s.asked.Load(); n != 3 {
		t.Errorf("%d content calls, want 3: reading starts none", n)
	}
}

// Row 4.
func TestTwoCampaignsWrittenAtOnceKeepTheirTexts(t *testing.T) {
	t.Parallel()
	s := newSteered(t)
	a, av := s.ready(t, "Herkese %10 indirim gönder")
	b, bv := s.ready(t, "Herkese %20 indirim gönder")
	ua, ub := s.writing(t, a, av), s.writing(t, b, bv)
	ra, rb := s.read(t, a), s.read(t, b)
	ua.give(t, `{"sms":"birinci`)
	ub.give(t, `{"sms":"ikinci`)
	ra.until(t, texts{SMS: "birinci"})
	rb.until(t, texts{SMS: "ikinci"})
	ua.finish(t, textsOf("birinci", "k", "m"), nil)
	ra.ends(t)
	ub.give(t, ` devam`)
	rb.until(t, texts{SMS: "ikinci devam"})
	ub.finish(t, textsOf("ikinci devam", "k", "m"), nil)
	rb.ends(t)
}

// Row 4.
func TestAStreamWithNothingBeingWrittenEndsAtOnce(t *testing.T) {
	t.Parallel()
	s := newSteered(t)
	id, _ := s.ready(t, simpleBrief)
	s.read(t, id).ends(t) // the production that made it ready may still be ending
	for _, n := range []int64{id, id, 999999, 0, -1} {
		r := s.read(t, n)
		if e, _, _ := r.event(t); e != (event{"end", "{}"}) {
			t.Errorf("campaign %d: %+v, want end", n, e)
		}
		if e, _, open := r.event(t); open {
			t.Errorf("campaign %d: after the end %+v", n, e)
		}
	}
	for _, odd := range []string{"abc", "1.5", "99999999999999999999"} {
		refusal(t, odd, s.request("GET", "/api/campaigns/"+odd+"/content", "", nil), 404)
	}
	if n := s.asked.Load(); n != 1 {
		t.Errorf("%d content calls, want 1: reading starts none", n)
	}
}

// Row 5.
func TestAReaderThatDoesNotReadOrLeavesDoesNotHoldTheProduction(t *testing.T) {
	t.Parallel()
	s := newSteered(t)
	id, version := s.ready(t, simpleBrief)
	u := s.writing(t, id, version)

	conn, err := net.Dial("tcp", strings.TrimPrefix(s.url, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.(*net.TCPConn).SetReadBuffer(4096)
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	fmt.Fprintf(conn, "GET /api/campaigns/%d/content HTTP/1.1\r\nHost: x\r\n\r\n", id)
	status, err := bufio.NewReaderSize(conn, 16).ReadString('\n')
	if err != nil || !strings.Contains(status, " 200 ") {
		t.Fatalf("the stream answers %q %v", status, err)
	}
	leaving := s.read(t, id)
	leaving.event(t)

	// Every event has all texts so far: about 8 MB for a reader of each one.
	u.give(t, `{"sms":"s","subject":"k","body":"`)
	leaving.leave()
	start := time.Now()
	for range 2000 {
		u.give(t, "😀")
	}
	u.give(t, `"}`)
	u.finish(t, textsOf("s", "k", strings.Repeat("😀", 2000)), nil)
	if c := s.content(t, id, "ready", "failed", "interrupted"); c.Content.State != "ready" || c.Content.SMS != "s" {
		t.Errorf("got %s", c.Content.State)
	}
	if took := time.Since(start); took > 8*time.Second {
		t.Errorf("the production took %v", took)
	}
}

// Row 6.
func TestAProductionThatBreaksOffEndsTheStreamAndStoresNothing(t *testing.T) {
	t.Parallel()
	half := `{"sms":"yarim","subject":"yar`
	for _, c := range []struct {
		name, state string
		last        func() (string, error)
		tries       int
		stop        bool
	}{
		{"an error", "failed", func() (string, error) { return "", errors.New("broken") }, 1, false},
		{"an answer cut short", "failed", func() (string, error) { return half, nil }, 2, false},
		{"a panic", "failed", func() (string, error) { panic("broken") }, 1, false},
		{"a stop", "interrupted", nil, 1, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newSteered(t)
			id, version := s.ready(t, simpleBrief)
			u := s.writing(t, id, version)
			r := s.read(t, id)
			u.give(t, half)
			r.until(t, texts{"yarim", "yar", ""})
			if c.stop {
				s.jobs.Stop()
			} else {
				u.end(t, c.last)
				for range c.tries - 1 {
					u = s.next(t)
					u.give(t, half)
					u.end(t, c.last)
				}
			}
			r.ends(t)
			got := s.campaign(t, id).Content
			if got.State != c.state || got.SMS != "eski" || got.Subject != "eski" || got.Body != "eski" {
				t.Errorf("got %+v, want %s with the earlier text", got, c.state)
			}
			if row := s.row(t, id); strings.Contains(row, "yar") {
				t.Errorf("a half text is stored: %s", row)
			}
		})
	}
}

// Row 6: without an earlier text there is nothing to approve.
func TestABrokenFirstTextCannotBeApproved(t *testing.T) {
	t.Parallel()
	s := newSteered(t)
	s.exec(t, `INSERT INTO people VALUES
		(1, 'Ada', 'Er', 'Van', 'a@x.example', '+900000000001', true, true, '2025-01-01')`)
	s.hold.Store(true)
	id := s.post(t, simpleBrief)
	u := s.next(t)
	r := s.read(t, id)
	u.give(t, `{"sms":"yarim`)
	r.until(t, texts{SMS: "yarim"})
	u.finish(t, "", errors.New("broken"))
	r.ends(t)
	c := s.campaign(t, id)
	if c.Content.State != "failed" || c.Content.SMS != "" {
		t.Fatalf("got %+v", c.Content)
	}
	path := fmt.Sprintf("/api/campaigns/%d/approval", id)
	p := s.approval(t, id)
	refusal(t, "approval without a text", s.request("POST", path,
		fmt.Sprintf(`{"version":%d,"list":%q,"repeats":[]}`, c.Version, p.List), nil), 409)
	if n := s.messages(t); n != 0 {
		t.Errorf("%d messages", n)
	}
}
