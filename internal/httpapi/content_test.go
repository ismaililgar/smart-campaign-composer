package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/httpapi"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/mockllm"
)

const simpleBrief = "Herkese %30 indirim gönder"

type contentShown struct {
	State    string   `json:"state"`
	Problem  string   `json:"problem"`
	SMS      string   `json:"sms"`
	Subject  string   `json:"subject"`
	Body     string   `json:"body"`
	Warnings []string `json:"warnings"`
}

type produced struct {
	State    string `json:"state"`
	Version  int    `json:"version"`
	Channels *struct {
		SMS   bool `json:"sms"`
		Email bool `json:"email"`
	} `json:"channels"`
	Content  *contentShown `json:"content"`
	Approved *struct {
		ApprovedAt time.Time `json:"approved_at"`
		SMS        int       `json:"sms"`
		Email      int       `json:"email"`
	} `json:"approved"`
}

// jsonOf writes a text answer of the content call.
func textsOf(sms, subject, body string) string {
	answer, _ := json.Marshal(map[string]string{"sms": sms, "subject": subject, "body": body})
	return string(answer)
}

// writer is an LLM whose segment is everyone and whose content calls are told to
// content, which gets the number of the call.
func writer(contentCalls *atomic.Int32, content func(ctx context.Context, n int, r llm.Request) (string, error)) httpapi.LLM {
	everyone := calls(composer.ProposeSegment, `{"everyone":true,"items":[]}`)
	return httpapi.LLM{Client: client(func(ctx context.Context, r llm.Request) (llm.Response, error) {
		if r.Output == nil {
			return everyone(ctx, r)
		}
		n := int(contentCalls.Add(1))
		text, err := content(ctx, n, r)
		return llm.Response{Text: text}, err
	})}
}

// numbered writes texts that say which call wrote them.
func numbered(n int) string {
	word := strings.Repeat("a", n)
	return textsOf("sms "+word, "konu "+word, "metin "+word)
}

func (s site) campaign(t *testing.T, id int64) produced {
	t.Helper()
	var c produced
	s.send(t, "GET", fmt.Sprintf("/api/campaigns/%d", id), "", 200, &c)
	return c
}

// content waits until the campaign's content is in one of states.
func (s site) content(t *testing.T, id int64, states ...string) produced {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		c := s.campaign(t, id)
		if c.Content != nil && slices.Contains(states, c.Content.State) {
			return c
		}
		if time.Now().After(deadline) {
			got := "no content"
			if c.Content != nil {
				got = c.Content.State
			}
			t.Fatalf("campaign %d (%s) has %s, want one of %v", id, c.State, got, states)
		}
	}
}

// post sends a request without failing the test, for requests at the same time.
func (s site) request(method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	for name, value := range headers {
		r.Header.Set(name, value)
	}
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, r)
	return rec
}

// row is a campaign as stored, with all its columns.
func (s site) row(t *testing.T, id int64) (row string) {
	t.Helper()
	err := s.owner.QueryRow(context.Background(),
		"SELECT to_jsonb(c)::text FROM campaigns c WHERE id = $1", id).Scan(&row)
	if err != nil {
		t.Fatal(err)
	}
	return row
}

// again asks for the content to be produced again and returns the status.
func (s site) again(id int64, version int) *httptest.ResponseRecorder {
	return s.request("POST", fmt.Sprintf("/api/campaigns/%d/content", id), fmt.Sprintf(`{"version":%d}`, version), nil)
}

func (s site) produceAgain(t *testing.T, id int64, version int) {
	t.Helper()
	rec := s.again(id, version)
	if rec.Code != 202 || strings.TrimSpace(rec.Body.String()) != fmt.Sprintf(`{"id":%d}`, id) {
		t.Fatalf("produce again: %d %s, want 202 with the id", rec.Code, rec.Body)
	}
}

// refusal fails unless rec has status want and a text for the screen.
func refusal(t *testing.T, what string, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	var body struct{ Error string }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); rec.Code != want || err != nil || body.Error == "" {
		t.Errorf("%s: %d %s, want %d with a text", what, rec.Code, rec.Body, want)
	}
}

