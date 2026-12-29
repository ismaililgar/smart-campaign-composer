package mockllm

// This file holds the patterns of the conditions.

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// condition is one condition of the rule, first and last its words.
type condition struct {
	first, last int
	values      map[string]any // as in an item of propose_segment; no field while its meaning is open
	noPeriod    bool           // it needs a period that the brief does not give
	also        bool           // "ve … de": it goes on with the period before
	left        bool           // "left in the cart": whether it was bought is open
	phrase      string         // the words a question quotes
}

func newCondition(m found, field, operator string) *condition {
	return &condition{first: m.first, last: m.last, values: map[string]any{"field": field, "operator": operator}}
}

// endings of a participle: "ekleyen", "ekleyenlere", "ekleyen olanlara".
const plural = `(?:(?:lar|ler)(?:a|e|i)?)?(?: olan(?:(?:lar|ler)[ai]?)?| olup)?`

const (
	cartHead = `sepet(?:ine|e|inde|te|ini|i)? (?:(?:hicbir (?:sey|urun)|bir seyler|bi seyler|birseyler|bir sey|urunler|urun) )?`
	added    = `olusturan|olusturmus|ekleyen|eklemis|ekleyip|atip birakan|atan|atmis|atip|koyan|koymus|koyup|dolduran|doldurmus|doldurup|` +
		`ekleme yapan|ekleme yapip|dolu kalan|dolu kalip|ekledigi halde`
	notAdded  = `eklemeyen|eklememis|eklemeyip|atmayan|atmamis|koymayan|koymamis|doldurmayan|doldurmamis`
	cartBody  = `(?:(?P<hic>hic )?` + cartHead + `(?:(?P<pos>` + added + `)|(?P<neg>` + notAdded + `)))` + plural
	bought    = `(?:alisveris|siparis)(?: d[ea])? (?:yapan|yapmis|veren|vermis)|satin (?:alan|almis)`
	notBought = `(?:alisveris|siparis)(?: (?P<also>d[ea]))? (?:yapmayan|yapmamis|yapmayip|vermeyen|vermemis|vermeyip|gecmeyen|gecmemis)|` +
		`(?:alisveris|siparis)(?:i|ini)? (?:tamamlamayan|tamamlamamis)|siparisi olmayan|odeme(?:yi)? (?:yapmayan|yapmamis)|` +
		`satin alma(?:yi)? (?:yapmayan|yapmamis|gerceklestirmeyen|gerceklestirmemis|tamamlamayan)|` +
		`(?:bir ?sey(?:ler)? )?satin (?:almayan|almamis|almayip)|bir ?sey(?:ler)? (?:almayan|almamis)`
	buyBody = `(?P<hic>(?:hic|hicbir(?: sey)?) )?(?:bizden )?(?P<words>(?P<pos>` + bought + `)|(?P<neg>` + notBought + `))` + plural
	signUp  = `(?:yeni )?(?P<pos>kayit ol(?:an|mus|up)|uye ol(?:an|mus|up)|kaydol(?:an|mus|up)|aramiza katilan)` + plural
	dated   = periodBody + ` (?:@ )*`
	// "almayan" says "did not buy" only beside a cart.
	bareBody = `(?P<words>(?P<neg>almayan|almamis|almayip|almadan cikan))` + plural
)

