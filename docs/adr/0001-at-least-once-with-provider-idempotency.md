# At-least-once gönderim, mükerrer kontrolü provider'da

Provider mesajı kabul edip yanıt veremeden bağlantı koparsa mesajın gidip gitmediğini bilemeyiz; bu noktada kaybı ve çift gönderimi tek başımıza aynı anda önleyemeyiz. Mesajın hiç gitmemesini ve durumunun kaybolmasını kabul edilemez saydığımız için at-least-once seçtik: aynı mesaj her denemede aynı idempotency key (kampanya + kişi + kanal) ile gönderilir ve provider bu key ile mükerrer kontrolü yapmak zorundadır.

## Değerlendirilen seçenekler

- **At-most-once:** Belirsiz durumda tekrar denememek. Çift gönderim olmaz ama mesaj kaybolabilir.
- **Mükerrer kontrolü olmadan at-least-once:** Her kopan bağlantı olası bir çift gönderim olur.

## Sonuçlar

- "Aynı kişiye aynı mesaj iki kez gitmez" garantisi provider'ın sözleşmesine dayanır. Mock provider'ı biz yazdığımız için bu bir tasarım kararıdır; idempotency key desteklemeyen gerçek bir provider'da garanti geçerli olmaz.
- Denemeler tükendiğinde sonuç hâlâ bilinmiyorsa mesaj "başarısız" değil "belirsiz" olarak işaretlenir.
