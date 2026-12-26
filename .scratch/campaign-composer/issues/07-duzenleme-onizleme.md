# 07: Düzenleme ve önizleme

**What to build:** Pazarlamacı metinleri düzenler, bir kanalı kapatabilir ve mesajın gerçek alıcılarda nasıl görüneceğini onaydan önce görür.

**Blocked by:** 05 (İçerik üretimi)

**Status:** ready-for-agent

- [ ] Her kayıt yeni bir sürüm oluşturur; eski sürüme dayalı kayıt reddedilir ve yenileme istenir
- [ ] Önizleme, en uzun mesajı alan dahil 3 gerçek alıcıyla gösterilir
- [ ] Uzunluk, değişkenler tüm alıcıların gerçek değerleriyle dolduktan sonra ölçülür; tek kişide aşım bile engelleyici hata verir
- [ ] Karakter sayımı Türkçe harfleri tek karakter sayar
- [ ] Elle girilen ve brief'te olmayan yüzde veya tutar yalnızca uyarı üretir
- [ ] Segment düzenlenemez; ekran brief'i değiştirip yeni kampanya üretmeye yönlendirir
- [ ] Metin düz metin olarak gösterilir; HTML çalışmaz
