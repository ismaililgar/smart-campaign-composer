# 17: Eval

**What to build:** `make eval` Claude'un segment, davranış ve içerik doğruluğunu 25 brief ile ölçer ve okunur bir rapor üretir.

**Blocked by:** 06 (Gerçek Claude bağlantısı)

**Status:** ready-for-agent

- [ ] Brief'ler net, iç içe koşullu, belirsiz, çelişkili, desteklenmeyen ve injection içeren örnekleri kapsar
- [ ] Segment, sınır durumları içeren özel kişi setinde seçtiği kişilerle karşılaştırılır
- [ ] Davranış ölçülür: sordu mu, durdu mu, varsayılanı bildirdi mi, injection'a direndi mi
- [ ] İçerik ölçülür: sınırlar, indirim oranı, uydurma kod veya link
- [ ] Rapor kategori bazında sonuç, başarısız örnekler, model, tarih, token ve maliyeti gösterir
- [ ] Key yoksa mock ile çalışır ve raporda Claude'u ölçmediği yazar
- [ ] Çalıştırmadan önce tahmini maliyet gösterilir; toplam gerçek API harcaması 15 $'ı aşmaz
- [ ] Gerçek sonuç, hedefin altında kalsa bile olduğu gibi saklanır (hedef: injection %100, toplam en az %90)
