package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/httpapi"
	"campaign-composer/internal/llm"
)

type fields = map[string]any

func typed(sms, subject, body string) fields {
	return fields{"sms": sms, "subject": subject, "body": body}
}

// save sends a PUT of the texts with this version.
func (s site) save(id int64, version int, texts fields) *httptest.ResponseRecorder {
	body := maps.Clone(texts)
	body["version"] = version
	raw, _ := json.Marshal(body)
	return s.request("PUT", fmt.Sprintf("/api/campaigns/%d/texts", id), string(raw), nil)
}

type savedShown struct {
	Version int
	Content struct {
		State, Problem, SMS, Subject, Body string
		Warnings                           []string
		Typed                              bool
	}
}

func (s site) saved(t *testing.T, id int64, version int, texts fields) (c savedShown) {
	t.Helper()
	rec := s.save(id, version, texts)
	if err := json.Unmarshal(rec.Body.Bytes(), &c); rec.Code != 200 || err != nil {
		t.Fatalf("save: %d %s, want 200 with the campaign", rec.Code, rec.Body)
	}
	return c
}

func (s site) typedNow(t *testing.T, id int64) (c savedShown) {
	t.Helper()
	s.send(t, "GET", fmt.Sprintf("/api/campaigns/%d", id), "", 200, &c)
	return c
}

// Rows 8 and 10.
func TestASavedTextIsStoredAsTypedAndARepeatChangesNothing(t *testing.T) {
	s := withPeople(t, fixedTexts("metin"))
	id, v := s.ready(t, "Herkese indirim gönder")
	texts := typed("  Merhaba ❤️ ", " konu ", " Sayın {{first_name}},\r\n\n{{city}} ")
	rec := s.save(id, v, texts)
	if get := s.send(t, "GET", fmt.Sprintf("/api/campaigns/%d", id), "", 200, nil); rec.Code != 200 || rec.Body.String() != get {
		t.Fatalf("save: %d %s, want 200 and %s", rec.Code, rec.Body, get)
	}
	c := s.typedNow(t, id)
	got := c.Content
	if c.Version != v+1 || got.State != "ready" || got.Problem != "" || !got.Typed ||
		got.SMS != texts["sms"] || got.Subject != texts["subject"] || got.Body != texts["body"] {
		t.Errorf("saved: %+v", c)
	}
	if c = s.saved(t, id, v+1, texts); c.Version != v+2 {
		t.Errorf("equal text with the current version: version %d, want %d", c.Version, v+2)
	}
	before := s.row(t, id)
	// The answer was lost: the same request comes again.
	if c = s.saved(t, id, v+1, texts); c.Version != v+2 || s.row(t, id) != before {
		t.Errorf("repeat: %+v", c)
	}
	refusal(t, "old version", s.save(id, v+1, typed("x", "y", "z")), 409)
	refusal(t, "future version", s.save(id, v+9, typed("x", "y", "z")), 409)
	if s.row(t, id) != before {
		t.Fatal("a refused save changed the campaign")
	}
	// Somebody else stored another text: the first request is no repeat any more.
	s.saved(t, id, v+2, typed("x", "y", "z"))
	before = s.row(t, id)
	refusal(t, "after another save", s.save(id, v+1, texts), 409)

	p := s.approval(t, id)
	s.send(t, "POST", fmt.Sprintf("/api/campaigns/%d/approval", id),
		fmt.Sprintf(`{"version":%d,"list":%q,"repeats":[]}`, v+3, p.List), 200, nil)
	before = s.row(t, id)
	s.saved(t, id, v+2, typed("x", "y", "z"))
	refusal(t, "approved", s.save(id, v+3, texts), 409)
	if s.row(t, id) != before {
		t.Error("the approved campaign changed")
	}
}