// Row 28.
func TestTheContentIsProducedWhenTheSegmentIsReady(t *testing.T) {
	var asked atomic.Int32
	left := make(chan time.Duration, 1)
	s := newSite(t, writer(&asked, func(ctx context.Context, n int, _ llm.Request) (string, error) {
		if deadline, ok := ctx.Deadline(); ok {
			left <- time.Until(deadline)
		} else {
			left <- 0
		}
		return textsOf(" %30 indirim ", "%30 indirim", "Merhaba {{first_name}},\n%30 indirim"), nil
	}))
	id := s.post(t, simpleBrief)
	c := s.content(t, id, "ready", "failed")
	want := contentShown{State: "ready", SMS: " %30 indirim ", Subject: "%30 indirim",
		Body: "Merhaba {{first_name}},\n%30 indirim"}
	got := *c.Content
	got.Warnings = nil
	if got.State != want.State || got.Problem != "" || got.SMS != want.SMS || got.Subject != want.Subject ||
		got.Body != want.Body {
		t.Errorf("content %+v, want %+v", got, want)
	}
	if c.Version != 3 || c.Channels == nil || !c.Channels.SMS || !c.Channels.Email || c.Approved != nil {
		t.Errorf("got %+v, want version 3 with both channels, not approved", c)
	}
	if body := s.send(t, "GET", fmt.Sprintf("/api/campaigns/%d", id), "", 200, nil); !strings.Contains(body, `"warnings":[]`) {
		t.Errorf("without warnings: %s", body)
	}
	if d := <-left; d <= 50*time.Second || d > 60*time.Second {
		t.Errorf("the content call has %v, want at most 60 s and about that", d)
	}
	s.jobs.Stop()
	if n := asked.Load(); n != 1 {
		t.Errorf("%d content calls, want 1", n)
	}
}

// Row 28: the mock the process has, from the brief to the text.
func TestTheExampleBriefGetsItsContentFromTheMock(t *testing.T) {
	s := newSite(t, httpapi.LLM{Client: mockllm.New()})
	c := s.content(t, s.post(t, mockllm.Examples[0]), "ready", "failed")
	if c.Content.State != "ready" || !strings.Contains(c.Content.SMS, "%30") || c.Content.Subject == "" ||
		!strings.Contains(c.Content.Body, "%30") {
		t.Errorf("content %+v", c.Content)
	}
}

// Row 28.
func TestNoContentCallWithoutAReadySegment(t *testing.T) {
	answer := func(tool, input string) func() (llm.Response, error) {
		return func() (llm.Response, error) {
			return llm.Response{Calls: []llm.ToolCall{{ID: "1", Name: tool, Input: json.RawMessage(input)}}}, nil
		}
	}
	for name, segment := range map[string]func() (llm.Response, error){
		"question":       answer(composer.AskClarification, `{"questions":[{"kind":"no_audience","phrase":null,"options":["A","B"]}]}`),
		"unsupported":    answer(composer.ReportUnsupported, `{"phrase":"brief"}`),
		"not_recognized": func() (llm.Response, error) { return llm.Response{}, llm.ErrNotRecognized },
		"failed":         func() (llm.Response, error) { return llm.Response{}, errors.New("no answer") },
		"no valid rule":  answer(composer.ProposeSegment, `{}`),
	} {
		t.Run(name, func(t *testing.T) {
			var contentCalls atomic.Int32
			s := newSite(t, httpapi.LLM{Client: client(func(_ context.Context, r llm.Request) (llm.Response, error) {
				if r.Output != nil {
					contentCalls.Add(1)
				}
				return segment()
			})})
			id := s.post(t, "a brief")
			state := s.settled(t, id).State
			s.jobs.Stop() // waits for whatever was started
			body := s.send(t, "GET", fmt.Sprintf("/api/campaigns/%d", id), "", 200, nil)
			for _, key := range []string{`"version"`, `"channels"`, `"content"`, `"approved"`} {
				if strings.Contains(body, key) {
					t.Errorf("%s: %s in %s", state, key, body)
				}
			}
			var claimed bool
			err := s.owner.QueryRow(context.Background(),
				"SELECT content_attempt <> 0 OR version <> 1 FROM campaigns").Scan(&claimed)
			if err != nil || claimed || contentCalls.Load() != 0 {
				t.Errorf("%s: %d content calls, claimed %v, %v", state, contentCalls.Load(), claimed, err)
			}
			refusal(t, "content of a campaign without segment", s.again(id, 1), 409)
		})
	}
}

