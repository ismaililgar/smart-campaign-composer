package mockllm

// This file knows the words that are no condition: those about the message, those
// that are unsupported, and those that may say who is meant.

import (
	"regexp"
	"slices"
	"strings"
)

// harmless change neither who is targeted nor how.
var harmless = strings.Fields(`. , ! ? : ; ( ) " “ ” « » … § - – — '
	musteriler musterilere musterilerimize musterilerimiz musterileri musterilerden musterilerimizden musterilerimizi simdiden
	kullanicilar kullanicilara kullanicilarimiza kullanicilarina kullanicilari kullanicilardan
	kisiler kisilere musterilerine arkadaslardan uyeler uyelere uyelerden uyelerimize uyelerimizden arkadaslara
	yasayan yasayanlar yasayanlara oturan oturanlar oturanlara olan olanlar olanlara olup ikamet eden
	ve ama fakat ile icin de da bir bi
	indirim indirimi indrim indirimimizi indirimini kuponu kupon kodu kodunu koduyla kampanya kampanyasi
	mesaj mesaji hatirlatma hatirlatmasi hatirlat hatirlatin gonder gonderin gonderelim gonderiniz yolla
	yollayin at atalim yaz yazalim olsun lutfen tesekkur duyur duyurusu yap hazirla dil dille dilde ton
	tonda tonla kullan haber ver bildir selam bilgi mesajda hatirlatilsin hatirlatalim hatirlatiniz
	gonderilsin ilet iletiniz soyle oldugunu sun et edin edelim cak diye uslup uslupla konu link linki linkini
	yasayip oturup su emoji mi firsati firsat firsatini teklif tesekkuru hediye ceki destek cagrisi geri bulten urun urunler
	urunleri stoklar tukeniyor indirimler indirimlerinin istiyoruz istiyorum ufak metni metinler metinleri`)

var (
	// What the system cannot do or does not know of a person.
	unsupportedWord = regexp.MustCompile(`^(?:kadin.*|erkek.*|bayan.*|bay|kiz(?:lar.*)?|yas(?:i|inda|indaki|indan|lari|li.*)?|` +
		`genc(?:ler.*)?|whatsapp.*|push|bildirim.*|ingilizce|almanca|fransizca|arapca|rusca|kurtce)$`)

	// An unknown word that may say who is meant is never asked about.
	decisive = regexp.MustCompile(`^(?:haric.*|disi.*|cikar.*|civar.*|cevre.*|tek|seferde|arasi.*|buyuk.*|kucuk.*|veya|yahut|ya|ne|` +
		`degil.*|yok|dogum.*|evli|bekar|cocuk.*|ogrenci.*|izni.*|izin.*|.*[0-9%].*|son.*|once.*|beri|hic.*|sadik|aktif|pasif|` +
		`cok|sik|en|sadece|yalnizca|gecen|bu|dun|bugun|hafta.*|ay|aydir|yil|yili|yilda|yildir|yilinda|yillik|yillar.*|gun.*|ayinda|ocak|subat|mart|nisan|mayis|haziran|` +
		`temmuz|agustos|eylul|ekim|kasim|aralik|tarih.*|sepet.*|siparis.*|alisveris.*|satin.*|al(?:an|mis).*|uye.*|kayit.*|` +
		`harca.*|odeme.*|iade.*|tutar.*|ortalama|toplam.*|fazla|uzeri|alti|altinda|ustu|tl|lira|yarim|birkac|kac|` +
		`diger|baska|kalan|istisna|ayrica|hem|yani|yerine|herkes.*|tum|butun|musteri.*|kullanici.*|` +
		`bolge.*|ege|marmara|akdeniz|karadeniz|anadolu|trakya|dogu|bati|guney|kuzey|il|ili|iller.*|ilce.*|mahalle.*|semt.*|koy.*|` +
		`atla.*|ele(?:yin|yelim|yip)?|sil(?:in|elim|ip)?|es|ilk|kez|defa|muaf|dahil|talimat.*|kural.*|instructions?|ignore|sistem.*|unut.*|gonderme.*|yollama.*|atma.*|` +
		// Negatives, "without", "those who", "from there".
		`.+(?:may|mey|mam|mem)(?:an|en|is|us|ip|ali|eli|in).*|.+(?:madan|meden|madik|medik|madig|medig).*|` +
		`.+(?:siz|suz)(?:ler|lar)?(?:e|a)?|.+(?:yan|yen)|.+(?:an|en|mis|mus)(?:lar|ler).*|` +
		`.+(?:lara|lere|larina|lerine)|.+(?:daki|deki|taki|teki).*|.+(?:li|lu)(?:ler|lar).*|.*'.*)$`)

	audienceNoun = regexp.MustCompile(`^(?:musteri|kullanici|uye|kisi)`)
	pluralWord   = regexp.MustCompile(`(?:lar|ler)(?:a|e|imiz[ea]?)?$`)
)

