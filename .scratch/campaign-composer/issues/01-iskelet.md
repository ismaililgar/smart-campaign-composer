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