var (
	leftPattern = pattern(`(?:` + periodBody + ` )?(?:@ )*(?P<words>sepetini (?:unutan|terk eden)` + plural + `|sepet(?:inde|te) (?:(?:urunler|urun) )?` +
		`(?:(?:birakip(?: gitmis)?|birakan|birakmis|unutan|unutmus)` + plural +
		`|(?:bekleyen|kalan) (?:urunu|urunleri) olan(?:(?:lar|ler)a?)?))`)

	bare = []conditionPattern{{pattern(dated + bareBody), "purchased"}, {pattern(bareBody), "purchased"}}

	timed = []conditionPattern{
		{pattern(dated + cartBody), "cart_added"},
		// "sepetine son 7 günde ürün ekleyen"
		{pattern(`sepet(?:ine|e|ini|i)? ` + periodBody + ` (?:(?:urunler|urun|bir sey) )?` +
			`(?:(?P<pos>` + added + `)|(?P<neg>` + notAdded + `))` + plural), "cart_added"},
		{pattern(dated + signUp), "registered"},
		// "yeni üyelere (son 2 ay)"
		{pattern(`(?P<pos>yeni (?:uyelere|uyeler|musterilere)) \( ` + periodBody + ` \)`), "registered"},
		{pattern(dated + buyBody), "purchased"},
	}
	timeless = []conditionPattern{
		{pattern(cartBody), "cart_added"},
		{pattern(signUp), "registered"},
		{pattern(buyBody), "purchased"},
	}

	afterCart = pattern(`(?:sepetten|ekledikten) sonra (?:` + notBought + `|almayan)` + plural)
	never     = pattern(`(?:(?:(?:(?:daha once|bugune kadar|henuz|hala) )?hic(?:bir)?|henuz|hala) ` +
		`(?:siparis|alisveris)(?:i)? (?:vermeyen|vermemis|yapmayan|yapmamis)|(?:(?:daha once|bugune kadar) )?` +
		`tek (?:bir|1) (?:siparis|alisveris) bile (?:vermeyen|vermemis|yapmayan|yapmamis))` + plural)
	before = pattern(`daha once (?:siparis|alisveris) (?:veren|vermis|yapan|yapmis)` + plural)
	older  = pattern(`(?P<n>\d+) (?P<u>yil|ay|gun|hafta)(?:dan|den) (?:(?:daha )?uzun suredir|daha once|once) ` +
		`(?:uye|uyemiz|kayitli)(?: olan| olmus)?` + plural)

	total        = `(?:hem (?:de )?)?(?:(?:toplamda|toplam|bugune kadar|simdiye kadar|daha once) )?(?:` + periodBody + ` )?(?:@ )*(?:(?:toplamda|toplam) )?`
	countPattern = pattern(total + `(?:(?P<c>en az|en fazla|tam|sadece|yalnizca) (?P<k>\d+)|` +
		`(?P<k2>\d+)(?:'?(?:ten|den|dan|tan))? (?P<c2>veya daha fazla|ve daha fazla|ve uzeri|fazla|az))(?: (?:kez|defa|adet))? ` +
		`(?:siparis|alisveris)(?:i|leri)? (?:(?:ver|yap|ol|bulun|gec)(?:en|an|mis|mus)` + plural + `|olan(?:(?:lar|ler)a?)?)`)

	spendVerb    = ` (?:(?:alisveris|harcama) (?:yapan|yapmis)|harcayan|harcamis|harcayip)` + plural
	spendPattern = pattern(total + `(?:(?P<c>en az|en fazla|tam) ` + money("a") + spendVerb +
		`|` + money("a2") + ` (?P<c2>ve uzeri|ve ustu|ve daha fazla|fazla|uzeri|ustu|ustunde|az|altinda|alti)` + spendVerb +
		`|harcamasi (?:` + periodBody + ` )?` + money("a3") + ` (?P<c3>(?:gecen|asan|gecmeyen|asmayan)(?:(?:ler|lar)(?:e|a)?)?|` +
		`(?:altinda|uzerinde|ustunde) (?:olan|kalan)(?:(?:lar|ler)a?)?))`)
	liras = regexp.MustCompile(`^([0-9]{1,3}(?:\.[0-9]{3})+|[0-9]+)(,[0-9]{1,2})?$`)
)

func money(name string) string {
	return `(?P<` + name + `>[0-9.,]+) (?:tl|lira|₺)(?:(?:'| )?(?:yi|ye|den|dan|nin))?`
}

type conditionPattern struct {
	re    *regexp.Regexp
	field string
}

var comparisons = map[string]string{"en az": "gte", "veya daha fazla": "gte", "ve uzeri": "gte", "ve ustu": "gte", "ve daha fazla": "gte", "en fazla": "lte", "tam": "eq",
	"sadece": "eq", "yalnizca": "eq", "fazla": "gt", "uzeri": "gt", "ustu": "gt", "ustunde": "gt",
	"uzerinde": "gt", "gecen": "gt", "asan": "gt", "az": "lt", "altinda": "lt", "alti": "lt",
	"gecmeyen": "lte", "asmayan": "lte"}

// totals reads the numbers of orders and the sums spent.
func totals(s *scan) (all []*condition, fine bool) {
	fine = true
	// with sets the period of a total, if it has one.
	with := func(m found, c *condition) {
		days, ok := period(m)
		fine = fine && ok
		if days > 0 {
			c.values["last_days"] = days
		}
		c.phrase = s.quote(c.first, c.last)
		all = append(all, c)
	}
	for _, m := range s.take(countPattern, "#") {
		c := newCondition(m, "order_count", comparisons[m.groups["c"]+m.groups["c2"]])
		n, err := strconv.Atoi(m.groups["k"] + m.groups["k2"])
		c.values["number"], fine = n, fine && err == nil
		with(m, c)
	}
	for _, m := range s.take(spendPattern, "#") {
		word := m.groups["c"] + m.groups["c2"]
		if third := strings.Fields(m.groups["c3"]); len(third) > 0 {
			word = strings.TrimRight(third[0], "ea")
			word = strings.TrimSuffix(strings.TrimSuffix(word, "ler"), "lar")
			if _, ok := comparisons[word]; !ok {
				word = third[0]
			}
		}
		c := newCondition(m, "total_spent", comparisons[word])
		parts := liras.FindStringSubmatch(m.groups["a"] + m.groups["a2"] + m.groups["a3"])
		if parts == nil {
			fine = false
			continue
		}
		amount := strings.ReplaceAll(parts[1], ".", "") + strings.Replace(parts[2], ",", ".", 1)
		c.values["amount_tl"] = json.Number(amount)
		with(m, c)
	}
	return all, fine
}

