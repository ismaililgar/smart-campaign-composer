# 09: Mock provider

**What to build:** SMS ve e-posta servisini taklit eden, mükerrer kontrolü yapan ve gerçekçi hatalar üreten ayrı bir servis `docker compose up` ile gelir.

**Blocked by:** 01 (İskelet)

**Status:** ready-for-agent

- [ ] Idempotency key zorunludur; kontrol ve kayıt tek atomik adımdır. Aynı key eşzamanlı gelse de tek mesaj iletilir ve ilk sonuç döner
- [ ] Aynı key farklı içerikle gelirse reddedilir
- [ ] Key kayıtları kendi ayrı veritabanındadır ve yeniden başlatmada kaybolmaz
- [ ] Key ile durum sorgulanabilir
- [ ] Kanal başına 100/sn sınırı uygulanır, aşımda 429 döner; alınan her istek zamanıyla kaydedilir
- [ ] `Retry-After` hem saniye hem HTTP tarihi formatında gelir
- [ ] Geçici hata, kalıcı hata, gecikme, rastgele 429 ve "kabul etti ama bağlantı koptu" oranları ortam değişkeniyle ayarlanır; varsayılanlar `DECISIONS.md` ile aynıdır
- [ ] Testler rastgelelik olmadan istenen hatayı seçebilir