// held is a content call that waits to be released.
type heldCalls struct {
	entered chan int
	release chan struct{}
	asked   atomic.Int32
}

// holding writes numbered texts, holding every call after the first free ones.
func holding(free int) (*heldCalls, httpapi.LLM) {
	h := &heldCalls{entered: make(chan int, 100), release: make(chan struct{}, 100)}
	return h, writer(&h.asked, func(ctx context.Context, n int, _ llm.Request) (string, error) {
		if n > free {
			h.entered <- n
			select {
			case <-h.release:
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}
		return numbered(n), nil
	})
}

func (h *heldCalls) wait(t *testing.T) {
	t.Helper()
	select {
	case <-h.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the LLM was not asked for content")
	}
}

// Row 29.
func TestProduceAgainTwiceInARowMakesOneCall(t *testing.T) {
	h, model := holding(1)
	s := newSite(t, model)
	id := s.post(t, simpleBrief)
	first := s.content(t, id, "ready")

	s.produceAgain(t, id, first.Version)
	h.wait(t)
	refusal(t, "the same request again while it runs", s.again(id, first.Version), 409)
	running := s.campaign(t, id)
	refusal(t, "the running version", s.again(id, running.Version), 409)
	if running.Content.State != "running" || running.Content.SMS != "sms a" || running.Version != first.Version+1 {
		t.Errorf("while it runs: %+v version %d, want the earlier text", running.Content, running.Version)
	}
	h.release <- struct{}{}
	second := s.content(t, id, "ready")
	if second.Content.SMS != "sms aa" {
		t.Errorf("got %+v, want the new text", second.Content)
	}
	// As after a lost answer: the request arrives once more when all is done.
	refusal(t, "the same request after the production", s.again(id, first.Version), 409)
	s.jobs.Stop()
	if n := h.asked.Load(); n != 2 {
		t.Errorf("%d content calls, want 2: the first and one more", n)
	}
}

// Row 29.
func TestProduceAgainManyTimesAtOnceMakesOneCall(t *testing.T) {
	h, model := holding(1)
	s := newSite(t, model)
	id := s.post(t, simpleBrief)
	version := s.content(t, id, "ready").Version

	ctx := context.Background()
	lock, err := s.owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback(ctx)
	if _, err := lock.Exec(ctx, "SELECT 1 FROM campaigns FOR UPDATE"); err != nil {
		t.Fatal(err)
	}
	const n = 20
	var statuses [n]int
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { statuses[i] = s.again(id, version).Code })
	}
	// The pool has at least 4 connections.
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		var waiting int
		err := s.owner.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting)
		if err != nil {
			t.Fatal(err)
		}
		if waiting >= 4 {
			break
		}
		if time.Now().After(deadline) {
			t.Errorf("%d requests are waiting, want at least 4", waiting)
			break
		}
	}
	if err := lock.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	want := slices.Repeat([]int{409}, n)
	want[0] = 202
	slices.Sort(statuses[:])
	slices.Sort(want)
	if !slices.Equal(statuses[:], want) {
		t.Fatalf("statuses %v, want one 202 and the rest 409", statuses)
	}
	h.wait(t)
	h.release <- struct{}{}
	s.content(t, id, "ready")
	s.jobs.Stop()
	if n := h.asked.Load(); n != 2 {
		t.Errorf("%d content calls, want 2", n)
	}
}

