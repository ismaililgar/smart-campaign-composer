package httpapi_test

import (
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

// invisible is one of every kind of character that shows nothing by itself.
func invisible() []rune {
	runes := []rune{
		' ', '\t', '\n', '\r', '\u00a0', '\u2028', '\u3000',
		// Format characters, the direction marks among them.
		'\u200b', '\u200c', '\u200d', '\u2060', '\ufeff', '\u00ad', '\u061c', '\u200e', '\u200f',
		'\u202a', '\u202b', '\u202c', '\u202d', '\u202e', '\u2066', '\u2067', '\u2068', '\u2069',
		// Combining marks without a letter and variation selectors.
		'\u0301', '\u0307', '\u093e', '\u20dd', '\u180b', '\U000e0100',
		// Blank, although Unicode calls them letters or symbols.
		'\u3164', '\u115f', '\u1160', '\uffa0', '\u2800',
	}
	for r := rune(0xfe00); r <= 0xfe0f; r++ {
		runes = append(runes, r)
	}
	// The control characters, but for NUL, which is a broken character.
	for r := rune(1); r <= 0x9f; r++ {
		if r < 0x20 || r >= 0x7f {
			runes = append(runes, r)
		}
	}
	return runes
}

func briefBody(t *testing.T, brief string) string {
	t.Helper()
	body, err := json.Marshal(map[string]string{"brief": brief})
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// Test 32: an empty or broken brief costs no call of the LLM.
func TestAnEmptyOrBrokenBriefIsStoppedBeforeTheLLM(t *testing.T) {
	const (
		empty  = "Brief boş olamaz."
		broken = "Brief geçersiz bir karakter içeriyor."
	)
	var asked atomic.Int32
	s := newSite(t, counting(&asked))
	refused := func(name, body, message string) {
		t.Helper()
		rec := httptest.NewRecorder()
		s.handler.ServeHTTP(rec, httptest.NewRequest("POST", "/api/campaigns", strings.NewReader(body)))
		var got struct{ Error string }
		json.Unmarshal(rec.Body.Bytes(), &got)
		if rec.Code != 400 || got.Error != message {
			t.Errorf("%s: %d %q, want 400 %q", name, rec.Code, rec.Body, message)
		}
	}

	var all strings.Builder
	for _, r := range invisible() {
		refused(strconv.QuoteRune(r), briefBody(t, string(r)), empty)
		refused(strconv.QuoteRune(r)+" among spaces", briefBody(t, " "+string(r)+string(r)+" \n"), empty)
		all.WriteRune(r)
	}
	refused("all of them together", briefBody(t, all.String()), empty)

	for name, body := range map[string]string{
		"invalid UTF-8":                "{\"brief\":\"a\xff\xfeb\"}",
		"only invalid UTF-8":           "{\"brief\":\"\xff\"}",
		"a lone high surrogate":        `{"brief":"a\ud800b"}`,
		"a lone low surrogate":         `{"brief":"a\udc00b"}`,
		"only a surrogate":             `{"brief":"\ud800"}`,
		"a replacement character":      briefBody(t, "a\ufffdb"),
		"only a replacement character": briefBody(t, "\ufffd"),
	} {
		refused(name, body, broken)
	}

	s.jobs.Stop() // waits for anything that was started
	if n := s.stored(t); n != 0 {
		t.Errorf("%d campaigns are stored", n)
	}
	if n := asked.Load(); n != 0 {
		t.Errorf("the LLM was asked %d times", n)
	}
}

// Test 32: visible text may hold such characters.
func TestAVisibleBriefIsStoredAsItIs(t *testing.T) {
	var asked atomic.Int32
	s := newSite(t, counting(&asked))
	briefs := map[string]string{
		"👨\u200d👩\u200d👧":     "",
		"❤\ufe0f":             "",
		"kampa\u00adnya":      "",
		"🎉":                   "",
		"a":                   "",
		"a\u0301":             "",
		"\u200f İzmir \u200b": "",
		"\u3164x":             "",
	}
	for brief := range briefs {
		briefs[brief] = briefBody(t, brief)
	}
	briefs["🎉 written as surrogates"] = `{"brief":"\ud83c\udf89 written as surrogates"}`
	for brief, body := range briefs {
		var created struct{ ID int64 }
		s.send(t, "POST", "/api/campaigns", body, 201, &created)
		if c := s.settled(t, created.ID); c.Brief != brief {
			t.Errorf("stored %q, want %q", c.Brief, brief)
		}
	}
	s.jobs.Stop()
	if n := asked.Load(); int(n) != len(briefs) {
		t.Errorf("the LLM was asked %d times for %d briefs", n, len(briefs))
	}
}
