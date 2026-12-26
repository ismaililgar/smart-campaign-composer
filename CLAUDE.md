# CLAUDE.md

## Komutlar

Host'ta yalnızca Docker ve `make` gerekir; Go ve Node container içinde çalışır.

| Komut | Ne yapar |
|---|---|
| `docker compose up --build` | PostgreSQL'i ve `api`'yi başlatır: http://127.0.0.1:8080. Kod değişikliğinden sonra `--build` gerekir. |
| `docker compose down` | Durdurur; veri `pgdata` volume'unda kalır. |
| `docker compose down -v` | Veriyi de siler; sonraki başlatmada seed o güne göre yeniden üretilir. |
| `make test` | Vue tip kontrolü ve testleri, `go vet`, Go testleri (gerçek PostgreSQL ile). Kendi container, network ve image'larını sonunda siler; geliştirme veritabanına dokunmaz. |
| `make test-mutation` | Koda bilerek tek tek hata ekler; Segment kuralı senaryo testleri (karşılaştırma testi hariç) birini yakalamazsa veya listedeki satır koda uymuyorsa kalır. `make test` ile aynı anda çalışabilir. |

Uç noktalar: `/healthz`, `/readyz`, `/api/people/count`.

## Yapı

```
cmd/api/            api süreci: migration + seed, HTTP sunucusu
internal/person/    Kişi kuralları (ad, soyad, 81 il); persontest/ Go ve DB'nin ortak örnekleri
internal/calendar/  Türkiye takvim günü
internal/segment/   Segment kuralı: ağaç, doğrulama, Türkçe açıklama (Claude, HTTP ve DB bilmez)
internal/seed/      referans günden 5.000 sahte Kişi üreten saf kod
internal/db/        migrations/*.sql, kurulum (tek transaction), sorgular, kuraldan SQL; dbtest/ test veritabanı
internal/httpapi/   JSON uçları, health check'ler, derlenmiş Vue'nun sunumu
web/                Vue 3 + TypeScript + Vite + Vue Router
tools/mutation/     `make test-mutation`: eklenecek hataların listesi ve çalıştırıcısı
compose.yaml        geliştirme ortamı
compose.test.yaml   yalnızca `make test` ve `make test-mutation`
```

## Kod kuralları

- Kod tanımlayıcıları İngilizce; arayüz metinleri ve dokümanlar Türkçe. Terimler `GLOSSARY.md`'den.
- Backend: `net/http`, `pgx`, elle yazılmış SQL; web framework ve ORM yok. Frontend'de state veya bileşen kütüphanesi yok.
- Ad/soyad kuralı ve il listesi hem Go'da (`internal/person`) hem migration'da durur; biri değişirse diğeri de değişir, testler ayrışmayı yakalar.
- Uygulanmış migration dosyası değiştirilmez; yeni numaralı dosya eklenir.
- Para `bigint` kuruş olarak tutulur.
- Seed çıktısının parmak izi `internal/seed/fingerprint_test.go`'da sabittir: değer yalnızca veri bilerek değiştirilecekse, kullanıcı onayıyla ve üreticiden önceki `test:` commit'inde güncellenir (bkz. TDD).
- Veritabanı testleri `dbtest.New` ile kendi boş veritabanını açar; sunucu yoksa atlanmaz, kalır.

## Agent skills

### Issue tracker

Ticket'lar `.scratch/<feature>/issues/` altında yerel markdown dosyalarıdır ve commit'lenir. Bkz. `docs/agents/issue-tracker.md`.

### Domain docs

Single-context: kökte `GLOSSARY.md`, `DECISIONS.md` ve `docs/adr/`. Bkz. `docs/agents/domain.md`.

## Çalışma kuralları

### Ticket uygulama düzeni

Ana session yönetir, kodu alt agent yazar, her ticket'ı kullanıcı onaylar.

- **Ana session (Opus 5.6):** tasarım notu, inceleme, sunum.
- **Alt agent (Sonnet 5.6, `model: sonnet` ile başlatılır):** test ve kod.

1. **Seçim:** Ana session, `.scratch/campaign-composer/issues/` altında bağımlılıkları `done` olan en küçük numaralı ticket'ı tek bir alt agent'a verir. Ticket'lar paralel uygulanmaz.
2. **Tasarım notu (yalnızca 02, 03, 08, 10):** Ana session koddan önce en fazla bir sayfalık teknik tasarımı ticket dosyasına `## Tasarım` başlığıyla ekler. Kullanıcı onaylamadan uygulamaya geçilmez. Diğer ticket'lar doğrudan uygulanır.
   - 02: kural ağacının yapısı ve domain'in sınırları.
   - 03: mock ve gerçek Claude'un ortak LLM arayüzü ve tool döngüsü.
   - 08: kampanya ve mesaj tabloları, durum geçişleri; 10-15'i taşıyacak şekilde.
   - 10: kiralama, deneme kaydı ve rate limit satırının birlikte işleyişi; 11 ve 12'yi de kapsar.
