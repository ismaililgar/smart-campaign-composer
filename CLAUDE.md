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
3. **Agent incelemesi:** Ana session rapora güvenmez: diff'in tamamını kendisi okur, `make test`'i kendisi çalıştırır ve kabul ölçütlerini tek tek kontrol eder. Bulduğu sorunları kullanıcıya getirmeden önce düzelttirir. Kapsamı karşılamayan ticket kullanıcıya sunulmaz.
4. **Sunum:** Ana session sonucu açıkça paylaşır: ne yapıldı, commit aralığı, değişen dosyalar, test çıktısı, nasıl deneneceği, incelemede bulunup düzeltilenler, alınan kararlar ve kalan şüpheler.
5. **Kullanıcı incelemesi ve kapanış:** Kullanıcı kendi incelemesini bağımsız yapar; neye bakacağına kendisi karar verir. İki tarafın bulguları birleştirilir, gereken düzeltmeler yeni commit olur. Kullanıcı onaylayınca ticket `done` olur ve sıradakine geçilir.

Agent incelemesi her ticket'ta tamdır. Kullanıcı incelemesi için başlangıç önerisi (bağlayıcı değil):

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