// verbs takes what the verbs of patterns say: cart, registration and purchase.
func verbs(s *scan, patterns []conditionPattern) (all []*condition, fine bool) {
	fine = true
	for _, p := range patterns {
		for _, m := range s.take(p.re, "#") {
			operator := "in_last_days"
			if m.groups["neg"] != "" {
				operator = "not_in_last_days"
			}
			// "hiç" beside what was done is not understood.
			fine = fine && !(m.groups["hic"] != "" && m.groups["neg"] == "")
			c := newCondition(m, p.field, operator)
			days, ok := period(m)
			fine = fine && ok
			if days > 0 {
				c.values["last_days"] = days
			}
			c.noPeriod = days == 0
			c.also = m.groups["also"] != "" && s.is(m.first-1, []string{"ve"})
			// The quote starts after the period and the cities.
			from := m.first
			for _, name := range []string{"pos", "neg", "words", "hic"} {
				if at, has := m.at[name]; has {
					from = at
				}
			}
			if p.field == "cart_added" {
				for from > m.first && s.left[from-1] != "@" && !unitAhead.MatchString(s.words[from-1].f) &&
					!digitsOnly.MatchString(s.words[from-1].f) && s.words[from-1].f != "icinde" {
					from--
				}
			}
			c.phrase = s.quote(from, m.last)
			all = append(all, c)
		}
	}
	return all, fine
}

// conditions takes every condition of a brief, cities first. fine is false if a
// value cannot be in a rule.
func conditions(s *scan) (all []*condition, fine bool) {
	all, fine = cities(s)
	collect := func(more []*condition, ok bool) {
		all, fine = append(all, more...), fine && ok
	}
	collect(totals(s))
	for _, m := range s.take(leftPattern, "#") {
		c := newCondition(m, "cart_added", "in_last_days")
		days, ok := period(m)
		if days > 0 {
			c.values["last_days"] = days
		}
		c.noPeriod, c.left, c.phrase = days == 0, true, s.quote(m.at["words"], m.last)
		collect([]*condition{c}, ok)
	}
	collect(verbs(s, timed))
	for _, m := range s.take(older, "#") {
		c := newCondition(m, "registered", "not_in_last_days")
		days, ok := period(m)
		c.values["last_days"] = days
		collect([]*condition{c}, ok)
	}
	for _, m := range s.take(afterCart, "#") {
		collect([]*condition{newCondition(m, "purchased_after_last_cart", "no")}, true)
	}
	for _, p := range []struct {
		re       *regexp.Regexp
		operator string
		number   int
	}{{never, "eq", 0}, {before, "gte", 1}} {
		for _, m := range s.take(p.re, "#") {
			c := newCondition(m, "order_count", p.operator)
			c.values["number"], c.phrase = p.number, s.quote(m.first, m.last)
			collect([]*condition{c}, true)
		}
	}
	for _, m := range s.take(olderPattern, "#") {
		c := newCondition(m, "registered", "not_in_last_days")
		days, ok := period(m)
		c.values["last_days"] = days
		collect([]*condition{c}, ok)
	}
	for _, m := range s.take(openedPattern, "#") {
		c := newCondition(m, "registered", "in_last_days")
		days, ok := period(m)
		c.values["last_days"] = days
		collect([]*condition{c}, ok)
	}
	collect(verbs(s, timeless))
	if slices.ContainsFunc(all, func(c *condition) bool { return c.values["field"] == "cart_added" }) {
		more, ok := verbs(s, bare)
		// "indirim almayan" is not "did not buy".
		for _, c := range more {
			ok = ok && !s.is(c.first-1, []string{"indirim", "kupon", "hediye", "mail", "mesaj", "kampanya", "bildirim"})
		}
		collect(more, ok)
	}
	// "… eklememiş ve alışveriş de yapmamış" goes on with the period before.
	slices.SortFunc(all, func(a, b *condition) int { return a.first - b.first })
	for i, c := range all {
		if i > 0 && c.also && c.noPeriod {
			if days, has := all[i-1].values["last_days"]; has {
				c.values["last_days"], c.noPeriod = days, false
			}
		}
	}
	return all, fine
}
