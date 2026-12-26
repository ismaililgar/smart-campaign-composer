# 16: Kaos testi ve yük ölçümü

**What to build:** Altı kural; birden fazla worker, rastgele hatalar, öldürülen worker'lar, geri çekilen izinler ve durdurma altında doğrulanır.

**Blocked by:** 14 (Durdurma ve onay sonrası düzenleme), 15 (İzin geri çekme ekranı)

**Status:** ready-for-agent

- [ ] `DECISIONS.md`'deki altı kural toleranssız denetlenir
- [ ] Denetim worker sayaçlarına değil, provider kayıtları ile veritabanının karşılaştırılmasına dayanır
- [ ] Her hata türünün, worker çökmesinin, izin çekmenin ve durdurmanın gerçekten yaşandığı sayılır; yaşanmayan varsa test kalır
- [ ] Provider'ın mükerrer kontrolü, izin kontrolü ve rate limit ayrı ayrı kapatıldığında testin kaldığı gösterilir
- [ ] `make test` sabit tohumla, `make test-chaos` farklı tohumlarla çok tur çalıştırır; hata bulan tohum yazdırılır
- [ ] Kalan test otomatik olarak yeniden denenmez
- [ ] Hatalar kapalıyken gönderim öncesi kontrolün veritabanı yükü ölçülür; sonuç ve gerçek kullanım sınırı `DECISIONS.md`'ye yazılır
