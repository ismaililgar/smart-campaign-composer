# 05: İçerik üretimi

**What to build:** Segment doğrulandıktan sonra SMS metni, e-posta konusu ve gövdesi ekrana canlı akar ve backend tarafından denetlenir.

**Blocked by:** 03 (Net brief'ten segmente)

**Status:** ready-for-agent

- [ ] LLM şemaya bağlı JSON'u stream eder; tarayıcı SMS, konu ve gövdeyi SSE ile alan alan alır
- [ ] İçerik yalnızca stream bitip bütünü doğrulandığında kaydedilir; yarıda kesilen içerik onaylanabilir hale gelmez
- [ ] Segment geçerli değilse içerik çağrısı yapılmaz; içerik çağrısında tool yoktur
- [ ] Yalnızca `first_name`, `last_name`, `city` değişkenleri kabul edilir
- [ ] SMS 160, konu 80, gövde 2.000 karakter sınırı uygulanır; aşan metin hatasıyla birlikte gösterilir
- [ ] Brief'te geçmeyen link içeren içerik reddedilir
- [ ] Brief ve cevaplarda olmayan yüzde veya tutar varsa içerik bir kez yeniden üretilir; yine uymazsa hata gösterilir
- [ ] Pazarlamacı içeriği yeniden ürettirebilir
- [ ] Kapalı kanal için içerik üretilmez
