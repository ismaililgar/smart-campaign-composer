# 14: Durdurma ve onay sonrası düzenleme

**What to build:** Pazarlamacı süren gönderimi kalıcı olarak durdurabilir. Onaylanmış bir kampanyayı düzenlemek yeni bir kampanya açar.

**Blocked by:** 12 (Hatalar ve retry), 13 (Canlı dashboard)

**Status:** ready-for-agent

- [ ] Durdurma öncesinde gönderilmiş mesajların geri alınamayacağı açıkça söylenir ve onay istenir
- [ ] Bekleyen mesajlar "iptal edildi" olur; durdurma kaydedildikten sonraki hiçbir kontrol gönderimle sonuçlanmaz
- [ ] Provider'a gitmekte olan mesajlar gerçek sonucuyla kapanır
- [ ] Sonucu bilinmeyen mesajlar tekrar gönderilmez; durumu sorgulanır
- [ ] Durdurma tekrar gelirse etkisizdir; durdurulan kampanya devam ettirilemez
- [ ] Onaylanmış kampanyada düzenleme, segment ve metinleri taşıyan yeni bir kampanya açar; ilki değişmez
- [ ] Yeni kampanyanın onayında alıcıların iki kampanyanın da mesajını alabileceği söylenir ve ayrıca onaylatılır; bu onay olmadan backend de kabul etmez
