# CLAUDE.md

## Agent skills

### Issue tracker

Ticket'lar `.scratch/<feature>/issues/` altında yerel markdown dosyalarıdır ve commit'lenir. Bkz. `docs/agents/issue-tracker.md`.

### Domain docs

Single-context: kökte `GLOSSARY.md`, `DECISIONS.md` ve `docs/adr/`. Bkz. `docs/agents/domain.md`.

## Çalışma kuralları

### Commit düzeni

- Küçük ve anlamlı commit'ler at; her anlamlı adımdan sonra commit'le.
- Geçmişe dokunma: squash, rebase, amend ve force push yok. Hata yeni bir commit ile düzeltilir.

### ai-sessions/

- Bu projedeki tüm Claude Code session'larının ham `.jsonl` dosyaları burada durur. Kaynak: `~/.claude/projects/` altında bu projeye ait dizin.
- Yalnızca kullanıcı "kaydet" dediğinde kopyala.
- Özetleme, yeniden yazma, konuşma silme yok. Yalnızca şunları maskele: e-posta ve isim gibi kişisel veriler, yerel yollardaki kullanıcı adı (`/Users/<kullanıcı adı>` ve `-Users-<kullanıcı adı>-`), API key ve token'lar.
- Maskelemeden sonra her satır geçerli JSON kalmalı; commit'ten önce doğrula.
- Dosya adları zaman damgasıyla başlar ve kronolojik sıralanır.
- Açık session'ın dosyası hâlâ yazılıyordur. Her "kaydet"te, son kopyanın session bittikten sonra alınması gerektiğini hatırlat.
