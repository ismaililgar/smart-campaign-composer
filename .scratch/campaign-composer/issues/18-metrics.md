# 18: Metrics

**What to build:** `/metrics`, tüm worker'ların toplamını Prometheus formatında gösterir.

**Blocked by:** 12 (Hatalar ve retry)

**Status:** ready-for-agent

- [ ] Duruma ve kanala göre mesaj, retry ve 429 toplamları ile kuyruk uzunluğu veritabanından okunur
- [ ] Toplamlar worker yeniden başlasa da doğru kalır
- [ ] Provider ve Claude çağrı süreleri görünür
- [ ] Etiketlerde kişi verisi ve kampanya bazında sınırsız çoğalan değer yoktur
- [ ] Çıktının Prometheus formatına uyduğu test edilir