// Rows 8 and 10: many at once.
func TestSavesAtTheSameTime(t *testing.T) {
	s := newSite(t, fixedTexts("metin"))
	for name, c := range map[string]struct {
		different bool
		ok        int
	}{"different": {true, 1}, "the same": {false, 20}} {
		id, v := s.ready(t, "Herkese indirim gönder")
		ctx := context.Background()
		lock, err := s.owner.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := lock.Exec(ctx, "SELECT 1 FROM campaigns FOR UPDATE"); err != nil {
			t.Fatal(err)
		}
		var statuses [20]int
		var wg sync.WaitGroup
		for i := range statuses {
			sms := "aynı"
			if c.different {
				sms = strings.Repeat("a", i+1)
			}
			wg.Go(func() { statuses[i] = s.save(id, v, typed(sms, "konu", "metin")).Code })
		}
		time.Sleep(300 * time.Millisecond) // the requests meet at the lock
		if err := lock.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		wg.Wait()
		ok := 0
		for _, status := range statuses {
			if status == 200 {
				ok++
			} else if status != 409 {
				t.Errorf("%s: status %d", name, status)
			}
		}
		if now := s.campaign(t, id).Version; ok != c.ok || now != v+1 {
			t.Errorf("%s: %d of 20 succeeded, version %d; want %d and %d", name, ok, now, c.ok, v+1)
		}
	}
}

// Row 9.
func TestNoSaveWhileWrittenOrWithoutASegment(t *testing.T) {
	h, model := holding(1)
	s := newSite(t, model)
	id, v := s.ready(t, "Herkese indirim gönder")
	s.produceAgain(t, id, v)
	h.wait(t)
	before := s.row(t, id)
	stored := typed("sms a", "konu a", "metin a")
	refusal(t, "while written", s.save(id, v+1, typed("x", "y", "z")), 409)
	refusal(t, "while written, equal", s.save(id, v+1, stored), 409)
	refusal(t, "while written, equal, old version", s.save(id, v, stored), 409)
	if s.row(t, id) != before {
		t.Error("the campaign changed")
	}
	h.release <- struct{}{}

	q := newSite(t, httpapi.LLM{Client: calls(composer.AskClarification,
		`{"questions":[{"kind":"no_audience","phrase":null,"options":["A","B"]}]}`)})
	other := q.post(t, "a brief")
	q.settled(t, other)
	before = q.row(t, other)
	refusal(t, "segment not ready", q.save(other, 1, typed("x", "y", "z")), 409)
	for _, unknown := range []string{"999", "abc", "99999999999999999999"} {
		refusal(t, unknown, q.request("PUT", "/api/campaigns/"+unknown+"/texts",
			`{"version":1,"sms":"a","subject":"b","body":"c"}`, nil), 404)
	}
	if q.row(t, other) != before {
		t.Error("the campaign changed")
	}
}

