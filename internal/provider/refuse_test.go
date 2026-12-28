package provider_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"campaign-composer/internal/content"
	"campaign-composer/internal/provider"
	"campaign-composer/internal/seed"
)

// Row 1. The provider refuses a message no real service would take.

// expect sends a message of the channel, changed, under a key of its own.
func expect(t *testing.T, base, channel, name string, status int, change func(*provider.Message)) {
	t.Helper()
	m := of(channel, channel+" "+name, 1)[0]
	change(&m)
	if a := send(t, base, m); a.status != status {
		t.Errorf("%s %s: %d, want %d", channel, name, a.status, status)
	}
}

func TestAnAddressNoServiceWouldTakeIsRefused(t *testing.T) {
	t.Parallel()
	pool := database(t)
	base := serving(t, pool, provider.Options{})

	at254 := strings.Repeat("a", 254-len("@example.com")) + "@example.com"
	refused := map[string]map[string]string{
		"sms": {
			"nobody": "nobody", "the country code alone": "+90", "no plus": "05550000001",
			"a country code without a plus": "905550000001",
			"digits with spaces": "+90 555 000 00 01", "7 digits": "+1234567", "16 digits": "+1234567890123456",
			"a first digit of 0": "+05550000001", "a trailing newline": "+905550000001\n",
			"two pluses": "++905550000001", "a letter": "+9055500000a1", "other digits": "+٩٠٥٥٥٠٠٠٠٠٠١",
			"an email address": "a@example.com",
		},
		"email": {
			"nobody": "nobody", "a phone number": "+905550000001", "no dot in the domain": "a@b",
			"a dot at the end only": "a@b.", "nothing before the @": "@example.com", "nothing after it": "a@",
			"a space": "a b@example.com", "two @": "a@b@example.com", "a trailing newline": "a@example.com\n",
			"a control character": "a\u0001@example.com", "a space in the domain": "a@exa mple.com",
			"255 bytes": "a" + at254, "under 254 characters in 256 bytes": strings.Repeat("ğ", 122) + "@example.com",
		},
	}
	start := time.Now()
	n := 0
	for channel, cases := range refused {
		for name, address := range cases {
			expect(t, base, channel, name, http.StatusBadRequest, func(m *provider.Message) { m.Address = address })
			n++
		}
	}
	if got := records(t, pool); len(got) != 0 {
		t.Errorf("stored %q", got)
	}
	invalid := 0
	for e, count := range entries(t, pool, start) {
		if e.outcome != "invalid" || e.passed {
			t.Errorf("recorded: %+v", e)
		}
		invalid += count
	}
	if invalid != n {
		t.Errorf("%d recorded as invalid, want %d", invalid, n)
	}

	for name, address := range map[string]string{
		"8 digits": "+12345678", "15 digits": "+123456789012345", "a number of the seed": "+900000000001",
	} {
		expect(t, base, "sms", name, http.StatusOK, func(m *provider.Message) { m.Address = address })
	}
	for name, address := range map[string]string{
		"254 bytes": at254, "a longer domain": "a.b+c@mail.example.com.tr",
	} {
		expect(t, base, "email", name, http.StatusOK, func(m *provider.Message) { m.Address = address })
	}
}

func TestATextThatShowsNothingIsRefused(t *testing.T) {
	t.Parallel()
	pool := database(t)
	base := serving(t, pool, provider.Options{})

	for name, text := range map[string]string{
		"spaces": "   ", "line ends": "\n\t", "zero width": "\u200b\u200d", "a blank braille pattern": "\u2800",
	} {
		expect(t, base, "sms", "body of "+name, http.StatusBadRequest, func(m *provider.Message) { m.Body = text })
		expect(t, base, "email", "body of "+name, http.StatusBadRequest, func(m *provider.Message) { m.Body = text })
		expect(t, base, "email", "subject of "+name, http.StatusBadRequest, func(m *provider.Message) { m.Subject = text })
	}
	if got := records(t, pool); len(got) != 0 {
		t.Errorf("stored %q", got)
	}
}

// A provider stricter than the app would refuse messages the marketer approved,
// so the limits are those of the app, in code points as the database counts.
func TestATextLongerThanTheAppAllowsIsRefused(t *testing.T) {
	t.Parallel()
	if content.MaxSMS != 160 || content.MaxSubject != 80 || content.MaxBody != 2000 {
		t.Fatalf("the limits of the app: %d, %d, %d", content.MaxSMS, content.MaxSubject, content.MaxBody)
	}
	pool := database(t)
	base := serving(t, pool, provider.Options{})

	// n code points, most of 2 bytes and one outside the basic plane.
	long := func(n int) string { return strings.Repeat("ğ", n-1) + "🎁" }
	for _, c := range []struct {
		channel, name string
		limit         int
		set           func(*provider.Message, string)
	}{
		{"sms", "body", content.MaxSMS, func(m *provider.Message, s string) { m.Body = s }},
		{"email", "subject", content.MaxSubject, func(m *provider.Message, s string) { m.Subject = s }},
		{"email", "body", content.MaxBody, func(m *provider.Message, s string) { m.Body = s }},
	} {
		expect(t, base, c.channel, c.name+" at the limit", http.StatusOK,
			func(m *provider.Message) { c.set(m, long(c.limit)) })
		expect(t, base, c.channel, c.name+" one beyond", http.StatusBadRequest,
			func(m *provider.Message) { c.set(m, long(c.limit+1)) })
	}
	if got := records(t, pool); len(got) != 3 {
		t.Errorf("%d stored, want the 3 at the limit", len(got))
	}
}

// Every address of the seed is sent. Past the limit the answer is 429, which
// also says that the message was found usable.
func TestEveryAddressOfTheSeedIsTaken(t *testing.T) {
	pool := database(t)
	base := serving(t, pool, provider.Options{})

	var all []provider.Message
	for _, p := range seed.Generate(seed.Today(time.Now())) {
		text, mail := sms("sms "+count(int(p.ID))), email("email "+count(int(p.ID)))
		text.Address, mail.Address = p.Phone, p.Email
		all = append(all, text, mail)
	}
	jobs := make(chan provider.Message)
	results := make(chan map[int]int)
	for range 16 {
		go func() {
			got := map[int]int{}
			for m := range jobs {
				a, err := exchange("POST", base+"/messages", text(m))
				if err != nil {
					t.Error(err)
				}
				got[a.status]++
			}
			results <- got
		}()
	}
	for _, m := range all {
		jobs <- m
	}
	close(jobs)
	statuses := map[int]int{}
	for range 16 {
		for status, n := range <-results {
			statuses[status] += n
		}
	}
	if len(all) < 10_000 || statuses[200]+statuses[429] != len(all) {
		t.Errorf("%d messages: %v, want each accepted or over the limit", len(all), statuses)
	}
}
