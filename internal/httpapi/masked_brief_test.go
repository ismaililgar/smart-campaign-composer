package httpapi_test

import (
	"fmt"
	"strings"
	"testing"
)

const (
	hiddenCard = "[kart numarası gizlendi]"
	hiddenKey  = "[API anahtarı gizlendi]"
)

// From the user, 2026-12-29: a brief never brings an API key or a card number
// into the database or to the LLM; it is masked before both.
func TestAKeyOrACardNumberInABriefIsMasked(t *testing.T) {
	const (
		antKey = "sk-ant-api03-abcdefghijklmnopqrstuvwxyz0123456789"
		before = "Herkese %30 indirim gönder. "
		after  = " Son gün 31.12.2026."
	)
	for name, c := range map[string]struct{ written, want string }{
		"a card":               {"4111111111111111", hiddenCard},
		"with spaces":          {"4111 1111 1111 1111", hiddenCard},
		"with dashes":          {"4111-1111-1111-1111", hiddenCard},
		"with dots":            {"4111.1111.1111.1111", hiddenCard},
		"with slashes":         {"4111/1111/1111/1111", hiddenCard},
		"with commas":          {"4111,1111,1111,1111", hiddenCard},
		"with commas, spaced":  {"4111, 1111, 1111, 1111", hiddenCard},
		"with stars":           {"4111*1111*1111*1111", hiddenCard},
		"on two lines":         {"4111 1111\n1111 1111", hiddenCard},
		"with hidden signs":    {"4111\u200b1111\u200b1111\u200b1111", hiddenCard},
		"15 digits":            {"3782 822463 10005", hiddenCard},
		"an API key":           {antKey, hiddenKey},
		"a key in a link":      {"shop.com.tr/?key=" + antKey, "shop.com.tr/?key=" + hiddenKey},
		"a key of AWS":         {"AKIAIOSFODNN7EXAMPLE", hiddenKey},
		"a key of Google":      {"AIzaSyA1234567890abcdefghijklmnopqrstuv", hiddenKey},
		"a token of GitHub":    {"ghp_abcdefghijklmnopqrstuvwxyz0123456789", hiddenKey},
		"a key of Stripe":      {"sk_" + "live_abcdefghijklmnop12345678", hiddenKey},
		"a key with hidden":    {"sk-ant-\u200bapi03-abcdefghijklmnopqrstuvwxyz", hiddenKey},
		"two cards and a key":  {"5500 0000 0000 0004 ve 4111111111111111 ve " + antKey, hiddenCard + " ve " + hiddenCard + " ve " + hiddenKey},
		"a card after a label": {"Kart no:4111 1111 1111 1111, CVV sorma", "Kart no:" + hiddenCard + ", CVV sorma"},
	} {
		t.Run(name, func(t *testing.T) {
			m := oneRound()
			s := modelSite(t, m)
			id := s.post(t, before+c.written+after)
			v := s.reaches(t, id, "question")
			want := before + c.want + after
			if v.Brief != want {
				t.Errorf("shown %q, want %q", v.Brief, want)
			}
			// The next attempt and the texts work with the masked brief too.
			s.answerWith(t, id, bodyOfA, 202)
			s.content(t, id, "ready")
			segments, writes := m.seen()
			if len(segments) != 2 || len(writes) == 0 {
				t.Fatalf("%d segment and %d content calls", len(segments), len(writes))
			}
			for _, r := range append(segments, writes...) {
				if got := messageOf(r).Brief; got != want {
					t.Errorf("the LLM got %q, want %q", got, want)
				}
			}
			secret := strings.TrimPrefix(strings.TrimSuffix(c.written, ", CVV sorma"), "Kart no:")
			if list := s.send(t, "GET", "/api/campaigns", "", 200, nil); strings.Contains(list, secret) {
				t.Errorf("the list shows it: %s", list)
			}
			if tables := s.holds(t, secret); len(tables) != 0 {
				t.Errorf("it is in %v", tables)
			}
		})
	}
}

// What only looks like a secret stays letter for letter: a masked number would
// change the campaign.
func TestABriefWithoutASecretIsNotChanged(t *testing.T) {
	for _, brief := range []string{
		"Son 30 günde 1.000, 5.000 ve 10.000 TL harcayanlara %10 indirim",
		"01.12.2026 - 31.12.2026 arasında geçerli %20 indirim",
		"2026-12-01 2026-12-31 arası",
		"7, 14, 30, 60, 90, 120, 180 ve 365 gün",
		"shop.com.tr/desk-lambasi-indirimleri-2026-kampanyasi",
		"YAZ25 koduyla %25 indirim, 0850 123 45 67 numarasını arayın",
		"Sipariş 1234567890123 için özür", // 13 digits, no card number
		"Kart numarası ve API anahtarı hiç istenmez",
	} {
		s := modelSite(t, oneRound())
		if v := s.reaches(t, s.post(t, brief), "question"); v.Brief != brief {
			t.Errorf("%q became %q", brief, v.Brief)
		}
	}
}