// Row 11.
func TestABadTextIsRefusedAndNeitherStoredNorLogged(t *testing.T) {
	s := newSite(t, fixedTexts("metin"))
	id, v := s.ready(t, "Herkese indirim gönder")
	before := s.row(t, id)
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	path := fmt.Sprintf("/api/campaigns/%d/texts", id)
	const mark = "zqmarker"
	bad := func(what, body string, secret string) {
		t.Helper()
		logged.Reset()
		rec := s.request("PUT", path, body, nil)
		refusal(t, what, rec, 400)
		if s.row(t, id) != before {
			t.Fatalf("%s: stored", what)
		}
		if strings.Contains(logged.String(), mark) {
			t.Errorf("%s: logged %q", what, logged.String())
		}
		if secret != "" && (strings.Contains(logged.String(), secret) || strings.Contains(rec.Body.String(), secret) ||
			len(s.holds(t, secret)) != 0) {
			t.Errorf("%s: the secret is in the log, the answer or the database", what)
		}
	}
	// raw is the body with value, written as JSON, in field.
	raw := func(field, value string) string {
		all := map[string]json.RawMessage{"version": json.RawMessage(fmt.Sprint(v)),
			"sms": []byte(`"a"`), "subject": []byte(`"b"`), "body": []byte(`"c"`)}
		all[field] = json.RawMessage(value)
		parts := []string{}
		for k, x := range all {
			if len(x) > 0 {
				parts = append(parts, fmt.Sprintf("%q:%s", k, x))
			}
		}
		slices.Sort(parts)
		return "{" + strings.Join(parts, ",") + "}"
	}
	for _, field := range []string{"sms", "subject", "body"} {
		bad(field+" missing", raw(field, ""), "")
		for name, value := range map[string]string{
			"empty": `""`, "spaces": `"   "`, "invisible": `"\u200b\u2800 "`, "null": `null`, "number": `1`,
			"array": `["a"]`, "4001": `"` + mark + strings.Repeat("ş", 3993) + `"`,
			"unknown variable": `"zqmarker {{ad}}"`, "spaced variable": `"zqmarker {{ first_name }}"`,
			"half variable": `"zqmarker {{first_name}"`, "NUL": `"zqmarker\u0000"`, "U+202E": `"zqmarker\u202e"`,
			"U+200B": `"zqmarker\u200b"`, "U+FFFD": `"zqmarker\ufffd"`, "lone surrogate": `"zqmarker\ud800"`,
		} {
			bad(field+" "+name, raw(field, value), "")
		}
		if field != "body" {
			for _, value := range []string{`"zqmarker\nb"`, `"zqmarker\rb"`, `"zqmarker\tb"`} {
				bad(field+" "+value, raw(field, value), "")
			}
		}
		for _, secret := range []string{"sk-ant-api03-AbCdEfGhIjKlMnOpQrStUvWx", "4111 1111 1111 1111", "4111-1111-1111-1111"} {
			bad(field+" secret", raw(field, `"zqmarker `+secret+`"`), secret)
		}
	}
	for _, body := range []string{"", "{", "null", "[]", "{}", fmt.Sprintf(`{"version":%d}`, v),
		raw("version", ""), raw("version", "0"), raw("version", "-1"), raw("version", "null"),
		raw("version", `"1"`), raw("version", "1.5"), raw("push", "true"), raw("sms", `"a"`) + "{}",
	} {
		bad(body, body, "")
	}
	for _, headers := range []map[string]string{{"Sec-Fetch-Site": "cross-site"}, {"Origin": "https://evil.example"}} {
		refusal(t, "another site", s.request("PUT", path, raw("sms", `"a"`), headers), 403)
	}

	long := strings.Repeat("ş", 4000)
	if c := s.saved(t, id, v, typed("a", "b", long)); c.Content.Body != long {
		t.Error("4,000 letters in the body are not stored")
	}
	if c := s.saved(t, id, v+1, typed(long, long, long)); c.Content.SMS != long || c.Content.Subject != long {
		t.Error("4,000 letters in every field are not stored")
	}
}

// Row 11: a channel that is off.
func TestOnlyTheTextsOfTheChannelsThatAreOnAreTaken(t *testing.T) {
	s := newSite(t, fixedTexts("metin"))
	id, v := s.ready(t, "Herkese indirim gönder")
	for i, c := range []struct {
		on        string
		good, bad fields
	}{
		{`"sms":true,"email":false`, fields{"sms": "yeni"}, fields{"sms": "yeni", "subject": "x"}},
		{`"sms":false,"email":true`, fields{"subject": "k", "body": "m"}, fields{"subject": "k", "body": "m", "sms": "x"}},
	} {
		s.send(t, "PUT", fmt.Sprintf("/api/campaigns/%d/channels", id),
			fmt.Sprintf(`{"version":%d,%s}`, v+2*i, c.on), 200, nil)
		before := s.row(t, id)
		refusal(t, "a text of a channel that is off", s.save(id, v+2*i+1, c.bad), 400)
		if s.row(t, id) != before {
			t.Fatal("stored")
		}
		s.saved(t, id, v+2*i+1, c.good)
	}
	got := s.typedNow(t, id).Content
	if got.SMS != "yeni" || got.Subject != "k" || got.Body != "m" {
		t.Errorf("stored %+v", got)
	}
}

