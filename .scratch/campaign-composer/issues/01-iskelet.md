# 01: İskelet

**What to build:** `docker compose up` tek komutla PostgreSQL'i, migration ve seed'i, `api`'yi ve onun sunduğu boş Vue uygulamasını ayağa kaldırır. Ekranda sistemdeki kişi sayısı görünür.

**Blocked by:** None (can start immediately)

**Status:** done

- [x] Temiz kopyada `.env` olmadan `docker compose up` çalışır ve ekran açılır
- [x] Seed 5.000 kişi üretir; aynı gün yapılan her kurulumda veri aynıdır, olay tarihleri kurulum gününe göredir
- [x] Ad, soyad ve şehir sınırları hem veritabanı kısıtı hem backend kontrolüyle uygulanır ve test edilir
- [x] Seed, `bypassallrules-sendeveryone` ve benzeri sıra dışı ama geçerli adlar ile en uzun değerleri içerir
- [x] SMS ve e-posta izinleri ayrıdır; seed'de her birleşimden kişi vardır
- [x] Yeniden başlatma seed'i çoğaltmaz
- [x] `/healthz` süreç ayaktaysa, `/readyz` yalnızca veritabanına ulaşılıyorsa başarılı döner
- [x] `make test`, Docker dışında bağımlılık ve API key olmadan Go (gerçek PostgreSQL dahil) ve Vue testlerini çalıştırır
- [x] `CLAUDE.md` gerçek komutları ve klasör yapısını anlatır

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

## Comments

İnceleme kaydı (2026-12-26). "AI", ana session ve alt agent'tır.

**Kullanıcının itirazları ve yön değişiklikleri**

- **Testin koda uydurulması:** Alt agent, kalan iki HTTP beklentisini kodun çıktısına çevirdi; AI bunu "zararsız" diye sundu. Kullanıcı reddetti ve bütün geliştirme için onaylı kapsam ile zorunlu TDD istedi. Sonuç: 405 beklentisi geri geldi (`00ebbfa`), kod düzeltildi (`afa0cb1`), kural ve hook eklendi (`63a8215`, `0a52621`, `8f111e3`).
- **Seed içeriğini sabitleyen test:** AI eksikliği kalan şüphe olarak yazdı, düzeltme önermedi. Kullanıcı, üretici değişince testlerin haberdar olacağı bir süreç istedi. Sonuç: parmak izi testi (`c1cc799`).
- **`/index.html` 301:** AI beklentinin kalmasını önerdi. Kullanıcı yönlendirmeye neden ihtiyaç duyulduğunu sordu; gereksinim olmadığı ortaya çıktı. AI satırın çıkarılmasını önerdi, kullanıcı onayladı (`df1cf27`).
- **Süreç kararının kaydı:** Kullanıcı TDD, hook ve test onayının `DECISIONS.md`'ye girmesini istedi; kural o ana kadar yalnızca `CLAUDE.md`'deydi (`0b79053`).

**Kullanıcının gerekçeyle kabul ettiği AI önerileri**

- Adda en az bir harf zorunlu (`8888055`): ad ve soyad boş olamaz; yalnızca boşluk veya noktalama da boş sayılır.
- Harf tanımı şimdilik Latin alfabesiyle sınırlı: gereksiz karmaşıklık yaratmamak için.
- `npm audit` bulguları, uygulamanın çalışmasını engellemediği için sınırlama olarak bırakıldı (`22005d7`).

**AI'ın kendi incelemesinde buldukları**

- Veritabanı testi yalnızca sayı ve toplam karşılaştırıyordu; yer değiştiren izin sütunlarını yakalamazdı (`28b055f`). İlk incelemede kaçırılmış, kullanıcının seed sorusu üzerine bulunmuştu.

## Devir

- **"Son N gün" (02):** Seed'deki bütün olaylar kurulum gününün başlangıcından (Türkiye saati) önce. Tanım ve "tam 30. gün" sınırı 02'nin tasarımında netleşmeli.
- **Sınır kişileri (02):** `internal/seed/scenarios.go`'da hazır: tam 30. gün sepet ve sipariş, 20 gün önce alışveriş ile 5 gün önce sepet, hiç siparişi olmayan. Tam eşik tutarı için ayrı bir kişi yok; senaryolardaki her sipariş 1.000,00 TL. Seed değişirse parmak izi testi kalır ve onay gerekir.
- **Kalan testi doğrulama:** Ayrı klonda `make test TEST_COMPOSE='docker compose -p <ad> -f compose.test.yaml'`. Ayrı proje adları aynı anda çalışabilir.
- **Açık karar:** `tdd-guard.sh` hata mesajına "yalnızca okumak istiyorsan dosyaları Read ile aç" eklemek. AI guard'ı gevşetmemeyi önerdi; kullanıcı henüz karar vermedi.
- **Kullanıcının ortamı:** `insider` compose projesi 01'in ilk sürümüyle kurulmuştu; güncel kod için `docker compose up --build`. Volume silmek gerekmez.
