# 04: Netleştirme, varsayılan ve desteklenmeyen koşul

**What to build:** Belirsiz veya çelişkili brief'te pazarlamacıya soru sorulur ve cevapla akış sürer. Desteklenmeyen koşulda akış durur. Kullanılan varsayılanlar gösterilir.

**Blocked by:** 03 (Net brief'ten segmente)

**Status:** ready-for-agent

- [ ] Case'in örnek brief'i "Alışveriş yapmayan ile hangisini kastediyorsunuz?" sorusunu iki yorum ve serbest metin seçeneğiyle açar
- [ ] Seçilen yoruma göre farklı kural oluşur ve akış kendiliğinden sürer
- [ ] Eksik zaman aralığı ve çelişki soru üretir
- [ ] Tüm sorular tek seferde gelir; 2 turdan sonra hâlâ belirsizse brief'in yeniden yazılması istenir
- [ ] Cevaplar da güvenilmeyen veri olarak iletilir
- [ ] "İstanbul'daki kadın kullanıcılar" brief'i durur ve cinsiyetin desteklenmediğini söyler; kısmi segment üretilmez
- [ ] Belirtilmeyen kanal, üslup ve dil backend'deki kapalı listeden gelir ve "varsayılan kullanıldı" diye gösterilir; listede olmayan varsayılan reddedilir
- [ ] Brief tek kanal istiyorsa yalnızca o kanal önerilir
- [ ] Ekranda biri soru soran, biri sormayan iki hazır örnek brief vardır
