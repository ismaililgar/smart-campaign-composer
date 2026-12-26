# 03: Net brief'ten segmente

**What to build:** Pazarlamacı net bir brief yazar; mock LLM tool'larla segment önerir; ekranda okunur koşullar ve kişi sayısı görünür.

**Blocked by:** 02 (Segment kuralı)

**Status:** ready-for-agent

- [ ] Brief gönderilince kampanya kaydı backend tarafından açılır; Claude'un kampanya yaratma veya gönderim tool'u yoktur
- [ ] LLM arayüzü mock ve gerçek uygulama için ortaktır; segment aşamasında yalnızca `propose_segment`, `ask_clarification` ve `report_unsupported` tanımlıdır
- [ ] LLM düz liste üretir; bağlantı katmanı ağaca çevirir. Birden çok kök, döngü ve olmayan üst öğe reddedilir
- [ ] Geçersiz kuralda hatalar LLM'e döner ve düzeltebilir; döngü 5 adımda biter ve ekranda anlaşılır hata görünür
- [ ] `propose_segment` sonucu yalnızca kişi sayısı döner; hiçbir kişi verisi LLM'e gitmez ve bu test edilir
- [ ] Brief sistem talimatlarından ayrı, güvenilmeyen veri olarak iletilir
- [ ] Mock LLM şehir, gün sayısı, sepet, alışveriş, sipariş sayısı, harcama ve indirim oranı kalıplarını tanır; tanımadığında segment uydurmaz, örnek brief'leri gösterir
- [ ] Ekranda mock LLM kullanıldığı yazar
- [ ] Herkesi kapsayan kuralda (koşulsuz veya 02'deki `Everyone` işareti) belirgin "herkese" uyarısı çıkar; seçilen ve ulaşılabilir kişi sayıları birlikte gösterilir
- [ ] Kaydedilen kural her okunduğunda yeniden doğrulanır; geçersiz kayıt hata verir, kişi seçmez ve "herkes"e dönüşmez
- [ ] Kampanyalar listede görünür ve sayfa yenilenince kaldığı yerden açılır