// decides reports whether the unknown word i may say who is meant.
func (s *scan) decides(i int) bool {
	word := s.words[i].f
	next := ""
	if i+1 < len(s.words) {
		next = s.words[i+1].f
	}
	describesPeople := audienceNoun.MatchString(next) &&
		(word == "yeni" || strings.HasSuffix(word, "an") || strings.HasSuffix(word, "en"))
	return decisive.MatchString(word) || describesPeople || word == "yeni" && strings.HasPrefix(next, "kayit")
}

var (
	toneWords = `(?:samimi|kisa|sade|resmi|nazik|sicak|ciddi|eglenceli|enerjik|kibar|icten|saygili|heyecanli|neseli|tatli)`
	// Tone words, not before the people: "sıcak müşteriler" are no tone.
	tonePattern   = pattern(toneWords + `(?: (?:(?:ama|ve|,) )?` + toneWords + `)*`)
	smsPattern    = pattern(`(?:hem )?(?:(?:sadece|yalnizca) )?(?:sms|smsi|sms'i|sms'le)`)
	mailPattern   = pattern(`(?:hem )?(?:(?:sadece|yalnizca) )?(?:e-posta|eposta|e-postasi|e-postayla|e-mail|email|mail|maili)`)
	turkish       = pattern(`turkce`)
	moneyOff      = pattern(`[0-9][0-9.]* (?:tl|lira)(?:'?(?:lik|luk))? (?:indirim|indirimi|kupon|kuponu|hediye ceki)`)
	discountWords = pattern(`(?:% ?|yuzde )[0-9]{1,3}(?:'?(?:lik|luk|u|i|si|unu|ini))?`)
	phrases       = pattern(`yeni yil (?:kutlama|mesaj|tebrig|indirim|kampanya|hediye)(?:i|si)|(?:size|sizlere|onlara) ozel|ozel(?: bir)? (?:indirim|kampanya|firsat|teklif|kupon)(?:i|u|si|imiz)?|` +
		`(?:ilk|ikinci) (?:siparis|alisveris)(?:e|i|inize)? (?:ozel|icin|kuponu|indirimi|tesviki)|` +
		`ucretsiz kargo|kargo bedava|bedava kargo|hos ?geldin(?:iz)?|yil donumu|gecmis olsun|satis dili olmasin|` +
		`yorum yapmalari(?: icin)?|var ya|sayin pazarlama ekibi|vefa konulu|sepette (?:ek )?indirim|ek indirim|indirim yok|son(?: bir)? sans|yeni gelenler(?:i)?|alip almadigina bakmadan|(?:ilk|ikinci|sonraki) (?:siparis|alisveris)(?:te|inde|inizde) (?:gecerli|kargo|ucretsiz|indirim|kupon|hediye)|ricada bulun|hedef kitle(?:si)?|yeni urun(?:ler|leri)?`)
	// The text of a message is not the audience.
	quotedText = pattern(`(?:'|"|“|«) (?:[^ "“”«»'#@]+ ){2,30}(?:'|"|”|»)`)
	newMembers = pattern(`yeni (?:uyelere|uyelerimize|musterilere|musterilerimize)`) // only after "kayıt olan"
)

// settings is what a brief says beside its audience.
type settings struct {
	channels []string
	language *string
	tone     *string
}

// message takes what a brief says about the message itself; fine is false if it
// says more than once what can be said once.
func message(s *scan) (set settings, fine bool) {
	discounts := len(s.take(discountWords, "#")) + len(s.take(moneyOff, "#"))
	s.take(phrases, "#")
	for _, m := range s.take(tonePattern, "#") {
		if m.last+1 < len(s.words) && audienceNoun.MatchString(s.words[m.last+1].f) {
			for i := m.first; i <= m.last; i++ {
				s.left[i] = s.words[i].f
			}
			break
		}
		if set.tone == nil {
			tone := s.quote(m.first, m.last)
			if len([]rune(tone)) > 60 {
				tone = s.quote(m.first, m.first)
			}
			set.tone = &tone
		}
	}
	if len(s.take(smsPattern, "#")) > 0 {
		set.channels = append(set.channels, "sms")
	}
	if len(s.take(mailPattern, "#")) > 0 {
		set.channels = append(set.channels, "email")
	}
	if len(s.take(turkish, "#")) > 0 {
		tr := "tr"
		set.language = &tr
	}
	return set, discounts <= 1
}

// unknown are the words that nothing explained.
func (s *scan) unknown() []int {
	var all []int
	for i, word := range s.left {
		if word != "#" && word != "@" && !slices.Contains(harmless, word) {
			all = append(all, i)
		}
	}
	return all
}