3. **Uygulama:** Alt agent ticket'ı, varsa tasarım notunu, `DECISIONS.md`'yi, `GLOSSARY.md`'yi ve ilgili ADR'leri okur; aşağıdaki TDD kuralına göre `tdd` skill'i ile çalışır ve küçük commit'ler atar. Dokümanlarda cevabı olmayan, davranışı değiştiren veya tasarım notundan sapmayı gerektiren bir konuda tahmin yürütmez, durup sorar. Sonunda verdiği kararları, emin olmadığı yerleri ve test çıktısını raporlar.
4. **Agent incelemesi:** Ana session rapora güvenmez: diff'in tamamını kendisi okur, `make test`'i kendisi çalıştırır kabul ölçütlerini tek tek kontrol eder ve TDD sırasını commit geçmişinden doğrular. Bulduğu sorunları kullanıcıya getirmeden önce düzelttirir. Kapsamı karşılamayan ticket kullanıcıya sunulmaz.
5. **Sunum:** Ana session sonucu açıkça paylaşır: ne yapıldı, commit aralığı, değişen dosyalar, test çıktısı, nasıl deneneceği, incelemede bulunup düzeltilenler, alınan kararlar ve kalan şüpheler.
6. **Kullanıcı incelemesi ve kapanış:** Kullanıcı kendi incelemesini bağımsız yapar; neye bakacağına kendisi karar verir. İki tarafın bulguları birleştirilir, gereken düzeltmeler yeni commit olur. Kullanıcı onaylayınca ticket `done` olur.
7. **Devir:** Her ticket'ın ayrı bir ana session'ı vardır. Ticket `done` olunca ana session, ticket dosyasına en fazla 15 satırlık `## Devir` bölümünü yazıp commit'ler ve kullanıcıya sonraki ticket'ın başlangıç promptunu verir. Sıradaki ticket'a aynı session'da başlanmaz; kullanıcı `/clear` yapıp promptu yapıştırır.
   - Devre yalnızca repoda başka yerde yazmayan bilgi girer: açık kararlar, sonraki ticket'ı etkileyen noktalar, işe yarayan yöntemler. Kararlar ve inceleme kaydı tekrarlanmaz.
   - Yeni ana session işe önceki ticket'ın `## Devir` bölümünü okuyarak başlar.

Context'i küçük tutmak için alt agent raporları kısa olur; uzun çıktılar dosyaya yazılır ve yalnızca gereken satırlar okunur. Bu, diff'in tamamını okuma kuralını değiştirmez.

Agent incelemesi her ticket'ta tamdır. Kullanıcı incelemesi için başlangıç önerisi (bağlayıcı değil):

- **Satır satır:** 02, 03, 08, 09, 10, 11, 12, 16.
- **Çalıştırıp deneyerek:** Diğerleri.

### TDD

Her session ve alt agent için, bütün geliştirme boyunca geçerlidir. İstisnasına yalnızca kullanıcı karar verir.

1. **Kapsam önce:** Koddan önce test listesi ticket dosyasına `## Test kapsamı` başlığıyla yazılır: hangi durum, beklenen sonuç, dayandığı gereksinim. Kullanıcı onaylamadan test veya üretim kodu yazılmaz. Beklenen sonuç gereksinimden gelir, kodun çıktısından değil.
2. **Kırmızı:** Her davranış için önce test yazılır, çalıştırılır ve beklenen nedenle (derleme hatası değil, assertion) kaldığı görülür. Test tek başına `test:` commit'i olur. Derlenmesi için gereken davranışsız iskelet ondan önce `chore:` ile girer.
3. **Yeşil:** Testi geçirecek kadar kod yazılır. `feat:` veya `fix:` commit'i kalan testi gösterir: `Red-Test: <hash>`. Sonra sıradaki davranışa geçilir.
4. **Beklenti kilitlidir:** Kod testi geçmiyorsa kod düzeltilir. Testin yanlış olduğu düşünülüyorsa test değiştirilmez; durulur ve gereksinim, beklenen ve gerçek sonuç kullanıcıya sunulur. Kullanıcı onaylarsa test ayrı commit'te `Test-Change-Approved: <gerekçe>` satırıyla değişir.
5. **Sabitleme testi:** Var olan doğru davranışı koruyan test baştan geçer. Raporda böyle belirtilir ve kod geçici olarak bozularak testin kaldığı gösterilir.
6. **Doğrulama:** Ana session `Red-Test` commit'lerini ayrı bir kopyada çalıştırıp testlerin gerçekten kaldığını görür ve `Test-Change-Approved` satırlarının hepsini sunumda listeler.

