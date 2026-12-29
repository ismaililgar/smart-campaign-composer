package mockllm_test

import (
	"testing"

	"campaign-composer/internal/segment"
)

// Row 21: a word that may say who is meant is never guessed.
func TestAWordThatMaySayWhoIsMeantStops(t *testing.T) {
	for _, brief := range []string{
		"Öğretmenler hariç İstanbul'daki müşterilere indirim gönder",
		"VIP üyeler dışında İstanbul'daki müşterilere indirim gönder",
		"Son 7 günde sipariş verenleri çıkarıp İstanbul'daki müşterilere indirim gönder",
		"Son 30 günde alışveriş yapmayanlara değil, son 30 günde alışveriş yapanlara mesaj gönder",
		"İstanbul'da yaşayan veya son 30 günde sepetine ürün eklemiş olanlara duyuru gönder",
		"İstanbul'da yaşayan ya da en az 3 sipariş veren müşterilere duyuru gönder",
		"Ne son 90 günde sipariş vermiş ne de son 30 günde sepete ürün eklemiş üyelere mesaj gönder",
		"Sadık müşterilerimize İstanbul'daki mağaza için indirim gönder",
		"İstanbul'daki sadık müşterilere indirim gönder",
		"İstanbul'daki aktif kullanıcılara indirim gönder",
		"Büyük şehirlerde yaşayan müşterilere indirim gönder",
		"İstanbul civarındaki müşterilere indirim gönder",
		"Kadıköy'de yaşayan müşterilere indirim gönder",
		"Beşiktaş'taki son 30 günde alışveriş yapan müşterilere indirim gönder",
		"İstanbul'daki 3 çocuklu müşterilere indirim gönder",
		"İstanbul'daki uygulamayı indirmeyen müşterilere indirim gönder",
		"İstanbul'da tek seferde 1.000 TL'den fazla harcayan müşterilere indirim gönder",
		"SMS izni olan İstanbul'daki müşterilere indirim gönder",
	} {
		for _, written := range variants(brief) {
			stopped(t, written)
		}
	}
}

// Row 21.
func TestGenderAndAgeAreUnsupported(t *testing.T) {
	for word, brief := range map[string]string{
		"kadın":     "İstanbul'daki kadın kullanıcılara indirim gönder",
		"kadınlara": "İstanbul'daki kadınlara indirim gönder",
		"erkek":     "Son 30 günde alışveriş yapan erkek müşterilere indirim gönder",
		"bayan":     "Bayan müşterilere indirim gönder",
		"bay":       "Ankara'daki bay müşterilere indirim gönder",
		"kız":       "İzmir'deki kız öğrencilere indirim gönder",
		"yaşından":  "25 yaşından büyük müşterilere indirim gönder",
		"genç":      "İstanbul'daki genç müşterilere indirim gönder",
	} {
		for _, written := range variants(brief) {
			unsupported(t, written, word)
		}
	}
}

// Row 21.
func TestOtherChannelsAndLanguagesAreUnsupported(t *testing.T) {
	for word, brief := range map[string]string{
		"WhatsApp":  "İstanbul'daki müşterilere WhatsApp mesajı gönder",
		"push":      "İstanbul'daki müşterilere push gönder",
		"bildirim":  "İstanbul'daki müşterilere bildirim gönder",
		"İngilizce": "İstanbul'daki müşterilere İngilizce mesaj gönder",
		"Almanca":   "İstanbul'daki müşterilere Almanca e-posta gönder",
	} {
		unsupported(t, brief, word)
	}
}

// Row 21: words in quotation marks are the text of the message, unless they may
// say who is meant.
func TestAQuoteThatMaySayWhoIsMeantGivesNoRule(t *testing.T) {
	for _, quote := range []string{
		"sadece Ankara da yaşayanlara özel", "yalnız Ankara için geçerli", "aktif müşterilere özel",
		"son 60 günde alışveriş yapanlara", "Van'daki dostlarımıza selam",
	} {
		noRule(t, "Son 30 günde alışveriş yapan müşterilere '"+quote+"' mesajı gönder")
		noRule(t, "Tüm müşterilere '"+quote+"' mesajı gönder")
	}
	wantSet(t, "Son 30 günde alışveriş yapan müşterilere 'yaz geldi, fırsatları kaçırma' mesajı gönder",
		days(segment.Purchased, segment.InLastDays, 30))
}
