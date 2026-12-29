package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"campaign-composer/internal/db"
	"campaign-composer/internal/httpapi"
)

// Row 4: what the endpoint refuses. Nothing is stored and the LLM is not asked.
func TestAnswersThatCannotBeTaken(t *testing.T) {
	m := twoRounds()
	s := modelSite(t, m)
	id := s.post(t, vagueBrief)
	s.reaches(t, id, "question")
	before := s.snapshot(t, id)

	body := func(first, second string) string {
		return `{"round":1,"answers":[` + first + `,` + second + `]}`
	}
	const ok = `{"option":1}`
	text := func(s string) string { return `{"text":"` + s + `"}` }
	good := body(ok, ok)
	// also is a second status that will do.
	refused := func(name, body string, want int, also ...int) {
		t.Helper()
		rec := s.request("POST", answersPath(id), body, nil)
		if len(also) == 1 && rec.Code == also[0] {
			want = also[0]
		}
		refusal(t, name, rec, want)
		if after := s.snapshot(t, id); after != before || m.asked() != 1 {
			t.Fatalf("%s: something happened: %d segment calls, %s", name, m.asked(), after)
		}
	}
	for name, b := range map[string]string{
		"empty": "", "cut off": "{", "a list": "[]", "two bodies": good + "{}", "something after": good + " x",
		"no answers":                `{"round":1}`,
		"answers null":              `{"round":1,"answers":null}`,
		"answers empty":             `{"round":1,"answers":[]}`,
		"answers not a list":        `{"round":1,"answers":{"option":1}}`,
		"numbers for answers":       `{"round":1,"answers":[1,2]}`,
		"one too few":               `{"round":1,"answers":[{"option":1}]}`,
		"one too many":              `{"round":1,"answers":[{"option":1},{"option":1},{"option":1}]}`,
		"round as a text":           `{"round":"1","answers":[{"option":1},{"option":1}]}`,
		"an unknown key":            `{"round":1,"answers":[{"option":1},{"option":1}],"x":1}`,
		"an unknown key within":     body(ok, `{"option":1,"x":1}`),
		"option as a text":          body(ok, `{"option":"1"}`),
		"option with a fraction":    body(ok, `{"option":1.5}`),
		"text as a number":          body(ok, `{"text":5}`),
		"option past the last":      body(ok, `{"option":3}`),
		"a negative option":         body(ok, `{"option":-1}`),
		"both":                      body(ok, `{"option":1,"text":"x"}`),
		"neither":                   body(ok, `{}`),
		"a null answer":             body(ok, `null`),
		"an empty text":             body(ok, text("")),
		"spaces only":               body(ok, text(`  \n\t `)),
		"invisible only":            body(ok, text(`\u200b\u2800`)),
		"a NUL":                     body(ok, text(`a\u0000b`)),
		"a replacement character":   body(ok, text(`a\ufffdb`)),
		"broken UTF-8":              body(ok, text("a\xffb")),
		"a lone surrogate":          body(ok, text(`a\ud800b`)),
		"501 letters":               body(ok, text(strings.Repeat("ğ", 501))),
		"501 characters of 4 bytes": body(ok, text(strings.Repeat("🎉", 501))),
	} {
		refused(name, b, 400)
	}
	// Without a round there is no such question either.
	for name, b := range map[string]string{
		"null": "null", "nothing": "{}", "round left out": `{"answers":[{"option":1},{"option":1}]}`,
		"round 0": `{"round":0,"answers":[{"option":1},{"option":1}]}`,
	} {
		refused(name, b, 400, 409)
	}
	refused("very long", good+strings.Repeat(" ", 16<<10), 413, 400)
	refused("a round that is not there", `{"round":2,"answers":[{"option":1}]}`, 409)
	for _, path := range []string{answersPath(999), "/api/campaigns/abc/answers", "/api/campaigns/99999999999999999999/answers"} {
		refusal(t, path, s.request("POST", path, good, nil), 404)
	}
	for _, headers := range []map[string]string{
		{"Sec-Fetch-Site": "cross-site"}, {"Sec-Fetch-Site": "same-site"}, {"Origin": "https://evil.example"},
	} {
		refusal(t, fmt.Sprint(headers), s.request("POST", answersPath(id), good, headers), 403)
	}
	if after := s.snapshot(t, id); after != before || m.asked() != 1 {
		t.Fatalf("something happened: %s", after)
	}
	// The round is still open.
	s.answerWith(t, id, good, 202)
}

// holds says in which tables of the database piece is, also with its spaces and
// dashes taken out.
func (s site) holds(t *testing.T, piece string) (tables []string) {
	t.Helper()
	ctx := context.Background()
	rows, err := s.owner.Query(ctx, "SELECT tablename::text FROM pg_tables WHERE schemaname = 'public'")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	plain := strings.NewReplacer(" ", "", "-", "").Replace(piece)
	for _, name := range names {
		var n int
		err := s.owner.QueryRow(ctx, "SELECT count(*) FROM "+name+` x WHERE
			strpos(to_jsonb(x)::text, $1) > 0 OR strpos(replace(replace(to_jsonb(x)::text, ' ', ''), '-', ''), $2) > 0`,
			piece, plain).Scan(&n)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if n > 0 {
			tables = append(tables, name)
		}
	}
	return tables
}

// luhn adds the check digit to digits.
func luhn(digits string) string {
	sum := 0
	for i := range len(digits) {
		d := int(digits[len(digits)-1-i] - '0')
		if i%2 == 0 {
			if d *= 2; d > 9 {
				d -= 9
			}
		}
		sum += d
	}
	return digits + strconv.Itoa((10-sum%10)%10)
}