`.githooks/commit-msg` 2-4'teki commit düzenini zorunlu kılar; `.claude/hooks/tdd-guard.sh` Claude'un bunu atlamasını engeller. Claude Code session'ı açılırken git hook'u kendisi etkinleşir; elle: `git config core.hooksPath .githooks`. Hook'un testi: `.githooks/test.sh`. Hook, testin gerçekten kaldığını veya onayın gerçekten verildiğini bilemez; bunları 6. adım denetler.

**Kapsamın yeterliliği:** Test kapsamı tek bir örnek brief'e göre kurulmaz. Sonlu listeler (alanlar, operatörler, durumlar) örneklenmez, tamamı denenir. Segment kuralı kodunu değiştiren işlerde ve 08, 10, 11, 12, 15'te mutasyon listesi de genişletilir; ana session incelemede `make test-mutation`'ı çalıştırır, yakalanmayan hata kalmadan ticket kullanıcıya sunulmaz.

### Karar ve yön değişikliği kaydı

- Kullanıcı bir AI önerisini reddettiğinde, gerekçesini söyleyerek kabul ettiğinde, incelemede hata bulduğunda veya kendi kararıyla yön değiştirdiğinde bu, ilgili kayda yazılır: teknik ve süreç kararları `DECISIONS.md`'ye, ticket'a özgü inceleme bulguları ticket'ın `## Comments` bölümüne.
- Kayıt şunları söyler: AI ne önerdi veya yaptı, kullanıcı neyi hangi gerekçeyle reddetti, değiştirdi veya kabul etti, sonuç ne oldu (varsa commit). `DECISIONS.md`'de bu, kararın sonundaki "Kullanıcı ..." satırıdır.
- Kimin ne yaptığı olduğu gibi yazılır: AI'ın bulduğu hata kullanıcıya, kullanıcının bulduğu AI'a mal edilmez; kabul edilen öneri itiraz gibi gösterilmez. Kullanıcının söylemediği gerekçe eklenmez; yalnızca "uygun" dediyse satır yazılmaz.
- Kayıt, yönlendirmenin geldiği turda yazılıp commit'lenir; kararın son hali onay bekliyorsa önce ticket'ın `## Comments` bölümüne girer, onaylanınca `DECISIONS.md`'ye işlenir. Yazmadan önce kullanıcının mesajı yeniden okunur ve söylediği gerekçenin kayıtta olduğu kontrol edilir. Yanıt `Kayıt: <ne yazıldı, nereye, commit>` satırıyla biter; kaydedilecek bir şey yoksa satır yazılmaz.

### Commit düzeni

- Küçük ve anlamlı commit'ler at; her anlamlı adımdan sonra commit'le.
- Bir commit tek davranış içerir. Lock ve üretilmiş dosyalar hariç yaklaşık 200 satırı aşacaksa bölünür; bağımlılık kurulumu ayrı commit olur. Olduğu gibi kopyalanan dosyalar (skill'ler, `ai-sessions/`) bu sınıra girmez.
- Geçmişe dokunma: squash, rebase, amend ve force push yok. Hata yeni bir commit ile düzeltilir.

### ai-sessions/

- Bu projedeki tüm Claude Code session'larının ham `.jsonl` dosyaları burada durur. Kaynak: `~/.claude/projects/` altında bu projeye ait dizin.
- Alt agent kayıtları da dahildir: aynı dizinde `<session>/subagents/` altındaki `.jsonl` dosyaları. Kopyada hangi session'a ait oldukları dosya adından anlaşılır.
- Yalnızca kullanıcı "kaydet" dediğinde kopyala.
- Özetleme, yeniden yazma, konuşma silme yok. Yalnızca şunları maskele: e-posta ve isim gibi kişisel veriler, yerel yollardaki kullanıcı adı (`/Users/<kullanıcı adı>` ve `-Users-<kullanıcı adı>-`), API key ve token'lar.
- Maskelemeden sonra her satır geçerli JSON kalmalı; commit'ten önce doğrula.
- Dosya adları zaman damgasıyla başlar ve kronolojik sıralanır.
- Açık session'ın dosyası hâlâ yazılıyordur. Her "kaydet"te, son kopyanın session bittikten sonra alınması gerektiğini hatırlat.
