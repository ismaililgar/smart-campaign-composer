package mockllm

// This file knows what a brief says about the message in open-ended words: its
// nouns and verbs with their endings, and words of time that are the message's.

import (
	"regexp"
	"strings"
)

var (
	// A noun of a message, never with "in", "from" or "to": "kampanyadan" may say who.
	messageNoun = regexp.MustCompile(`^(?:indirim|kupon|kampanya|mesaj|tesekkur|kutlama|davet|duyuru|haber|` +
		`anket|surpriz|kargo|teslimat|magaza|sezon|koleksiyon|hediye|firsat|sms|mail|e-posta|eposta|promosyon|` +
		`cekilis|etkinlik|etkinlig|program|tanisma|ozur|hatirlatma|avantaj|ayricalik|ayricalig|tebrik|gecikme|memnuniyet|` +
		`acilis|depo|uyari|seri|hazirlik|yilbasi|bayram|icerik|bilgilendirme)` +
		`(?:lar|ler)?(?:imiz|umuz|miz|muz)?(?:i|u|si|su|yi|yu|ni|nu|ini|unu|sini|sunu)?$`)
	// What the marketer does or wants.
	marketerVerb = regexp.MustCompile(`^(?:(?:gonder|yolla|hazirla|duyur|bildir|ilet|kutla|hatirlat)` +
		`(?:alim|elim|yalim|yelim|in|iniz|yin|sin|sun|ilsin|ulsun|ir|ur|mak|mek|ebilir|abilir)?|` +
		`at(?:alim|in|iniz)|yazalim|yazin|hazirlanmasi(?:ni)?|rica|ederim|ederiz|istiyoruz|istiyorum|isteriz|` +
		`basliyor|baslayacak|bitiyor|gosteren|kazanalim|sunalim|bahset|mi(?:sin(?:iz)?|yiz|yim)|musun(?:uz)?)$`)
	// "bayram alışverişi", "depo müşterileri": such a noun says which or who.
	tiedNoun = regexp.MustCompile(`^(?:alisveris|siparis|satin|sepet|harca|kayit|uye|musteri|kullanici)`)
	// "kampanya müşterileri" are the people of something.
	theirPeople  = regexp.MustCompile(`^(?:musteri|kullanici|uye)(?:leri|lari)(?:ni|ne|na|nin)?$`)
	saysWhich    = regexp.MustCompile(`^(?:urun|urunu|urunler|(?:hos)?geldin|turkce|sans|olsun)$`)
	customerForm = regexp.MustCompile(`^(?:musteri|uye|kullanici)(?:imiz)(?:e|i)?$`)
)

// times are words that belong to the message only when a noun of it, or what
// the marketer does, follows: "bu akşam sms", but not "bu akşam alışveriş yapan".
var times = [][]string{{"bu", "aksam"}, {"yarin"}, {"hafta", "sonu"}, {"hafta", "ici"}, {"yil", "sonu"},
	{"yaz", "sonu"}, {"sevgililer", "gunu"}, {"yeni"}, {"ilk"}, {"ozel"}, {"ucretsiz"}}

// aside explains the words of the message.
func aside(s *scan) {
	blank := func(i int) {
		if s.left[i] != "@" {
			s.left[i] = "#"
		}
	}
	// next tells whether word i is of the message, or was explained as such.
	about := map[int]bool{}
	for i := len(s.words) - 1; i >= 0; i-- {
		w := s.words[i].f
		// "kuponu olan müşteriler": whoever has one, not what is sent.
		if messageNoun.MatchString(w) && s.is(i+1, []string{"olan", "olmayan"}) && s.left[i] != "@" {
			s.left[i] = "*" + w
			continue
		}
		// "Tüm Bursa müşterileri" are those of Bursa.
		if (w == "tum" || w == "butun") && i+1 < len(s.words) && s.left[i+1] == "@" {
			blank(i)
			continue
		}
		if i+1 < len(s.words) && theirPeople.MatchString(s.words[i+1].f) && (messageNoun.MatchString(w) || saysWhich.MatchString(w)) {
			s.left[i] = "*" + w
			continue
		}
		tied := i+1 < len(s.words) && tiedNoun.MatchString(s.words[i+1].f)
		if messageNoun.MatchString(w) && !tied || marketerVerb.MatchString(w) || customerForm.MatchString(w) {
			about[i] = true
			if s.left[i] == w {
				blank(i)
			}
		}
		for _, span := range times {
			end := i + len(span)
			if end < len(s.words) && about[end] && s.matches(i, span) &&
				// "yeni sezon indirimi" is a discount; "yeni sezonu" is asked about.
				(span[0] != "yeni" || end+1 < len(s.words) && messageNoun.MatchString(s.words[end+1].f)) {
				for j := i; j < end; j++ {
					blank(j)
				}
				about[i] = true
			}
		}
		if (w == "gunleri" || w == "gunu") && i > 0 && messageNoun.MatchString(s.words[i-1].f) {
			blank(i)
			about[i] = true
		}
	}
}

func (s *scan) matches(i int, span []string) bool {
	for j, w := range span {
		if s.words[i+j].f != w || strings.HasPrefix(s.left[i+j], "@") {
			return false
		}
	}
	return true
}
