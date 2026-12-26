# 06: Gerçek Claude bağlantısı

**What to build:** API key varsa aynı akış mock yerine Claude Sonnet 5.6 ile çalışır; Claude hataları pazarlamacıya görünür.

**Blocked by:** 04 (Netleştirme, varsayılan ve desteklenmeyen koşul), 05 (İçerik üretimi)

**Status:** ready-for-agent

- [ ] Resmi Go SDK'sı kullanılır; key `ANTHROPIC_API_KEY`, model `ANTHROPIC_MODEL` değişkeninden okunur
- [ ] Key yoksa mock, varsa Claude çalışır; Claude hata verdiğinde mock'a düşülmez, hata ve "tekrar dene" gösterilir
- [ ] Yarım kalan, reddedilen (`refusal`), token sınırına takılan ve şemaya uymayan yanıtlar hata sayılır; içlerindeki tool çağrıları çalıştırılmaz
- [ ] Geçici hatalarda SDK'nın kendi retry'ı kullanılır
- [ ] Key loglara, hata mesajlarına ve API yanıtlarına yazılmaz
- [ ] Her çağrının token kullanımı kaydedilir
- [ ] Hata türleri gerçek key olmadan, sahte HTTP yanıtlarıyla test edilir
- [ ] Örnek brief'ler gerçek API ile denenir; çıktı ve ölçülen maliyet kanıt olarak saklanır