// Row 30.
func TestCampaignsAtTheSameTimeGetTheirOwnText(t *testing.T) {
	const n = 48
	var asked atomic.Int32
	all := make(chan struct{}) // closed when every content call has arrived
	percent := regexp.MustCompile(`%(\d+)`)
	model := writer(&asked, func(ctx context.Context, k int, r llm.Request) (string, error) {
		if k == n {
			close(all)
		}
		select {
		case <-all:
		case <-time.After(8 * time.Second):
			return "", fmt.Errorf("only %d of %d content calls at the same time", k, n)
		}
		var message struct{ Brief string }
		if err := json.Unmarshal([]byte(r.Messages[0].Text), &message); err != nil {
			return "", err
		}
		discount := percent.FindString(message.Brief)
		return textsOf(discount+" sms", discount+" konu", discount+" metin"), nil
	})
	model.AtOnce = n
	s := newSite(t, model)
	var ids [n]int64
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { ids[i] = s.post(t, fmt.Sprintf("Herkese %%%d indirim gönder", i+1)) })
	}
	wg.Wait()
	if t.Failed() {
		t.FailNow()
	}
	for i := range n {
		c := s.content(t, ids[i], "ready", "failed")
		discount := fmt.Sprintf("%%%d", i+1)
		if c.Content.SMS != discount+" sms" || c.Content.Subject != discount+" konu" || c.Content.Body != discount+" metin" {
			t.Errorf("campaign of %s: %+v", discount, c.Content)
		}
	}
}

// Row 31: a panic.
func TestAPanicInTheContentCallLeavesTheEarlierText(t *testing.T) {
	var asked atomic.Int32
	s := newSite(t, writer(&asked, func(_ context.Context, n int, _ llm.Request) (string, error) {
		if n == 2 {
			panic("the LLM code is broken")
		}
		return numbered(n), nil
	}))
	id := s.post(t, simpleBrief)
	first := s.content(t, id, "ready")
	s.produceAgain(t, id, first.Version)
	broken := s.content(t, id, "failed", "interrupted")
	if broken.Content.SMS != "sms a" || broken.Content.Body != "metin a" {
		t.Errorf("after the panic: %+v", broken.Content)
	}
	s.produceAgain(t, id, broken.Version)
	for deadline := time.Now().Add(10 * time.Second); s.campaign(t, id).Content.SMS != "sms aaa"; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("got %+v, want a third text", s.campaign(t, id).Content)
		}
	}
}

// Row 31: a stop of the preparations.
func TestAStopEndsTheProductionAtOnce(t *testing.T) {
	h, model := holding(1)
	s := newSite(t, model)
	id := s.post(t, simpleBrief)
	first := s.content(t, id, "ready")
	s.produceAgain(t, id, first.Version)
	h.wait(t)
	s.jobs.Stop()
	c := s.campaign(t, id)
	if c.Content.State != "interrupted" || c.Content.SMS != "sms a" {
		t.Errorf("got %+v, want interrupted with the earlier text", c.Content)
	}
}

