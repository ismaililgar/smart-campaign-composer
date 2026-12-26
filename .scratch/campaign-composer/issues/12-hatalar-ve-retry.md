# 12: Hatalar ve retry

**What to build:** Provider hata verdiğinde her mesaj türüne uygun şekilde yeniden denenir veya nedeniyle birlikte kapanır; hiçbir mesaj askıda kalmaz.

**Blocked by:** 11 (Merkezi rate limit)

**Status:** ready-for-agent

- [ ] 429'da `Retry-After` iki formatta da uygulanır ve o kanaldaki tüm worker'lar bekler; diğer kanal etkilenmez
- [ ] Eksik veya bozuk `Retry-After` güvenli bir varsayılan beklemeye düşer
- [ ] 5xx, timeout ve kopan bağlantı artan ve rastgele sapmalı beklemeyle denenir: 2 saniyeden başlar, en fazla 5 dakika
- [ ] Sonraki deneme zamanı veritabanındadır; worker beklerken başka mesaj gönderir ve yeniden başlatma bilgiyi kaybettirmez
- [ ] Diğer 4xx tekrar denenmez; mesaj nedeniyle birlikte "başarısız" olur
- [ ] İlk denemeden 1 saat sonra deneme biter; 429 dahil hiçbir durum bunu aşmaz
- [ ] Kabul edilip bağlantısı kopan mesaj tekrar denenir ve provider tek iletim kaydeder
- [ ] Sonucu bilinmeyen mesajda izin çekilirse tekrar gönderilmez; durum sorgulanır. Kabul edilmişse "gönderildi", kayıt yoksa "atlandı", yanıt yoksa "belirsiz" olur
- [ ] Deneme süresi dolan sonucu bilinmeyen mesaj da kapanmadan önce sorgulanır
- [ ] Mutasyon listesi bu ticket'ın kurallarıyla genişletilir ve `make test-mutation` geçer
