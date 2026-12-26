# CLAUDE.md

## Agent skills

### Issue tracker

Ticket'lar `.scratch/<feature>/issues/` altında yerel markdown dosyalarıdır ve commit'lenir. Bkz. `docs/agents/issue-tracker.md`.

### Domain docs

Single-context: kökte `GLOSSARY.md`, `DECISIONS.md` ve `docs/adr/`. Bkz. `docs/agents/domain.md`.

## Çalışma kuralları

### Ticket uygulama düzeni

Ana session yönetir, kodu alt agent yazar, her ticket'ı kullanıcı onaylar.

1. **Seçim:** Ana session, `.scratch/campaign-composer/issues/` altında bağımlılıkları `done` olan en küçük numaralı ticket'ı tek bir alt agent'a verir. Ticket'lar paralel uygulanmaz.
2. **Uygulama:** Alt agent ticket'ı, `DECISIONS.md`'yi, `GLOSSARY.md`'yi ve ilgili ADR'leri okur; `tdd` skill'i ile çalışır ve küçük commit'ler atar. Dokümanlarda cevabı olmayan ve davranışı değiştiren bir konuda tahmin yürütmez, durup sorar. Sonunda verdiği kararları, emin olmadığı yerleri ve test çıktısını raporlar.
3. **Doğrulama:** Ana session rapora güvenmez: diff'i kendisi okur, `make test`'i kendisi çalıştırır ve kabul ölçütlerini tek tek kontrol eder. Kullanıcıya yalnızca şunları verir: ticket'ın commit aralığı, değişen dosyaların tam listesi, test çıktısı ve uygulamanın nasıl deneneceği. Nereye bakılacağını önermez, kendi bulgularını ve endişelerini bu aşamada yalnızca "bulgum var" veya "bulgum yok" diye belirtir.
4. **Kullanıcı incelemesi:** Nereye bakacağına kullanıcı karar verir ve bulgularını önce o yazar. Ana session kendi bulgularını, alt agent'ın kararlarını ve emin olmadığı yerleri ancak bundan sonra, eksiksiz açıklar. Kullanıcı onaylamadan ticket `done` olmaz ve sıradakine geçilmez. Düzeltmeler yeni commit olur.

İnceleme derinliği:

- **Satır satır:** 02, 03, 08, 09, 10, 11, 12, 16.
- **Çalıştırıp deneyerek:** Diğerleri.

### Commit düzeni

- Küçük ve anlamlı commit'ler at; her anlamlı adımdan sonra commit'le.
- Geçmişe dokunma: squash, rebase, amend ve force push yok. Hata yeni bir commit ile düzeltilir.

### ai-sessions/

- Bu projedeki tüm Claude Code session'larının ham `.jsonl` dosyaları burada durur. Kaynak: `~/.claude/projects/` altında bu projeye ait dizin.
- Alt agent kayıtları da dahildir: aynı dizinde `<session>/subagents/` altındaki `.jsonl` dosyaları. Kopyada hangi session'a ait oldukları dosya adından anlaşılır.
- Yalnızca kullanıcı "kaydet" dediğinde kopyala.
- Özetleme, yeniden yazma, konuşma silme yok. Yalnızca şunları maskele: e-posta ve isim gibi kişisel veriler, yerel yollardaki kullanıcı adı (`/Users/<kullanıcı adı>` ve `-Users-<kullanıcı adı>-`), API key ve token'lar.
- Maskelemeden sonra her satır geçerli JSON kalmalı; commit'ten önce doğrula.
- Dosya adları zaman damgasıyla başlar ve kronolojik sıralanır.
- Açık session'ın dosyası hâlâ yazılıyordur. Her "kaydet"te, son kopyanın session bittikten sonra alınması gerektiğini hatırlat.
