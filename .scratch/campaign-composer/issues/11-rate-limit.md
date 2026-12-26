# 11: Merkezi rate limit

**What to build:** Kaç worker çalışırsa çalışsın provider, bir kanalda saniyede 100'den fazla istek almaz.

**Blocked by:** 10 (Gönderim)

**Status:** ready-for-agent

- [ ] Her deneme, tekrar denemeler dahil, kanalın veritabanındaki tek satırından zaman dilimi alır
- [ ] SMS ve e-posta sınırları birbirinden bağımsızdır
- [ ] 1, 2 ve 4 worker ile provider kayıtlarında hiçbir 1 saniyelik aralık 100'ü aşmaz
- [ ] Dilimini kaçıran worker yeni dilim alır; biriken dilimler ani yüklenme yaratmaz
- [ ] Test sırasında worker eklemek ve öldürmek sınırı bozmaz
- [ ] Dilim aralığı ölçümle seçilir; değer, ölçüm ve ulaşılan hız `DECISIONS.md`'ye yazılır
- [ ] Mutasyon listesi bu ticket'ın kurallarıyla genişletilir ve `make test-mutation` geçer