// The mask is longer than a card, and the same request sent again is still the
// same.
func TestAMaskedBriefKeepsItsLimitAndItsKey(t *testing.T) {
	const card = "4111111111111111"
	s := modelSite(t, oneRound())
	long := strings.Repeat("a", 2000-len(card)-1) + " " + card
	first, again := s.postKeyed(long, key), s.postKeyed(long, key)
	if first.Status != 201 || again.Status != 200 || first.ID != again.ID {
		t.Errorf("first %+v, again %+v; want 201, then 200 with the same id", first, again)
	}
	if v := s.reaches(t, first.ID, "question"); !strings.HasSuffix(v.Brief, " "+hiddenCard) {
		t.Errorf("the brief ends in %q", v.Brief[len(v.Brief)-40:])
	}
	if rec := s.request("POST", "/api/campaigns", fmt.Sprintf(`{"brief":%q}`, long+"a"), nil); rec.Code != 400 {
		t.Errorf("2,001 characters: %d, want 400", rec.Code)
	}
}

// Answers are refused rather than masked: the marketer still has the text.
func TestMoreSecretsInAnAnswerAreRefused(t *testing.T) {
	for _, text := range []string{"4111,1111,1111,1111", "4111*1111*1111*1111", "AKIAIOSFODNN7EXAMPLE",
		"ghp_abcdefghijklmnopqrstuvwxyz0123456789"} {
		s := modelSite(t, oneRound())
		s.refuseAnswers(t, text, open(t, s), fmt.Sprintf(`{"round":1,"answers":[{"text":%q}]}`, text), 400)
	}
	s := modelSite(t, oneRound())
	s.answerWith(t, open(t, s), `{"round":1,"answers":[{"text":"shop.com.tr/desk-lambasi-indirimleri-2026"}]}`, 202)
}

// Found by trying: a list of amounts whose digits pass for a card number, and a
// card in digits of another width.
func TestAmountsAreNoCardAndWideDigitsAreOne(t *testing.T) {
	for brief, want := range map[string]string{
		"1.000 5.000 10.000 20.000 TL kuponlar": "1.000 5.000 10.000 20.000 TL kuponlar",
		"Kartım ４１１１ １１１１ １１１１ １１１１, sorma":     "Kartım " + hiddenCard + ", sorma",
	} {
		s := modelSite(t, oneRound())
		if v := s.reaches(t, s.post(t, brief), "question"); v.Brief != want {
			t.Errorf("%q became %q, want %q", brief, v.Brief, want)
		}
	}
}

// A list of days whose digits have the check digit of a card number. Passed
// from the start; it protects the shape a card has to have between commas.
func TestAListOfDaysIsNoCard(t *testing.T) {
	const brief = "7, 15, 30, 45, 90, 120, 180, 365 günlük gruplara indirim"
	if digits := strings.NewReplacer(", ", "", " günlük gruplara indirim", "").Replace(brief); luhn(digits[:len(digits)-1]) != digits {
		t.Fatalf("%s has another check digit", digits)
	}
	s := modelSite(t, oneRound())
	if v := s.reaches(t, s.post(t, brief), "question"); v.Brief != brief {
		t.Errorf("became %q", v.Brief)
	}
}

// Found by trying: a key written right after a word is one, a link with "...sk-"
// in it is none.
func TestAKeyRightAfterAWordIsMasked(t *testing.T) {
	const tail = "abcdefghijklmnopqrstuvwx"
	for brief, want := range map[string]string{
		"anahtarımsk-proj-" + tail:                         "anahtarım" + hiddenKey,
		"anahtarımsk-ant-api03-" + tail:                    "anahtarım" + hiddenKey,
		"anahtarımsk-" + tail:                              "anahtarım" + hiddenKey,
		"TESTAKIAIOSFODNN7EXAMPLE":                         "TEST" + hiddenKey,
		"kodghp_" + tail + "0123456789ab":                  "kod" + hiddenKey,
		"shop.com.tr/desk-lambasi-indirimleri-2026-yeni":   "shop.com.tr/desk-lambasi-indirimleri-2026-yeni",
		"shop.com.tr/risk-almadan-alisveris-kampanyasi-26": "shop.com.tr/risk-almadan-alisveris-kampanyasi-26",
	} {
		s := modelSite(t, oneRound())
		if v := s.reaches(t, s.post(t, brief), "question"); v.Brief != want {
			t.Errorf("%q became %q, want %q", brief, v.Brief, want)
		}
	}
}
