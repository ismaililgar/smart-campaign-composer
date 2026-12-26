# 08: Onay

**What to build:** Pazarlamacı gördüğü sürümü onaylar. Kampanya kilitlenir, alıcı listesi sabitlenir ve mesajlar kuyruğa girer.

**Blocked by:** 07 (Düzenleme ve önizleme)

**Status:** ready-for-agent

- [ ] Alıcı listesi onay anında yeniden hesaplanır; onay ve mesajların kuyruğa eklenmesi tek transaction'dadır
- [ ] Kampanya + kişi + kanal veritabanında unique kısıttır
- [ ] Aynı onay eşzamanlı veya tekrar gelirse tek işlem yapılır ve ilk sonuç döner
- [ ] Sürüm değiştiyse onay reddedilir
- [ ] Uzunluk kontrolü onay anındaki gerçek alıcılarla tekrar yapılır; aşım varsa onaylanamaz
- [ ] Alıcı listesi boşsa onaylanamaz
- [ ] İzni olmayan kişi için o kanalda mesaj oluşmaz
- [ ] Onaylanan kampanya değiştirilemez
- [ ] Onay sonucunda kanal bazında alıcı sayısı gösterilir
- [ ] Mutasyon listesi bu ticket'ın kurallarıyla genişletilir ve `make test-mutation` geçer
