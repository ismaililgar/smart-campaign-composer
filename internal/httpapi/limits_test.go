package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"campaign-composer/internal/httpapi"
	"campaign-composer/internal/llm"
)

// counting is an LLM that counts how often it is asked.
func counting(asked *atomic.Int32) httpapi.LLM {
	return httpapi.LLM{Client: client(func(ctx context.Context, r llm.Request) (llm.Response, error) {
		asked.Add(1)
		return llm.Response{}, llm.ErrNotRecognized
	})}
}

func (s site) stored(t *testing.T) (n int) {
	t.Helper()
	if err := s.owner.QueryRow(context.Background(), "SELECT count(*) FROM campaigns").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Test 31: every route that changes data.
func TestARequestOfAnotherSiteChangesNothing(t *testing.T) {
	var asked atomic.Int32
	s := newSite(t, counting(&asked))
	s.exec(t, "INSERT INTO campaigns (brief, state) VALUES ('old', 'failed')")
	state := func() (attempts int) {
		if err := s.owner.QueryRow(context.Background(), "SELECT sum(attempt) FROM campaigns").Scan(&attempts); err != nil {
			t.Fatal(err)
		}
		return attempts
	}
	send := func(path string, headers map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", path, strings.NewReader(`{"brief":"a brief"}`)) // Host: example.com
		for name, value := range headers {
			req.Header.Set(name, value)
		}
		rec := httptest.NewRecorder()
		s.handler.ServeHTTP(rec, req)
		return rec
	}
	var old int64
	if err := s.owner.QueryRow(context.Background(), "SELECT id FROM campaigns").Scan(&old); err != nil {
		t.Fatal(err)
	}
	paths := []string{"/api/campaigns", "/api/campaigns/" + itoa(old) + "/segment"}

	for name, headers := range map[string]map[string]string{
		"another site":                {"Sec-Fetch-Site": "cross-site", "Origin": "http://evil.example"},
		"another site, old browser":   {"Origin": "http://evil.example"},
		"another port":                {"Sec-Fetch-Site": "same-site", "Origin": "http://example.com:8081"},
		"another port, old browser":   {"Origin": "http://example.com:8081"},
		"an opaque origin":            {"Origin": "null"},
		"an opaque origin, new style": {"Sec-Fetch-Site": "cross-site", "Origin": "null"},
	} {
		for _, path := range paths {
			rec := send(path, headers)
			if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "başka bir siteden") {
				t.Errorf("%s: %s = %d %s, want 403", name, path, rec.Code, rec.Body)
			}
			if s.stored(t) != 1 || state() != 1 {
				t.Fatalf("%s: %s changed the data", name, path)
			}
		}
	}

	for name, headers := range map[string]map[string]string{
		"the app":              {"Sec-Fetch-Site": "same-origin", "Origin": "http://example.com"},
		"the app, old browser": {"Origin": "http://example.com"},
		"not a browser":        {},
	} {
		s.exec(t, "UPDATE campaigns SET state = 'failed' WHERE id = $1", old)
		for i, path := range paths {
			if rec := send(path, headers); rec.Code != []int{201, 202}[i] {
				t.Errorf("%s: %s = %d %s", name, path, rec.Code, rec.Body)
			}
		}
	}
}

// Test 32.
func TestTheLimitsOfABrief(t *testing.T) {
	var asked atomic.Int32
	s := newSite(t, counting(&asked))
	body := func(brief string) string {
		var b strings.Builder
		e := json.NewEncoder(&b)
		e.SetEscapeHTML(false)
		if err := e.Encode(map[string]string{"brief": brief}); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	const (
		tooLong = "Brief en fazla 2.000 karakter olabilir."
		empty   = "Brief boş olamaz."
		tooBig  = "İstek çok büyük."
		unread  = "İstek okunamadı."
		nul     = "Brief geçersiz bir karakter içeriyor."
	)
	for name, c := range map[string]struct {
		body    string
		status  int
		message string
	}{
		"2001 Turkish letters": {body(strings.Repeat("ğ", 2001)), 400, tooLong},
		"2001 emoji":           {body(strings.Repeat("🎉", 2001)), 400, tooLong},
		"2001 letters":         {body(strings.Repeat("a", 2001)), 400, tooLong},
		"empty":                {body(""), 400, empty},
		"only spaces":          {body("  \n\t\u00a0 "), 400, empty},
		"no brief":             {`{}`, 400, empty},
		"null":                 {`{"brief":null}`, 400, empty},
		"a NUL":                {body("a\x00b"), 400, nul},
		"a body above 16 KB":   {body(strings.Repeat("a", 17_000)), 413, tooBig},
		"padding above 16 KB":  {body("a") + strings.Repeat(" ", 17_000), 413, tooBig},
		"not JSON":             {"brief=a", 400, unread},
		"nothing":              {"", 400, unread},
		"a number":             {`{"brief":5}`, 400, unread},
		"two values":           {body("a") + body("b"), 400, unread},
		"another key":          {`{"brief":"a","send":true}`, 400, unread},
		"a list":               {`["a"]`, 400, unread},
	} {
		var got struct{ Error string }
		rec := httptest.NewRecorder()
		s.handler.ServeHTTP(rec, httptest.NewRequest("POST", "/api/campaigns", strings.NewReader(c.body)))
		json.Unmarshal(rec.Body.Bytes(), &got)
		if rec.Code != c.status || got.Error != c.message {
			t.Errorf("%s: %d %q, want %d %q", name, rec.Code, got.Error, c.status, c.message)
		}
	}
	if n := s.stored(t); n != 0 {
		t.Errorf("%d campaigns are stored", n)
	}

	for _, brief := range []string{strings.Repeat("ğ", 2000), strings.Repeat("🎉", 2000), "a"} {
		c := s.settled(t, s.post(t, brief))
		if c.Brief != brief {
			t.Errorf("stored %d bytes of %d", len(c.Brief), len(brief))
		}
	}
	s.jobs.Stop()
	if n := asked.Load(); n != 3 {
		t.Errorf("the LLM was asked %d times, want only for the 3 accepted briefs", n)
	}
}

// Test 34.
func TestACountThatTimesOut(t *testing.T) {
	s := newSite(t, httpapi.LLM{})
	s.exec(t, `INSERT INTO campaigns (brief, state, rule) VALUES ('a brief', 'ready', '{"version":1,"everyone":true}')`)
	var id int64
	ctx := context.Background()
	if err := s.owner.QueryRow(ctx, "SELECT id FROM campaigns").Scan(&id); err != nil {
		t.Fatal(err)
	}
	lock, err := s.owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lock.Rollback(ctx) })
	if _, err := lock.Exec(ctx, "LOCK TABLE people IN ACCESS EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}

	// The browser gives up much later than the count has to.
	patient, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	start := time.Now()
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, httptest.NewRequestWithContext(patient, "GET", "/api/campaigns/"+itoa(id)+"/recipients", nil))
	if rec.Code != 500 || strings.TrimSpace(rec.Body.String()) != `{"error":"Kişi sayısı hesaplanamadı."}` {
		t.Errorf("got %d %s", rec.Code, rec.Body)
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("answered after %v, want about 5 s", took)
	}
	if c := s.get(t, id); c.State != "ready" || c.Conditions == nil || c.Conditions.Text != "Herkes" {
		t.Errorf("the campaign: %+v", c)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
