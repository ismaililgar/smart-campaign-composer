# 15: İzin geri çekme ekranı

**What to build:** Bir test ekranından rastgele bir kişinin izni geri çekilir ve kişiye mesaj gitmediği aynı ekranda doğrulanır.

**Blocked by:** 12 (Hatalar ve retry), 13 (Canlı dashboard)

**Status:** ready-for-agent

- [ ] Kampanya ve kanal seçilir; kişi rastgele seçilir. Ekranda bunun test aracı olduğu yazar
- [ ] Onaydan önce: segmente uyan biri seçilir, kişi sayısı bir azalır; onaydan sonra kişinin alıcı listesinde olmadığı gösterilir
- [ ] Gönderim sürerken: mesajı bekleyen biri seçilir; kişi listede kalır, mesajı "atlandı: izin yok" olur ve provider'a deneme yapılmadığı gösterilir
- [ ] Bir kanalın iznini çekmek diğer kanalın mesajını etkilemez
- [ ] Seçilecek kişi kalmadığında anlaşılır mesaj görünür
- [ ] Kişi arama, düzenleme ve izni geri verme yoktur
- [ ] Mutasyon listesi bu ticket'ın kurallarıyla genişletilir ve `make test-mutation` geçer
