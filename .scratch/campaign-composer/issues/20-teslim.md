# 20: Teslim

**What to build:** Projeyi ilk kez gören biri yalnızca README ile kurar, dener ve sınırlarını öğrenir.

**Blocked by:** 01-19 (tamamı; yapılmamasına karar verilen ticket README'ye yazılır)

**Status:** ready-for-agent

- [ ] Temiz kopyada `.env` olmadan `docker compose up` ve `make test` çalışır; çıktısı doğrulanır
- [ ] README kurulumu, kısa mimariyi, denenecek akışları ve bilinen sınırlamaları içerir; case brief'inin neden soruyla başladığını anlatır
- [ ] `npm audit` yeniden çalıştırılır; kalan bulgular README'nin bilinen sınırlamalarına yazılır (bkz. `DECISIONS.md`, "`npm audit` bulguları")
- [ ] README gerçek Claude denemesinin kanıtına bağlantı verir
- [ ] `DECISIONS.md`, `GLOSSARY.md`, ADR, `CLAUDE.md` ve `docs/agents/` kodla karşılaştırılır; yazılan her komut çalıştırılır
- [ ] Tamamlanan ticket'lar `done` durumundadır; yapılmayanlar README'de belirtilir
- [ ] Kullanılan skill'ler projeyi gerçekten destekler, kullanılmayan kaldırılır
- [ ] `ai-sessions/` tüm oturumların maskelenmiş ham kayıtlarını içerir; her satır geçerli JSON'dur
- [ ] Repo ve geçmişinde key, e-posta ve kişisel veri taranır