// Row 4: an API key or a card number is refused before it is stored or sent.
func TestAKeyOrACardNumberIsNotStored(t *testing.T) {
	m := oneRound()
	s := modelSite(t, m)
	id := open(t, s)
	before := s.snapshot(t, id)
	for name, c := range map[string]struct{ text, secret string }{
		"a key of 20":          {"sk-abcDEF123_456-ghiJ78", "sk-abcDEF123_456-ghiJ78"},
		"a key in a sentence":  {"anahtarım sk-ant-api03-AbCdEfGhIjKlMnOpQrStUvWx işte", "sk-ant-api03-AbCdEfGhIjKlMnOpQrStUvWx"},
		"16 digits":            {"4111111111111111", "4111111111111111"},
		"with spaces":          {"4111 1111 1111 1111", "4111 1111 1111 1111"},
		"with dashes":          {"4111-1111-1111-1111", "4111-1111-1111-1111"},
		"with both, in a text": {"kartım 4111 1111-1111 1111 tamam", "4111 1111-1111 1111"},
		"with dots":            {"4111.1111.1111.1111", "4111.1111.1111.1111"},
		"with slashes":         {"4111/1111/1111/1111", "4111/1111/1111/1111"},
		"with underscores":     {"4111_1111_1111_1111", "4111_1111_1111_1111"},
		"beside a date":        {"2026-01-01 4111 1111 1111 1111", "4111 1111 1111 1111"},
		"15 digits":            {"378282246310005", "378282246310005"},
		"13 digits":            {luhn("422222222222"), luhn("422222222222")},
		"19 digits":            {luhn("622222222222222222"), luhn("622222222222222222")},
	} {
		rec := s.request("POST", answersPath(id), `{"round":1,"answers":[{"text":`+jsonString(c.text)+`}]}`, nil)
		refusal(t, name, rec, 400)
		if tables := s.holds(t, c.secret); len(tables) != 0 {
			t.Errorf("%s: it is in %v", name, tables)
		}
		if strings.Contains(rec.Body.String(), c.secret) {
			t.Errorf("%s: the refusal repeats it", name)
		}
		if after := s.snapshot(t, id); after != before {
			t.Fatalf("%s: stored: %s", name, after)
		}
		if m.asked() != 1 {
			t.Fatalf("%s: the LLM was asked", name)
		}
	}
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// passing is the first text with a day of January whose digits have the check
// digit of a card number.
func passing(t *testing.T, form string) string {
	t.Helper()
	for day := 2; day <= 31; day++ {
		text := fmt.Sprintf(form, day)
		digits := strings.Map(func(r rune) rune {
			if r < '0' || r > '9' {
				return -1
			}
			return r
		}, text)
		if luhn(digits[:len(digits)-1]) == digits {
			return text
		}
	}
	t.Fatalf("no day of %q passes", form)
	return ""
}

// Row 4: what only looks a little like one is taken.
func TestAnswersWithNumbersAreTaken(t *testing.T) {
	s := modelSite(t, oneRound())
	for name, text := range map[string]string{
		"an amount":                     "5.000 TL üstü",
		"dates":                         "01.01.2026 ile 31.01.2026 arası",
		"two ISO dates that pass Luhn":  passing(t, "2026-01-01 - 2026-01-%02d"),
		"two dates that pass Luhn":      passing(t, "01.01.2026 - %02d.01.2026"),
		"two dates with slashes":        passing(t, "01/01/2026 %02d/01/2026"),
		"a short number":                "0532 123 45 67",
		"12 digits that pass Luhn":      luhn("42222222222"),
		"13 digits that fail Luhn":      "4222222222221",
		"sk- and 19":                    "sk-abcDEF123_456-ghiJ7",
		"500 letters":                   strings.Repeat("ğ", 500),
		"500 characters of 4 bytes":     strings.Repeat("🎉", 500),
		"words about a password":        "şifresini yenileyenler",
		"two lines and quotation marks": "İzmir\n\"Van\"",
	} {
		id := open(t, s)
		s.answerWith(t, id, `{"round":1,"answers":[{"text":`+jsonString(text)+`}]}`, 202)
		v := s.reaches(t, id, "ready")
		if len(v.Answered) != 1 || v.Answered[0] != (given{audience, text, true}) {
			t.Errorf("%s: shown %+v", name, v.Answered)
		}
	}
}

// refusingStore fails to store answers.
type refusingStore struct{ *db.Store }

func (refusingStore) AnswerQuestions(context.Context, int64, int, []db.Answer) (db.Campaign, bool, error) {
	return db.Campaign{}, false, errors.New("dial tcp 10.0.0.1:5432: connection refused")
}

// Row 9: the database fails.
func TestAnAnswerThatCannotBeStoredStartsNothing(t *testing.T) {
	m := oneRound()
	s := modelSite(t, m)
	id := open(t, s)
	broken := s.restarted(t, m, func(store *db.Store) httpapi.CampaignStore { return refusingStore{store} })
	rec := broken.request("POST", answersPath(id), bodyOfA, nil)
	refusal(t, "a failing store", rec, 500)
	if strings.Contains(rec.Body.String(), "10.0.0.1") {
		t.Errorf("internal details: %s", rec.Body)
	}
	broken.jobs.Stop()
	if v := s.view(t, id); v.State != "question" || v.Questions == nil || v.Answered != nil || m.asked() != 1 {
		t.Errorf("after the failure: %+v, %d segment calls", v, m.asked())
	}
}
