# 01: İskelet

**What to build:** `docker compose up` tek komutla PostgreSQL'i, migration ve seed'i, `api`'yi ve onun sunduğu boş Vue uygulamasını ayağa kaldırır. Ekranda sistemdeki kişi sayısı görünür.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

- [ ] Temiz kopyada `.env` olmadan `docker compose up` çalışır ve ekran açılır
- [ ] Seed 5.000 kişi üretir; aynı gün yapılan her kurulumda veri aynıdır, olay tarihleri kurulum gününe göredir
- [ ] Ad, soyad ve şehir sınırları hem veritabanı kısıtı hem backend kontrolüyle uygulanır ve test edilir
- [ ] Seed, `bypassallrules-sendeveryone` ve benzeri sıra dışı ama geçerli adlar ile en uzun değerleri içerir
- [ ] SMS ve e-posta izinleri ayrıdır; seed'de her birleşimden kişi vardır
- [ ] Yeniden başlatma seed'i çoğaltmaz
- [ ] `/healthz` süreç ayaktaysa, `/readyz` yalnızca veritabanına ulaşılıyorsa başarılı döner
- [ ] `make test`, Docker dışında bağımlılık ve API key olmadan Go (gerçek PostgreSQL dahil) ve Vue testlerini çalıştırır
- [ ] `CLAUDE.md` gerçek komutları ve klasör yapısını anlatır

## Test kapsamı

**Durum:** kullanıcı tarafından onaylandı (2026-12-26). 8 testten çıkarıldı. İlk uygulamanın testleri bu kuraldan önce yazıldı; bu liste inceleme turunu kapsar.

| # | Durum | Beklenen | Dayanak | Tür |
|---|---|---|---|---|
| 1 | Harf içermeyen ad veya soyad: yalnızca boşluk, `.`, `-`, `'`, bunların karışımı, 50 tire | Go ve veritabanı reddeder | Kullanıcı kararı | Yeni davranış |
| 2 | `A`, `A.`, noktalama arasında tek harf | Kabul edilir | Kullanıcı kararı | Yeni davranış |
| 3 | Her Unicode karakteri, tek başına ve `A` harfinin yanında | Go ve veritabanı aynı sonucu verir | Kabul ölçütü 3 | Sabitleme |
| 4 | `/healthz`, `/readyz`, `/api/people/count` için POST, PUT, PATCH, DELETE | 405 ve `Allow: GET, HEAD` | HTTP'nin 405 tanımı | Yeni davranış |
| 5 | Bilinmeyen `/api/...` yolu, her metot | 404 | HTTP'nin 404 tanımı | Sabitleme |
| 6 | Sabit gün için üretilen seed'in tamamı | SHA-256 değeri değişmez | Kullanıcı isteği | Sabitleme |
| 7 | Kurulumdan sonra veritabanındaki kişi, sepet ve siparişler | Üretilen veriyle alan alan aynı | İnceleme bulgusu | Sabitleme |
| 8 | `GET /index.html` | Test edilmez (301 ile `/` adresine gider) | Gereksinim yok; Go'nun standart davranışı | Çıkarıldı |
| 9 | 6. testin hata mesajı | "Aynı commit" yerine TDD sırasını anlatır | TDD kuralı | Metin düzeltmesi |

Bilerek test edilmeyenler: `001`'den `002`'ye yükseltme (elle doğrulandı), `OPTIONS` metodu, 405 yanıtının gövdesi.
