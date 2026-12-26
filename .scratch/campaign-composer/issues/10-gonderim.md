# 10: Gönderim

**What to build:** Onaylanan kampanyanın mesajları iki worker tarafından gönderilir; worker çökse bile her mesaj tamamlanır ve kişiye bir kez ulaşır.

**Blocked by:** 08 (Onay), 09 (Mock provider)

**Status:** ready-for-agent

- [ ] Compose'da 2 worker çalışır; aynı mesajı aynı anda kiralayamazlar
- [ ] Kiralama 60 saniye, provider timeout'u 10 saniyedir; provider yanıtı beklenirken transaction açık değildir
- [ ] Her denemeden hemen önce izin ve kampanya durumu okunur; izin yoksa mesaj "atlandı: izin yok" olur ve provider çağrılmaz
- [ ] Aynı mesajın her denemesi aynı idempotency key'i ve aynı içeriği taşır
- [ ] Gönderim öncesinde ve provider yanıtından sonra çöken worker'ın mesajını diğeri tamamlar; provider tek iletim kaydeder
- [ ] Kiralaması dolmuş worker'ın geç sonucu yazılmaz
- [ ] Her deneme zamanı, sonucu ve nedeniyle kaydedilir
- [ ] Kapanma sinyalinde worker yeni iş almaz, elindekini bitirir
- [ ] Tüm mesajlar son duruma ulaşınca kampanya tamamlanır
- [ ] Mutasyon listesi bu ticket'ın kurallarıyla genişletilir ve `make test-mutation` geçer