// Row 32.
func TestABadRequestForContentOrChannelsChangesNothing(t *testing.T) {
	var asked atomic.Int32
	s := newSite(t, writer(&asked, func(_ context.Context, n int, _ llm.Request) (string, error) { return numbered(n), nil }))
	id := s.post(t, simpleBrief)
	v := s.content(t, id, "ready").Version
	before := s.row(t, id)
	content, channels := fmt.Sprintf("/api/campaigns/%d/content", id), fmt.Sprintf("/api/campaigns/%d/channels", id)
	goodContent := fmt.Sprintf(`{"version":%d}`, v)
	goodChannels := fmt.Sprintf(`{"version":%d,"sms":true,"email":false}`, v)
	padded := func(body string, size int) string { return body + strings.Repeat(" ", size-len(body)) }

	bad := func(method, path, body string, want int, headers map[string]string) {
		t.Helper()
		short := body
		if len(short) > 80 {
			short = short[:80]
		}
		refusal(t, method+" "+path+" "+short, s.request(method, path, body, headers), want)
		if s.row(t, id) != before {
			t.Fatalf("%s %s %s: the campaign changed", method, path, short)
		}
	}
	for _, body := range []string{"", " ", "{", "x", "null", "[]", `"1"`, "1", "{}", `{"version":null}`,
		`{"version":"%d"}`, `{"version":0}`, `{"version":-1}`, `{"version":1.5}`, `{"version":99999999999999999999}`,
		`{"version":%d,"other":1}`, `{"version":%d}{}`, `{"version":%d} x`} {
		bad("POST", content, strings.ReplaceAll(body, "%d", fmt.Sprint(v)), 400, nil)
	}
	for _, body := range []string{"", "{", "null", "[]", "{}", `{"sms":true,"email":false}`,
		`{"version":%d,"sms":true}`, `{"version":%d,"email":true}`, `{"version":0,"sms":true,"email":false}`,
		`{"version":-1,"sms":true,"email":false}`, `{"version":%d,"sms":null,"email":true}`,
		`{"version":%d,"sms":"true","email":false}`, `{"version":%d,"sms":1,"email":false}`,
		`{"version":%d,"sms":true,"email":false,"push":true}`, `{"version":%d,"sms":true,"email":false}{}`} {
		bad("PUT", channels, strings.ReplaceAll(body, "%d", fmt.Sprint(v)), 400, nil)
	}
	bad("POST", content, padded(goodContent, 16<<10+1), 413, nil)
	bad("PUT", channels, padded(goodChannels, 16<<10+1), 413, nil)
	for _, unknown := range []string{"999", "abc", "99999999999999999999"} {
		bad("POST", "/api/campaigns/"+unknown+"/content", goodContent, 404, nil)
		bad("PUT", "/api/campaigns/"+unknown+"/channels", goodChannels, 404, nil)
	}
	for _, headers := range []map[string]string{
		{"Sec-Fetch-Site": "cross-site"}, {"Sec-Fetch-Site": "same-site"}, {"Origin": "https://evil.example"},
	} {
		bad("POST", content, goodContent, 403, headers)
		bad("PUT", channels, goodChannels, 403, headers)
	}
	// What the store refuses.
	bad("POST", content, fmt.Sprintf(`{"version":%d}`, v-1), 409, nil)
	bad("PUT", channels, fmt.Sprintf(`{"version":%d,"sms":true,"email":false}`, v-1), 409, nil)
	bad("PUT", channels, fmt.Sprintf(`{"version":%d,"sms":false,"email":false}`, v), 409, nil)

	// A body of exactly 16 KB is read.
	var c produced
	s.send(t, "PUT", channels, padded(goodChannels, 16<<10), 200, &c)
	if c.Channels == nil || !c.Channels.SMS || c.Channels.Email || c.Version != v+1 || c.Content == nil {
		t.Errorf("the answer to a choice of channels: %+v, want the campaign", c)
	}
	s.produceAgain(t, id, v+1)
	s.jobs.Stop()
	if n := asked.Load(); n != 2 {
		t.Errorf("%d content calls, want 2", n)
	}
}

// Row 33.
func TestSQLAndHTMLInABriefAndItsTextsStayText(t *testing.T) {
	texts := []string{
		`'); drop table campaigns; --`,
		`' or 'a'='a`,
		`$$; delete from messages; $$`,
		`"; update people set sms_permission = true; --`,
		`<img src=x onerror=alert()>`,
		`<b>kalın</b> &amp; {{first_name}}`,
	}
	for _, text := range texts {
		var asked atomic.Int32
		model := writer(&asked, func(context.Context, int, llm.Request) (string, error) {
			return textsOf(text, text, text), nil
		})
		s := withPeople(t, model)
		id := s.post(t, text)
		c := s.content(t, id, "ready", "failed")
		if c.Content.State != "ready" || c.Content.SMS != text || c.Content.Subject != text || c.Content.Body != text {
			t.Errorf("%q: %+v", text, c.Content)
		}
		var brief, sms, subject, body string
		err := s.owner.QueryRow(context.Background(), `SELECT brief, sms_text, email_subject, email_body
			FROM campaigns WHERE id = $1`, id).Scan(&brief, &sms, &subject, &body)
		if err != nil || brief != text || sms != text || subject != text || body != text {
			t.Errorf("%q stored as %q %q %q %q, %v", text, brief, sms, subject, body, err)
		}
		s.untouched(t, 1)
		if got := s.get(t, id); got.Brief != text {
			t.Errorf("brief %q, want %q", got.Brief, text)
		}
	}
}