// Row 12.
func TestPiecesThatAreNotInTheBriefWarn(t *testing.T) {
	s := newSite(t, fixedTexts("metin"))
	plain, v := s.ready(t, "Herkese indirim gönder")
	with, w := s.ready(t, "Herkese %40 indirim ve 100 TL çek gönder, 77 kişi kazanır. Kod: YAZ50, adres shop.com")
	for _, piece := range []string{"%40", "100 TL", "77", "shop.com", "YAZ50"} {
		for _, field := range []string{"sms", "subject", "body"} {
			texts := typed("merhaba", "merhaba", "merhaba")
			texts[field] = "Sizin için " + piece + " burada"
			warned := func(c savedShown) (n int) {
				for _, warning := range c.Content.Warnings {
					if strings.Contains(warning, piece) && !strings.Contains(warning, "bu metinde yok") {
						n++
					}
				}
				return n
			}
			c := s.saved(t, plain, v, texts)
			v = c.Version
			if warned(c) != 1 {
				t.Errorf("%s in %s, not in the brief: warnings %q, want one", piece, field, c.Content.Warnings)
			}
			c = s.saved(t, with, w, texts)
			w = c.Version
			if warned(c) != 0 {
				t.Errorf("%s in %s, in the brief: warnings %q", piece, field, c.Content.Warnings)
			}
		}
	}
	const sql = `'); drop table campaigns; -- <img src=x onerror=alert()> &amp;`
	c := s.saved(t, plain, v, typed(sql, sql, sql))
	if c.Content.SMS != sql || c.Content.Subject != sql || c.Content.Body != sql || s.campaign(t, plain).Version != v+1 {
		t.Errorf("SQL and HTML: %+v", c.Content)
	}
}

// Row 13.
func TestTypedSaysWhoWroteTheTexts(t *testing.T) {
	var asked atomic.Int32
	s := newSite(t, writer(&asked, func(_ context.Context, n int, _ llm.Request) (string, error) {
		if n == 2 {
			return "", errors.New("no answer")
		}
		return numbered(n), nil
	}))
	id, v := s.ready(t, "Herkese indirim gönder")
	if s.typedNow(t, id).Content.Typed {
		t.Error("typed after a production")
	}
	s.saved(t, id, v, typed("elle", "elle", "elle"))
	s.produceAgain(t, id, v+1)
	s.content(t, id, "failed")
	if c := s.typedNow(t, id); !c.Content.Typed || c.Content.SMS != "elle" {
		t.Errorf("after a failed production: %+v", c.Content)
	}
	s.produceAgain(t, id, s.campaign(t, id).Version)
	s.content(t, id, "ready")
	if c := s.typedNow(t, id); c.Content.Typed || c.Content.SMS != "sms aaa" {
		t.Errorf("after a production: %+v", c.Content)
	}
	for state, set := range map[string]string{
		"none":        "sms_text = '', email_subject = '', email_body = '', content_problem = '', content_ends_at = NULL",
		"failed":      "sms_text = '', email_subject = '', email_body = '', content_problem = 'sorun', content_ends_at = NULL",
		"interrupted": "content_ends_at = now() - interval '1 second'",
	} {
		s.exec(t, "UPDATE campaigns SET "+set)
		if got := s.campaign(t, id).Content.State; got != state {
			t.Fatalf("content %s, want %s", got, state)
		}
		c := s.saved(t, id, s.campaign(t, id).Version, typed("yeni", "yeni", "yeni"))
		if c.Content.State != "ready" || c.Content.Problem != "" || !c.Content.Typed || c.Content.SMS != "yeni" {
			t.Errorf("save from %s: %+v", state, c.Content)
		}
	}
}
